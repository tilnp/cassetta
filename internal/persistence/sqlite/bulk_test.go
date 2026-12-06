package sqlite_test

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.Maintainer = (*sqlite.Store)(nil)

// TestAfterBulkWrite: ANALYZE after every bulk operation, PRAGMA optimize after an incremental one (ADR-0003); one
// statement per call.
func TestAfterBulkWrite(t *testing.T) {
	cases := map[persistence.BulkKind]string{
		persistence.BulkImport: "ANALYZE", persistence.BulkSwap: "ANALYZE", persistence.BulkRestore: "ANALYZE",
		persistence.BulkRebuild: "ANALYZE", persistence.BulkTimezone: "ANALYZE",
		persistence.BulkSync: "PRAGMA optimize", persistence.BulkApply: "PRAGMA optimize",
	}
	for kind, want := range cases {
		s := migratedStore(t)
		var ran []string
		sqlite.SetBulkExec(s, func(_ context.Context, q string) error { ran = append(ran, q); return nil })
		if err := s.AfterBulkWrite(t.Context(), kind); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if !slices.Equal(ran, []string{want}) {
			t.Errorf("%s ran %q, want %q once", kind, ran, want)
		}
	}
	s := migratedStore(t)
	var ran []string
	sqlite.SetBulkExec(s, func(_ context.Context, q string) error { ran = append(ran, q); return nil })
	if err := s.AfterBulkWrite(t.Context(), "vacuum"); err == nil || len(ran) != 0 {
		t.Fatalf("an unknown kind: err %v, ran %q", err, ran)
	}
}

// TestAfterBulkWriteAnalyzes: on the real database, ANALYZE leaves the planner its statistics.
func TestAfterBulkWriteAnalyzes(t *testing.T) {
	db := catalogFixture(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	for _, kind := range []persistence.BulkKind{persistence.BulkImport, persistence.BulkSync} {
		if err := s.AfterBulkWrite(t.Context(), kind); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	if n := count(t, db, "sqlite_stat1 WHERE tbl = 'listens'"); n == 0 {
		t.Fatal("no statistics for listens after ANALYZE")
	}
}

// plan is the query plan of a lookup of a = 5 and b = 5 in skew, on conn. 5 is in both columns before and after
// the flip, so the planner's estimate for it (STAT4 samples it) says which statistics conn has. The lookup runs
// first: an EXPLAIN reads no table, so only a real read notices a schema change, as every query does.
func plan(t *testing.T, conn interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
},
) string {
	t.Helper()
	const lookup = "SELECT count(*) FROM skew WHERE a = 5 AND b = 5"
	var n int
	if err := conn.QueryRowContext(t.Context(), lookup).Scan(&n); err != nil {
		t.Fatal(err)
	}
	rows, err := conn.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+lookup)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		out = append(out, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "; ")
}

// TestAfterBulkWriteReachesTheReadPool (review): a reader plans with the statistics of the latest ANALYZE, not of
// the one it loaded its schema after. SQLite reads sqlite_stat1 with the schema, and an ANALYZE that refills an
// existing sqlite_stat1 doesn't change the schema cookie.
func TestAfterBulkWriteReachesTheReadPool(t *testing.T) {
	db := migrated(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db, "CREATE TABLE skew (a INTEGER, b INTEGER)", "CREATE INDEX skew_a ON skew (a)",
		"CREATE INDEX skew_b ON skew (b)",
		"WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2000) INSERT INTO skew SELECT i, 5 FROM n")
	if err := s.AfterBulkWrite(t.Context(), persistence.BulkImport); err != nil {
		t.Fatal(err)
	}
	reader, err := db.Read.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	if p := plan(t, reader); !strings.Contains(p, "skew_a") {
		t.Fatalf("a is the selective column, plan %q", p)
	}
	exec(t, db, "UPDATE skew SET b = a, a = 5") // now b is
	for _, kind := range []persistence.BulkKind{persistence.BulkImport, persistence.BulkSwap} {
		if err := s.AfterBulkWrite(t.Context(), kind); err != nil {
			t.Fatal(err)
		}
		if p := plan(t, db.Write); !strings.Contains(p, "skew_b") {
			t.Fatalf("writer after %s: plan %q", kind, p)
		}
		if p := plan(t, reader); !strings.Contains(p, "skew_b") {
			t.Fatalf("reader after %s: plan %q, want skew_b (stale statistics)", kind, p)
		}
	}
}
