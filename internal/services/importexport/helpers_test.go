package importexport

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/lbexport"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/uploads"
)

// fixture is the import service over a real database with the current account "rob".
type fixture struct {
	svc     *Service
	store   *sqlite.Store
	db      *sqlite.DB
	dir     string // the data directory
	lock    *joblock.Lock
	gate    *uploads.Gate
	log     *syncBuffer
	account int64
}

func newFixture(t *testing.T, edit ...func(*Options)) fixture {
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
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	tz, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, tz); err != nil {
		t.Fatal(err)
	}
	acct, err := store.CreateAccount(t.Context(), "rob", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	log := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	opts := Options{TmpDir: filepath.Join(dir, "tmp"), Logger: logger, BatchSize: 3, LockWait: 100 * time.Millisecond}
	for _, e := range edit {
		e(&opts)
	}
	if opts.Gate == nil {
		opts.Gate = uploads.NewGate(uploads.DefaultRateBurst, uploads.DefaultRateEvery, opts.Now)
	}
	lock := joblock.New(dir)
	svc := NewService(store, ingest.NewService(store, logger), lock, opts)
	t.Cleanup(svc.Close)
	return fixture{svc: svc, store: store, db: db, dir: dir, lock: lock, gate: opts.Gate, log: log, account: acct.ID}
}

// line is one export line: a listen of artist's track at ts (the msid is derived from them).
func line(ts int64, artist, track string) string {
	return fmt.Sprintf(`{"listened_at": %d.0, "recording_msid": "msid-%d-%s", "inserted_at": %d, `+
		`"track_metadata": {"artist_name": %q, "track_name": %q, "release_name": "Album", `+
		`"additional_info": {"duration_ms": 200000, "release_artist_name": %q}, "mbid_mapping": null}}`,
		ts, ts, track, ts+5, artist, track, artist)
}

// exportZip builds an export of username with the given month files (name → lines), in name order.
func exportZip(t testing.TB, username string, months map[string][]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	write := func(name, data string, method uint16) {
		f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	write("user.json", fmt.Sprintf(`{"user_id": 7, "username": %q}`, username), zip.Deflate)
	names := make([]string, 0, len(months))
	for name := range months {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		write(name, strings.Join(months[name], "\n")+"\n", zip.Deflate)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// sample is a small export: five listens over two month files, one of them a duplicate line.
func sample(t testing.TB) []byte {
	return exportZip(t, "rob", map[string][]string{
		"listens/2023/3.jsonl": {line(1678376068, "Artist A", "Song 1"), line(1678376368, "Artist A", "Song 2")},
		"listens/2023/4.jsonl": {
			line(1680000000, "Artist B", "Song 3"), line(1680000300, "Artist A", "Song 1"),
			line(1680000300, "Artist A", "Song 1"),
		},
	})
}

// openJob writes data to a temp upload, opens it and records a running job, as Start does before the job runs.
func (f fixture) openJob(t *testing.T, data []byte) job {
	t.Helper()
	if err := os.MkdirAll(f.svc.opts.TmpDir, 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(f.svc.opts.TmpDir, tempPattern)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	a, err := lbexport.Open(file, int64(len(data)), f.svc.opts.Limits)
	if err != nil {
		t.Fatal(err)
	}
	id, err := f.store.CreateImportJob(t.Context(), f.account, int64(len(data)), time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	return job{id: id, account: f.account, file: file, archive: a, release: release}
}

// rows dumps every table but import_jobs and SQLite's own, each row as text, sorted: what an import may change.
func (f fixture) rows(t *testing.T) []string {
	t.Helper()
	ctx := t.Context()
	tables, err := f.db.Read.QueryContext(ctx, `SELECT name FROM sqlite_schema WHERE type = 'table'
		AND name NOT LIKE 'sqlite\_%' ESCAPE '\' AND name NOT IN ('goose_db_version', 'import_jobs') ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for tables.Next() {
		var n string
		if err := tables.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	_ = tables.Close()
	var out []string
	for _, name := range names {
		rows, err := f.db.Read.QueryContext(ctx, `SELECT * FROM "`+name+`"`) //nolint:gosec // a name from sqlite_schema
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%s %v", name, vals))
		}
		_ = rows.Close()
	}
	slices.Sort(out)
	return out
}

// count runs a count query.
func (f fixture) count(t *testing.T, query string) int {
	t.Helper()
	var n int
	if err := f.db.Read.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f fixture) job(t *testing.T, id int64) persistence.ImportJob {
	t.Helper()
	j, err := f.store.ImportJob(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

// lockFree reports whether the job lock can be taken (and releases it again).
func (f fixture) lockFree(t *testing.T) bool {
	t.Helper()
	release, err := f.lock.TryAcquire()
	if err != nil {
		return false
	}
	_ = release()
	return true
}

// idle reports whether the job lock can be taken and the upload guard is free: no upload or import is under way.
func (f fixture) idle(t *testing.T) bool {
	t.Helper()
	return !f.gate.Busy() && f.lockFree(t)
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

// defaultLimits are lbexport's defaults, for tests that change one.
func defaultLimits() lbexport.Limits { return lbexport.DefaultLimits() }

// tmpFiles lists what the temp directory holds.
func tmpFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// wantRule checks err is a 400 for the body's rule.
func wantRule(t *testing.T, err error, rule string) {
	t.Helper()
	var ve *errs.ValidationError
	if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0] != (errs.FieldError{Rule: rule}) {
		t.Fatalf("err = %v, want 400 %s", err, rule)
	}
}
