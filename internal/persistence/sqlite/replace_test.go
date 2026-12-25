package sqlite_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// fillArtists adds n artists named prefix and a number, each name about 1 KiB, so that a few thousand fill several steps of a
// copy.
func fillArtists(t *testing.T, db *sqlite.DB, prefix string, n int) {
	t.Helper()
	exec(t, db, fmt.Sprintf(`WITH RECURSIVE i(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM i WHERE n < %d)
		INSERT INTO artists (name, created_at) SELECT '%s' || n || '%s', 0 FROM i`, n, prefix, strings.Repeat("x", 1000)))
}

// artistsNamed is how many artists' names start with prefix.
func artistsNamed(t *testing.T, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, prefix string,
) int {
	t.Helper()
	var n int
	if err := q.QueryRowContext(t.Context(), `SELECT count(*) FROM artists WHERE name LIKE ? || '%'`, prefix).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestReplace: the live database becomes a copy of the other one. The pools that are open see it without being opened again,
// a reader keeps the snapshot it has, and the live database takes writes afterwards (ADR-0003, ADR-0019).
func TestReplace(t *testing.T) {
	live, fresh := migrated(t), migrated(t)
	fillArtists(t, live, "old", 3000)
	fillArtists(t, fresh, "new", 5000)
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())

	reader, err := live.Read.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Rollback() }()
	if n := artistsNamed(t, reader, "old"); n != 3000 {
		t.Fatalf("before: %d old artists, want 3000", n)
	}
	steps := 0
	sqlite.SetAfterCopy(s, func(int) {
		steps++
		if n := artistsNamed(t, live.Read, "old"); steps == 1 && n != 3000 {
			t.Errorf("during the copy another reader sees %d old artists, want 3000", n)
		}
	})

	if err := s.Replace(t.Context(), fresh); err != nil {
		t.Fatal(err)
	}
	if steps < 2 {
		t.Fatalf("copied in %d steps: too little data to test it", steps)
	}
	if n := artistsNamed(t, reader, "old"); n != 3000 {
		t.Errorf("the open snapshot has %d old artists after the swap, want 3000", n)
	}
	for name, pool := range map[string]*sql.DB{"read": live.Read, "write": live.Write} {
		if o, n := artistsNamed(t, pool, "old"), artistsNamed(t, pool, "new"); o != 0 || n != 5000 {
			t.Errorf("the %s pool sees %d old and %d new artists, want 0 and 5000", name, o, n)
		}
	}
	exec(t, live, `INSERT INTO artists (name, created_at) VALUES ('later', 0)`)
	if n := artistsNamed(t, live.Read, "later"); n != 1 {
		t.Errorf("a write after the swap isn't seen: %d", n)
	}
	var mode, integrity string
	if err := live.Write.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal mode %q, %v; want wal", mode, err)
	}
	if err := live.Write.QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Errorf("integrity %q, %v", integrity, err)
	}
	if n := artistsNamed(t, fresh.Read, "later"); n != 0 {
		t.Error("the source took the live database's write")
	}
}
