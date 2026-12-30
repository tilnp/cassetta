package sqlite_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var (
	_ persistence.Writer      = (*sqlite.Store)(nil)
	_ persistence.ShortWriter = (*sqlite.Store)(nil)
)

func generation(t *testing.T, s *sqlite.Store) int64 {
	t.Helper()
	g, err := s.DBGeneration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// TestDBGeneration: a stats-changing write bumps the generation once, in its own transaction; other writes and
// rolled-back ones don't (ADR-0013).
func TestDBGeneration(t *testing.T) {
	s := migratedStore(t)
	if g := generation(t, s); g != 0 {
		t.Fatalf("a new database is at generation %d, want 0", g)
	}
	if err := s.Write(t.Context(), func(tx persistence.Tx) error {
		tx.StatsChanged()
		tx.StatsChanged()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if g := generation(t, s); g != 1 {
		t.Fatalf("after one stats-changing write: generation %d, want 1", g)
	}
	if err := s.Write(t.Context(), func(persistence.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(t.Context(), "theme", json.RawMessage(`"dark"`)); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := s.Write(t.Context(), func(tx persistence.Tx) error {
		tx.StatsChanged()
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("Write returned %v, want fn's error", err)
	}
	if g := generation(t, s); g != 1 {
		t.Fatalf("after a plain write, a theme change and a rollback: generation %d, want 1", g)
	}
}

// TestDBGenerationSeenByAnotherConnection: a bump by another process (a CLI rebuild) is read from the database.
func TestDBGenerationSeenByAnotherConnection(t *testing.T) {
	db := migrated(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db, `INSERT INTO settings (key, value) VALUES ('db_generation', '41')
		ON CONFLICT (key) DO UPDATE SET value = '41'`)
	if g := generation(t, s); g != 41 {
		t.Fatalf("generation %d, want 41", g)
	}
	if err := s.Write(t.Context(), func(tx persistence.Tx) error { tx.StatsChanged(); return nil }); err != nil {
		t.Fatal(err)
	}
	var v string
	if err := db.Read.QueryRowContext(t.Context(), "SELECT value FROM settings WHERE key = 'db_generation'").Scan(&v); err != nil || v != "42" {
		t.Fatalf("stored value %q, %v; want 42", v, err)
	}
}

func TestWriteRollsBackOnPanic(t *testing.T) {
	s := migratedStore(t)
	func() {
		defer func() { _ = recover() }()
		_ = s.Write(t.Context(), func(tx persistence.Tx) error {
			tx.StatsChanged()
			panic("boom")
		})
	}()
	if err := s.Write(t.Context(), func(persistence.Tx) error { return nil }); err != nil {
		t.Fatalf("the writer is unusable after a panic: %v", err)
	}
	if g := generation(t, s); g != 0 {
		t.Fatalf("generation %d after a panicking write, want 0", g)
	}
}
