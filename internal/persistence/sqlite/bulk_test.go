package sqlite_test

import (
	"context"
	"slices"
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
