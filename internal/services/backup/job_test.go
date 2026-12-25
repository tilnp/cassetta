package backup_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/backup"
)

// tampered is a live store whose calls a test changes.
type tampered struct {
	backup.LiveStore
	fresh   func(persistence.FreshDatabase) persistence.FreshDatabase
	replace func(ctx context.Context, from persistence.FreshDatabase, opts persistence.ReplaceOptions) error
}

func (s tampered) FreshDatabase(ctx context.Context, dir string) (persistence.FreshDatabase, error) {
	db, err := s.LiveStore.FreshDatabase(ctx, dir)
	if err != nil || s.fresh == nil {
		return db, err
	}
	return s.fresh(db), nil
}

func (s tampered) Replace(ctx context.Context, from persistence.FreshDatabase, opts persistence.ReplaceOptions) error {
	if w, ok := from.(watched); ok {
		from = w.FreshDatabase
	}
	if s.replace == nil {
		return s.LiveStore.Replace(ctx, from, opts)
	}
	return s.replace(ctx, from, opts)
}

// panics is a fresh database whose recount or covers panic with something secret.
type panics struct{ persistence.FreshDatabase }

func (panics) AfterBulkWrite(_ context.Context, kind persistence.BulkKind) error {
	if kind == persistence.BulkRestore {
		panic("Secret Artist")
	}
	return nil
}

// full is a fresh database whose last read finds the disk full, where SQLite puts a large sort.
type full struct{ persistence.FreshDatabase }

func (full) Check(context.Context, func(persistence.CheckTx) error) error {
	return fmt.Errorf("sqlite: check: %w", syscall.ENOSPC)
}

// TestRestoreFails: each error class, with the live database, the lock, the guard and the disk as before, and nothing of the
// backup in the log.
func TestRestoreFails(t *testing.T) {
	secret := with(aListen, func(l *backupfile.Listen) { l.ArtistName = "Secret Artist" })
	good := fileBytes(t, rob, zone, secret)
	fails := func(err error) func(*backup.RestoreOptions, *backup.LiveStore) {
		return func(_ *backup.RestoreOptions, s *backup.LiveStore) {
			*s = tampered{LiveStore: *s, replace: func(context.Context, persistence.FreshDatabase, persistence.ReplaceOptions) error { return err }}
		}
	}
	for name, tt := range map[string]struct {
		body []byte
		edit func(*backup.RestoreOptions, *backup.LiveStore)
		want string
	}{
		"a listen twice": {body: fileBytes(t, rob, zone, secret, secret), want: backup.ClassInvalidBackup},
		"a setting": {
			body: fileBytes(t, rob, set("timezone", `"Secret/Zone"`), secret), want: backup.ClassInvalidBackup,
		},
		"a damaged file": {body: damaged(t, good), want: backup.ClassInvalidBackup},
		"a long line": {
			body: fileBytes(t, rob, zone, with(secret, func(l *backupfile.Listen) { l.Mapping.RecordingMBID = strings.Repeat("Secret", 200) })),
			edit: func(o *backup.RestoreOptions, _ *backup.LiveStore) {
				o.Limits = backupfile.DefaultLimits()
				o.Limits.MaxLineBytes = 1000
			},
			want: backup.ClassTooLarge,
		},
		"a full disk": {body: good, edit: fails(errs.ErrNotEnoughSpace), want: backup.ClassNotEnoughSpace},
		"a disk full for a read": {
			body: good, want: backup.ClassNotEnoughSpace,
			edit: func(_ *backup.RestoreOptions, s *backup.LiveStore) {
				*s = tampered{LiveStore: *s, fresh: func(db persistence.FreshDatabase) persistence.FreshDatabase { return full{db} }}
			},
		},
		"a setup meanwhile":   {body: good, edit: fails(errs.ErrAccountChanged), want: backup.ClassAccountChanged},
		"an error of another": {body: good, edit: fails(errors.New("disk I/O error")), want: backup.ClassInternal},
		"a panic": {
			body: good, want: backup.ClassInternal,
			edit: func(_ *backup.RestoreOptions, s *backup.LiveStore) {
				*s = tampered{LiveStore: *s, fresh: func(db persistence.FreshDatabase) persistence.FreshDatabase { return panics{db} }}
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			restored := false
			f := newRestore(t, "ROB", func(o *backup.RestoreOptions, s *backup.LiveStore) {
				o.OnRestored = func() { restored = true }
				o.Warm = func(context.Context) error { restored = true; return nil }
				if tt.edit != nil {
					tt.edit(o, s)
				}
			})
			if _, err := f.Start(asAdmin(t), bytes.NewReader(tt.body), confirmed); err != nil {
				t.Fatal(err)
			}
			v := f.done(t)
			if v.Status != backup.StatusFailed || v.Error != tt.want || v.FinishedAt.IsZero() {
				t.Errorf("%+v, want %s", v, tt.want)
			}
			if names := f.left(t); len(names) != 0 || !f.idle() || restored || f.user(t) != "ROB" {
				t.Errorf("left %q, idle %v, restored %v", names, f.idle(), restored)
			}
			if n := column(t, f.db.Read, "SELECT count(*) FROM artists"); n[0] != "0" {
				t.Errorf("%s artists in the live database", n[0])
			}
			log := f.log.String()
			if strings.Contains(log, "Secret") || !strings.Contains(log, `"class":"`+tt.want+`"`) {
				t.Errorf("want the class and nothing of the backup in the log:\n%s", log)
			}
			if level := strings.Contains(log, `"level":"ERROR"`); level != (tt.want == backup.ClassInternal) {
				t.Errorf("an error line: %v\n%s", level, log)
			}
		})
	}
}

