package sqlite_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

func openTemp(t *testing.T) *sqlite.DB {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func pragma(t *testing.T, conn *sql.Conn, name string) string {
	t.Helper()
	var v string
	if err := conn.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&v); err != nil {
		t.Fatalf("PRAGMA %s: %v", name, err)
	}
	return v
}

// TestPragmasOnEveryPooledConnection holds several connections of each pool at once, so each is a distinct
// connection, and checks the DSN pragmas on every one (ADR-0003).
func TestPragmasOnEveryPooledConnection(t *testing.T) {
	db := openTemp(t)
	for name, pool := range map[string]*sql.DB{"write": db.Write, "read": db.Read} {
		n := pool.Stats().MaxOpenConnections
		if n == 0 || n > 8 {
			n = 8
		}
		var conns []*sql.Conn
		for range n {
			c, err := pool.Conn(t.Context())
			if err != nil {
				t.Fatalf("%s pool: %v", name, err)
			}
			conns = append(conns, c)
		}
		for i, c := range conns {
			if got := pragma(t, c, "foreign_keys"); got != "1" {
				t.Errorf("%s conn %d: foreign_keys = %s, want 1", name, i, got)
			}
			if got := pragma(t, c, "journal_mode"); got != "wal" {
				t.Errorf("%s conn %d: journal_mode = %s, want wal", name, i, got)
			}
			if got := pragma(t, c, "busy_timeout"); got != strconv.Itoa(sqlite.BusyTimeoutMS) {
				t.Errorf("%s conn %d: busy_timeout = %s, want %d", name, i, got, sqlite.BusyTimeoutMS)
			}
		}
		for _, c := range conns {
			_ = c.Close()
		}
	}
}

// Large sorts go to a temp file, never to memory (ADR-0018): picking a name sorts all its spellings, gigabytes in the
// worst import. temp_store 0 is the compiled default, and SQLITE_TEMP_STORE=1 makes that a file.
func TestSortsSpillToDisk(t *testing.T) {
	db := openTemp(t)
	for name, pool := range map[string]*sql.DB{"writer": db.Write, "reader": db.Read} {
		var store, fileByDefault int
		if err := pool.QueryRowContext(t.Context(), "PRAGMA temp_store").Scan(&store); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRowContext(t.Context(), "SELECT sqlite_compileoption_used('TEMP_STORE=1')").Scan(&fileByDefault); err != nil {
			t.Fatal(err)
		}
		if store != 0 || fileByDefault != 1 {
			t.Errorf("%s: temp_store %d, TEMP_STORE=1 compiled in: %d; want 0 and 1, temp files", name, store, fileByDefault)
		}
	}
}

func TestReadPoolIsQueryOnly(t *testing.T) {
	db := openTemp(t)
	if _, err := db.Read.ExecContext(t.Context(), "CREATE TABLE t (x)"); err == nil {
		t.Fatal("the read pool executed a write")
	}
	if _, err := db.Write.ExecContext(t.Context(), "CREATE TABLE t (x)"); err != nil {
		t.Fatalf("the write pool refused a write: %v", err)
	}
}

func TestOpenRejectsAPathThatWouldBreakTheDSN(t *testing.T) {
	for _, p := range []string{"", "relative.db", "/tmp/a?mode=memory", "/tmp/a#b"} {
		if db, err := sqlite.Open(context.Background(), p); err == nil {
			_ = db.Close()
			t.Errorf("Open(%q) succeeded, want an error", p)
		}
	}
}

func TestOpenFailsOnAnUnwritableDirectory(t *testing.T) {
	if db, err := sqlite.Open(t.Context(), "/proc/cassetta-test/cassetta.db"); err == nil {
		_ = db.Close()
		t.Fatal("Open in a missing directory succeeded")
	}
}

// The path is used literally: a '%' in it is never percent-decoded into another file.
func TestOpenUsesThePathLiterally(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"a%41b", "100%zz", "sp ace"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(root, dir, "cassetta.db")
		db, err := sqlite.Open(t.Context(), p)
		if err != nil {
			t.Fatalf("Open(%q): %v", p, err)
		}
		_ = db.Close()
		if _, err := os.Stat(p); err != nil {
			t.Errorf("Open(%q) did not create that file: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "aAb")); err == nil {
		t.Error("Open decoded %41 and created aAb")
	}
}
