package sqlite_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.HealthStore = (*sqlite.Store)(nil)

func TestStoreHealth(t *testing.T) {
	db := openTemp(t)
	s := sqlite.NewStore(db, migrationsFS(1))
	if err := s.Ping(t.Context()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if ok, err := s.MigrationsCurrent(t.Context()); err != nil || ok {
		t.Fatalf("before Migrate: current %v, err %v; want behind", ok, err)
	}
	if err := sqlite.Migrate(t.Context(), db, migrationsFS(1)); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.MigrationsCurrent(t.Context()); err != nil || !ok {
		t.Fatalf("after Migrate: current %v, err %v", ok, err)
	}
	if ok, err := sqlite.NewStore(db, migrationsFS(0)).MigrationsCurrent(t.Context()); err != nil || ok {
		t.Fatalf("DB ahead of the binary: current %v, err %v; want not current", ok, err)
	}
	_ = db.Close()
	if err := s.Ping(t.Context()); err == nil {
		t.Fatal("Ping on a closed DB succeeded")
	}
	if _, err := s.MigrationsCurrent(t.Context()); err == nil {
		t.Fatal("MigrationsCurrent on a closed DB succeeded")
	}
}
