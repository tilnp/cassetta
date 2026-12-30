package backup_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/services/check"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/uploads"
)

// restoreFixture is a restore service over a live database with the current account "rob" and one listen's worth of catalog.
type restoreFixture struct {
	*backup.Restorer
	store *sqlite.Store
	db    *sqlite.DB
	dir   string // the data directory
	lock  *joblock.Lock
	gate  *uploads.Gate
	log   *syncBuffer
}

func newRestore(t *testing.T, account string, edit ...func(*backup.RestoreOptions, *backup.LiveStore)) restoreFixture {
	t.Helper()
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	f := restoreFixture{store: sqlite.NewStore(db, sqlite.EmbeddedMigrations()), db: db, dir: dir, lock: joblock.New(dir), log: &syncBuffer{}}
	if err := settings.Seed(t.Context(), f.store, nil); err != nil {
		t.Fatal(err)
	}
	if account != "" {
		if _, err := f.store.CreateAccount(t.Context(), account, true, testNow); err != nil {
			t.Fatal(err)
		}
	}
	opts := backup.RestoreOptions{
		TmpDir: filepath.Join(dir, "tmp"), SafetyCopy: filepath.Join(dir, "before-restore.db"), LockWait: 100 * time.Millisecond,
		Gate: uploads.NewGate(100, time.Minute, nil), Now: func() time.Time { return testNow },
		Logger: slog.New(slog.NewJSONHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	var live backup.LiveStore = f.store
	for _, e := range edit {
		e(&opts, &live)
	}
	f.gate = opts.Gate
	f.Restorer = backup.NewRestorer(live, f.lock, opts)
	t.Cleanup(f.Close)
	return f
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// left lists the files a restore could leave: those in the temp folder, and the safety copy with what is beside it.
func (f restoreFixture) left(t *testing.T) []string {
	t.Helper()
	tmp, err1 := filepath.Glob(filepath.Join(f.dir, "tmp", "*"))
	safe, err2 := filepath.Glob(filepath.Join(f.dir, "before-restore.db*"))
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	return slices.Concat(tmp, safe)
}

// idle reports whether neither the job lock nor the upload guard is held.
func (f restoreFixture) idle() bool {
	release, err := f.lock.TryAcquire()
	if err != nil {
		return false
	}
	_ = release()
	return !f.gate.Busy()
}

func (f restoreFixture) user(t *testing.T) string {
	t.Helper()
	a, err := f.store.CurrentAccount(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return a.LBUsername
}

var (
	confirmed = backup.Confirmations{Replace: true}
	aListen   = backupfile.Listen{Account: 7, Origin: "api", ListenedAt: 100, RecordingMSID: "m", ArtistName: "A", TrackName: "T"}
)

// robs is a backup of rob with one listen.
func robs(t testing.TB) []byte { return fileBytes(t, rob, zone, aListen) }

// done waits for the restore to end and returns it.
func (f restoreFixture) done(t *testing.T) backup.Restore {
	t.Helper()
	f.Wait()
	v, err := f.Restore(asAdmin(t))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// newerFormat is a backup of the next format version, whose manifest has a member this one doesn't know.
func newerFormat(t *testing.T) []byte {
	t.Helper()
	return zipOf(t, map[string]string{"manifest.json": fmt.Sprintf(`{"format":"cassetta-backup","version":%d,"shape":"new"}`, backupfile.Version+1)})
}

// TestStartRefuses: each refusal comes before anything is changed and leaves no file, no lock and no guard behind.
func TestStartRefuses(t *testing.T) {
	alice := fileBytes(t, backupfile.Account{ID: 1, Username: "alice", Current: true}, zone)
	for name, tt := range map[string]struct {
		body    []byte
		confirm backup.Confirmations
		free    int64
		want    any // an error, or the rule and the type of a 400
	}{
		"not confirmed":        {body: robs(t), want: [2]string{"required", ""}},
		"no zip":               {body: []byte("listened_at\n"), confirm: confirmed, want: [2]string{"zip", ""}},
		"a broken zip":         {body: robs(t)[:300], confirm: confirmed, want: [2]string{"archive", ""}},
		"another zip":          {body: zipOf(t, map[string]string{"user.json": "{}"}), confirm: confirmed, want: [2]string{"backup", ""}},
		"no current account":   {body: fileBytes(t, zone), confirm: confirmed, want: [2]string{"backup", ""}},
		"a newer format":       {body: newerFormat(t), confirm: confirmed, want: [2]string{"version", "backup-too-new"}},
		"another user":         {body: alice, confirm: confirmed, want: [2]string{"usernameMismatch", "username-mismatch"}},
		"too little space":     {body: robs(t), confirm: confirmed, free: 50 << 20, want: errs.ErrNotEnoughSpace},
		"an upload too large":  {body: append([]byte("PK\x03\x04"), make([]byte, 5000)...), confirm: confirmed, want: errs.ErrTooLarge},
		"no format version":    {body: zipOf(t, map[string]string{"manifest.json": `{"format":"cassetta-backup","version":0}`}), confirm: confirmed, want: [2]string{"backup", ""}},
		"only a mismatch flag": {body: robs(t), confirm: backup.Confirmations{UsernameMismatch: true}, want: [2]string{"required", ""}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRestore(t, "ROB", func(o *backup.RestoreOptions, _ *backup.LiveStore) {
				o.Limits = backupfile.DefaultLimits()
				o.Limits.MaxZipBytes = 5000
				if tt.free > 0 {
					o.FreeSpace = func(string) (int64, error) { return tt.free, nil }
				}
			})
			_, err := f.Start(asAdmin(t), bytes.NewReader(tt.body), tt.confirm)
			switch want := tt.want.(type) {
			case error:
				if !errors.Is(err, want) {
					t.Errorf("%v, want %v", err, want)
				}
			case [2]string:
				var ve *errs.ValidationError
				if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0].Rule != want[0] || string(ve.Type) != want[1] {
					t.Errorf("%v (%+v), want the rule %q", err, ve, want)
				}
			}
			if names := f.left(t); len(names) != 0 || !f.idle() {
				t.Errorf("left %q, idle %v", names, f.idle())
			}
			if v := f.done(t); v.Status != backup.StatusNone || f.user(t) != "ROB" {
				t.Errorf("a refused restore shows as %+v", v)
			}
		})
	}
}

// TestStartReadsNothingUnconfirmed: without the confirmation, and for a guest, the body isn't read.
func TestStartReadsNothingUnconfirmed(t *testing.T) {
	f := newRestore(t, "rob")
	body := readerFunc(func([]byte) (int, error) { t.Error("the body was read"); return 0, io.EOF })
	if _, err := f.Start(asAdmin(t), body, backup.Confirmations{}); err == nil {
		t.Error("an unconfirmed restore started")
	}
	if _, err := f.Start(t.Context(), body, confirmed); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a guest: %v, want ErrUnauthorized", err)
	}
	if _, err := f.Restore(t.Context()); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a guest's look: %v, want ErrUnauthorized", err)
	}
}

// TestAFullDiskDuringTheUpload is told as such, as later in a restore.
func TestAFullDiskDuringTheUpload(t *testing.T) {
	full := fmt.Errorf("uploads: %w", &fs.PathError{Op: "write", Path: "/data/tmp/restore-1.zip", Err: syscall.ENOSPC})
	if err := backup.UploadError(full); !errors.Is(err, errs.ErrNotEnoughSpace) {
		t.Errorf("%v, want ErrNotEnoughSpace", err)
	}
	if err := backup.UploadError(errs.ErrTooLarge); !errors.Is(err, errs.ErrTooLarge) || errors.Is(err, errs.ErrNotEnoughSpace) {
		t.Errorf("another error: %v", err)
	}
}

type readerFunc func([]byte) (int, error)

func (r readerFunc) Read(p []byte) (int, error) { return r(p) }

// TestStartIsBusy: another upload, or another job that doesn't end in time, refuses the restore; only an upload that was read counts
// towards the rate limit, and a busy lock gives its token back.
func TestStartIsBusy(t *testing.T) {
	f := newRestore(t, "rob", func(o *backup.RestoreOptions, _ *backup.LiveStore) {
		o.Gate = uploads.NewGate(1, time.Hour, func() time.Time { return testNow })
	})
	other := uploads.NewIntake(uploads.Options{Gate: f.gate}) // an import's
	if err := other.Begin(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Start(asAdmin(t), bytes.NewReader(robs(t)), confirmed); !errors.Is(err, errs.ErrBusy) {
		t.Errorf("during an import's upload: %v, want ErrBusy", err)
	}
	other.End()
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Start(asAdmin(t), bytes.NewReader(robs(t)), confirmed); !errors.Is(err, errs.ErrBusy) {
		t.Errorf("during a sync: %v, want ErrBusy", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if names := f.left(t); len(names) != 0 || !f.idle() {
		t.Errorf("left %q", names)
	}
	if _, err := f.Start(asAdmin(t), bytes.NewReader(robs(t)), confirmed); err != nil {
		t.Fatalf("afterwards: %v", err)
	}
	f.Wait()
	var limited *errs.RateLimitedError
	if _, err := f.Start(asAdmin(t), bytes.NewReader(robs(t)), confirmed); !errors.As(err, &limited) || limited.RetryAfter <= 0 {
		t.Errorf("one more: %v, want a RateLimitedError", err)
	}
}

// TestStartChecksTheAccountAgain: a setup that finishes while the upload is received makes an account the restore wasn't told of.
func TestStartChecksTheAccountAgain(t *testing.T) {
	f := newRestore(t, "")
	data, read := robs(t), false
	body := io.MultiReader(bytes.NewReader(data), readerFunc(func([]byte) (int, error) {
		if !read {
			read = true
			if _, err := f.store.CreateAccount(context.WithoutCancel(t.Context()), "new", true, testNow); err != nil {
				t.Error(err)
			}
		}
		return 0, io.EOF
	}))
	if _, err := f.Start(asAdmin(t), body, backup.Confirmations{}); !errors.Is(err, errs.ErrAccountChanged) {
		t.Errorf("%v, want ErrAccountChanged", err)
	}
	if names := f.left(t); len(names) != 0 || !f.idle() || f.user(t) != "new" {
		t.Errorf("left %q", names)
	}
}

// TestRestoreAnotherUser: with the second confirmation the account becomes the backup's, and nothing of the old one is left
// (ADR-0016). The safety copy has it.
func TestRestoreAnotherUser(t *testing.T) {
	f := newRestore(t, "Old User")
	if err := f.store.Write(t.Context(), func(tx persistence.Tx) error {
		_, err := tx.CreateArtist(t.Context(), "old", "Old Artist", testNow)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	v, err := f.Start(asAdmin(t), bytes.NewReader(robs(t)), backup.Confirmations{Replace: true, UsernameMismatch: true})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != backup.StatusRunning || v.Total != 1 || !v.StartedAt.Equal(testNow) || !v.BackupTime.Equal(testNow) {
		t.Errorf("started %+v", v)
	}
	if v = f.done(t); v.Status != backup.StatusOK || v.Listens != 1 || v.Error != "" || v.FinishedAt.IsZero() {
		t.Fatalf("ended %+v\n%s", v, f.log)
	}
	accounts := column(t, f.db.Read, "SELECT lb_username FROM accounts")
	artists := column(t, f.db.Read, "SELECT name FROM artists")
	if !slices.Equal(accounts, []string{"rob"}) || !slices.Equal(artists, []string{"A"}) {
		t.Errorf("accounts %q and artists %q; want only the backup's", accounts, artists)
	}
	if broken, err := check.Run(t.Context(), f.store); err != nil || len(broken) != 0 {
		t.Errorf("invariants %v, %v", broken, err)
	}
	if names := f.left(t); len(names) != 1 || filepath.Base(names[0]) != "before-restore.db" || !f.idle() {
		t.Fatalf("left %q", names)
	}
	old, err := sqlite.OpenReadOnly(t.Context(), filepath.Join(f.dir, "before-restore.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close() }()
	if got := column(t, old.Read, "SELECT lb_username FROM accounts UNION ALL SELECT name FROM artists"); !slices.Equal(got, []string{"Old User", "Old Artist"}) {
		t.Errorf("the safety copy holds %q", got)
	}
}

// TestRestoreWithoutAnAccount: an empty installation has nothing to lose, so it needs no confirmation and gets no safety copy.
func TestRestoreWithoutAnAccount(t *testing.T) {
	f := newRestore(t, "")
	if _, err := f.Start(asAdmin(t), bytes.NewReader(robs(t)), backup.Confirmations{}); err != nil {
		t.Fatal(err)
	}
	if v := f.done(t); v.Status != backup.StatusOK || f.user(t) != "rob" {
		t.Fatalf("%+v", v)
	}
	if names := f.left(t); len(names) != 0 {
		t.Errorf("left %q", names)
	}
}
