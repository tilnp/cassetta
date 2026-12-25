package sqlite_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var (
	_ persistence.Replacer      = (*sqlite.Store)(nil)
	_ persistence.FreshDatabase = (*sqlite.Fresh)(nil)
)

// TestFreshDatabase: an empty database of its own with the current schema, which Replace takes and Discard deletes.
func TestFreshDatabase(t *testing.T) {
	live := sqlite.NewStore(migrated(t), sqlite.EmbeddedMigrations())
	dir := t.TempDir()
	fresh, err := live.FreshDatabase(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := fresh.(*sqlite.Fresh).MigrationsCurrent(t.Context()); err != nil || !ok {
		t.Errorf("the schema is current: %v, %v", ok, err)
	}
	for _, name := range dirNames(t, filepath.Join(dir, "x")) {
		if ok, _ := filepath.Match(sqlite.FreshPattern+"*", name); !ok {
			t.Errorf("file %q", name)
		}
		if fi, err := os.Stat(filepath.Join(dir, name)); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %v, %v; want 0600", name, fi.Mode(), err)
		}
	}
	if _, err := fresh.CreateAccount(t.Context(), "rob", true, time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := live.CurrentAccount(t.Context()); err == nil {
		t.Error("the live database has the account before the swap")
	}
	if err := live.Replace(t.Context(), fresh, safetyPath(t)); err != nil {
		t.Fatal(err)
	}
	if a, err := live.CurrentAccount(t.Context()); err != nil || a.LBUsername != "rob" {
		t.Errorf("after the swap: %+v, %v", a, err)
	}
	if err := fresh.Discard(); err != nil {
		t.Fatal(err)
	}
	if names := dirNames(t, filepath.Join(dir, "x")); len(names) != 0 {
		t.Errorf("Discard left %q", names)
	}
}

// TestFreshDatabaseFails: nothing is left of one that couldn't be made.
func TestFreshDatabaseFails(t *testing.T) {
	dir := t.TempDir()
	broken := fstest.MapFS{"00001_x.sql": {Data: []byte("-- +goose Up\nCREATE TABLE;\n")}}
	if _, err := sqlite.NewStore(migrated(t), broken).FreshDatabase(t.Context(), dir); err == nil {
		t.Error("a broken migration made a database")
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := sqlite.NewStore(migrated(t), sqlite.EmbeddedMigrations()).FreshDatabase(canceled, dir); err == nil {
		t.Error("a canceled context made a database")
	}
	if names := dirNames(t, filepath.Join(dir, "x")); len(names) != 0 {
		t.Errorf("left %q", names)
	}
}