// damaged changes a stored listen without changing the zip's structure: its checksum in the manifest no longer fits.
func damaged(t *testing.T, b []byte) []byte {
	t.Helper()
	files := contents(t, b)
	files["listens/000001.ndjson"] = strings.Replace(files["listens/000001.ndjson"], "Artist", "ARTIST", 1)
	return zipOf(t, files)
}

// TestRestoreShowsItsProgress: the listens stored so far while it runs, then the outcome, which the restored database keeps for the
// next start.
func TestRestoreShowsItsProgress(t *testing.T) {
	src, _ := source(t, 2400)
	data := written(t, src)
	var seen []int64
	var f restoreFixture
	order := []string{}
	f = newRestore(t, "rob", func(o *backup.RestoreOptions, s *backup.LiveStore) {
		o.OnRestored = func() { order = append(order, "restored") }
		o.Warm = func(context.Context) error { order = append(order, "warm"); return nil }
		*s = tampered{LiveStore: *s, fresh: func(db persistence.FreshDatabase) persistence.FreshDatabase {
			return watched{db, func() {
				if v, err := f.Restore(asAdmin(t)); err != nil || v.Status != backup.StatusRunning || v.Total != 2412 {
					t.Errorf("while it runs: %+v, %v", v, err)
				} else {
					seen = append(seen, v.Listens)
				}
			}}
		}}
	})
	if _, err := f.Start(asAdmin(t), bytes.NewReader(data), backup.Confirmations{Replace: true, UsernameMismatch: true}); err != nil {
		t.Fatal(err)
	}
	v := f.done(t)
	if v.Status != backup.StatusOK || v.Listens != 2412 || v.Total != 2412 {
		t.Fatalf("%+v\n%s", v, f.log)
	}
	if !slices.IsSorted(seen) || !slices.Contains(seen, 1200) || !slices.Equal(order, []string{"restored", "warm"}) {
		t.Errorf("progress %v, then %v", seen, order)
	}
	next := backup.NewRestorer(f.store, f.lock, backup.RestoreOptions{TmpDir: filepath.Join(f.dir, "tmp")})
	defer next.Close()
	if got, err := next.Restore(asAdmin(t)); err != nil || got != v {
		t.Errorf("after a restart: %+v, %v; want %+v", got, err, v)
	}
}

// watched tells fn about every write transaction of a fresh database.
type watched struct {
	persistence.FreshDatabase
	fn func()
}

func (w watched) Write(ctx context.Context, fn func(persistence.Tx) error) error {
	w.fn()
	return w.FreshDatabase.Write(ctx, fn)
}

// TestAFailedRestoreShowsUntilTheRestart: afterwards the database says what it comes from again.
func TestAFailedRestoreShowsUntilTheRestart(t *testing.T) {
	f := newRestore(t, "rob")
	if _, err := f.Start(asAdmin(t), bytes.NewReader(fileBytes(t, rob, zone, aListen, aListen)), confirmed); err != nil {
		t.Fatal(err)
	}
	if v := f.done(t); v.Status != backup.StatusFailed {
		t.Fatalf("%+v", v)
	}
	next := backup.NewRestorer(f.store, f.lock, backup.RestoreOptions{TmpDir: filepath.Join(f.dir, "tmp")})
	defer next.Close()
	if v, err := next.Restore(asAdmin(t)); err != nil || v.Status != backup.StatusNone {
		t.Errorf("after a restart: %+v, %v", v, err)
	}
	if _, err := f.Start(asAdmin(t), bytes.NewReader(robs(t)), confirmed); err != nil {
		t.Fatal(err)
	}
	if v := f.done(t); v.Status != backup.StatusOK || v.Error != "" || !v.FinishedAt.After(time.Unix(0, 0)) {
		t.Errorf("the next one: %+v", v)
	}
}
