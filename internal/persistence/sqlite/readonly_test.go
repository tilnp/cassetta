package sqlite_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// TestOpenReadOnly: a database is read as it is, with a server running on it or not, and not one byte of its file changes. Every
// path is the one it says: SQLite takes the mode only in a URI, in which "%", "?" and "#" mean something else (ADR-0003).
func TestOpenReadOnly(t *testing.T) {
	for i, name := range []string{"cassetta.db", "50%25 off.db", "a%2fb#1.db", "why?mode=rw.db", "ž &+=.db"} {
		for _, running := range []bool{true, false} {
			t.Run(itoa(int64(i))+map[bool]string{true: " running", false: " stopped"}[running], func(t *testing.T) {
				path := filepath.Join(t.TempDir(), name)
				plain := filepath.Join(filepath.Dir(path), "real.db")
				live := openMigrated(t, plain)
				fillCatalog(t, live)
				// Open refuses "?" and "#", so the file gets its name here.
				if err := live.Close(); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(plain, path); err != nil {
					t.Fatal(err)
				}
				if running {
					if live, err := sqlite.Open(t.Context(), path); err == nil {
						t.Cleanup(func() { _ = live.Close() })
						exec(t, live, `UPDATE accounts SET created_at = 5`) // in the write-ahead log only
					}
				}
				before, err := os.ReadFile(path) //nolint:gosec // the test's own path
				if err != nil {
					t.Fatal(err)
				}

				db, err := sqlite.OpenReadOnly(t.Context(), path)
				if err != nil {
					t.Fatal(err)
				}
				if n := count(t, db, "listens"); n != 2 {
					t.Errorf("%d listens, want 2", n)
				}
				for _, pool := range []func(string) error{
					func(q string) error { _, err := db.Write.ExecContext(t.Context(), q); return err },
					func(q string) error { _, err := db.Read.ExecContext(t.Context(), q); return err },
				} {
					for _, q := range []string{`DELETE FROM listens`, `CREATE TABLE x (y)`, `PRAGMA user_version = 7`} {
						if pool(q) == nil {
							t.Errorf("%s was accepted", q)
						}
					}
				}
				if err := db.Close(); err != nil {
					t.Error(err)
				}
				after, err := os.ReadFile(path) //nolint:gosec // the test's own path
				if err != nil || !bytes.Equal(before, after) {
					t.Errorf("the file changed: %v", err)
				}
			})
		}
	}
}

// TestOpenReadOnlySeesTheLog: what a running server committed is read, also what isn't in the database file yet.
func TestOpenReadOnlySeesTheLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cassetta.db")
	live := openMigrated(t, path)
	fillCatalog(t, live)
	db, err := sqlite.OpenReadOnly(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	exec(t, live, `DELETE FROM listens WHERE id = 1`)
	if n := count(t, db, "listens"); n != 1 {
		t.Errorf("%d listens, want 1", n)
	}
}

// TestOpenReadOnlyRefuses: no database is created, and a relative path isn't guessed at.
func TestOpenReadOnlyRefuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	if db, err := sqlite.OpenReadOnly(t.Context(), path); err == nil {
		_ = db.Close()
		t.Error("a missing file was opened")
	}
	if names := dirNames(t, path); len(names) != 0 {
		t.Errorf("created %v", names)
	}
	if db, err := sqlite.OpenReadOnly(t.Context(), "cassetta.db"); err == nil {
		_ = db.Close()
		t.Error("a relative path was opened")
	}
}
