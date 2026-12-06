package ingest

import (
	"database/sql"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var testNow = time.Unix(1_700_000_000, 0)

// testStore is a migrated SQLite store in a temp directory, with its DB for direct checks.
func testStore(t *testing.T) (*sqlite.Store, *sqlite.DB) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	return sqlite.NewStore(db, sqlite.EmbeddedMigrations()), db
}

// withResolver runs fn with a resolver in one write transaction that commits.
func withResolver(t *testing.T, s *sqlite.Store, fn func(r *resolver)) {
	t.Helper()
	if err := s.Write(t.Context(), func(tx persistence.Tx) error {
		fn(newResolver(t.Context(), tx, testNow))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// sqlExec runs statements on the writer.
func sqlExec(t *testing.T, db *sqlite.DB, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := db.Write.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// sqlInt runs a query returning one integer.
func sqlInt(t *testing.T, db *sqlite.DB, query string) int64 {
	t.Helper()
	var n sql.NullInt64
	if err := db.Read.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n.Int64
}

// sqlStrings runs a query returning one text column.
func sqlStrings(t *testing.T, db *sqlite.DB, query string) []string {
	t.Helper()
	rows, err := db.Read.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
