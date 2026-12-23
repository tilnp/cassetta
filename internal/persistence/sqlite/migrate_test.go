package sqlite_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

func migrationsFS(n int) fs.FS {
	all := fstest.MapFS{
		"00001_a.sql": {Data: []byte("-- +goose Up\nCREATE TABLE a (x INTEGER);\n-- +goose Down\nDROP TABLE a;\n")},
		"00002_b.sql": {Data: []byte("-- +goose Up\nCREATE TABLE b (x INTEGER);\n-- +goose Down\nDROP TABLE b;\n")},
		"README.md":   {Data: []byte("not a migration")},
	}
	if n < 2 {
		delete(all, "00002_b.sql")
	}
	if n < 1 {
		delete(all, "00001_a.sql")
	}
	return all
}

func versions(t *testing.T, db *sqlite.DB, fsys fs.FS) sqlite.MigrationState {
	t.Helper()
	st, err := sqlite.Migrations(t.Context(), db.Read, fsys)
	if err != nil {
		t.Fatalf("Migrations: %v", err)
	}
	return st
}

func TestMigrateUp(t *testing.T) {
	db := openTemp(t)
	if st := versions(t, db, migrationsFS(2)); st.Current != 0 || st.Want != 2 || st.Status() != sqlite.MigrationsBehind {
		t.Fatalf("before: %+v %s", st, st.Status())
	}
	if err := sqlite.Migrate(t.Context(), db, migrationsFS(2)); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if st := versions(t, db, migrationsFS(2)); st.Current != 2 || st.Want != 2 || st.Status() != sqlite.MigrationsCurrent {
		t.Fatalf("after: %+v %s", st, st.Status())
	}
	var tables int
	if err := db.Read.QueryRowContext(t.Context(),
		"SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name IN ('a', 'b')").Scan(&tables); err != nil || tables != 2 {
		t.Fatalf("tables a and b: found %d, err %v", tables, err)
	}
	if err := sqlite.Migrate(t.Context(), db, migrationsFS(2)); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
}

func TestMigrationsBehindAndAhead(t *testing.T) {
	db := openTemp(t)
	if err := sqlite.Migrate(t.Context(), db, migrationsFS(1)); err != nil {
		t.Fatal(err)
	}
	if st := versions(t, db, migrationsFS(2)); st.Status() != sqlite.MigrationsBehind {
		t.Fatalf("DB at 1, binary at 2: %+v %s, want behind", st, st.Status())
	}
	if err := sqlite.Migrate(t.Context(), db, migrationsFS(2)); err != nil {
		t.Fatal(err)
	}
	if st := versions(t, db, migrationsFS(1)); st.Status() != sqlite.MigrationsAhead {
		t.Fatalf("DB at 2, binary at 1: %+v %s, want ahead", st, st.Status())
	}
}

func TestEmptyMigrationsFSIsCurrentAtZero(t *testing.T) {
	db := openTemp(t)
	if err := sqlite.Migrate(t.Context(), db, migrationsFS(0)); err != nil {
		t.Fatalf("Migrate with no migrations: %v", err)
	}
	if st := versions(t, db, migrationsFS(0)); st.Current != 0 || st.Want != 0 || st.Status() != sqlite.MigrationsCurrent {
		t.Fatalf("%+v %s, want current at 0", st, st.Status())
	}
}

func TestEmbeddedMigrations(t *testing.T) {
	db := openTemp(t)
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if st := versions(t, db, sqlite.EmbeddedMigrations()); st.Status() != sqlite.MigrationsCurrent {
		t.Fatalf("%+v %s, want current", st, st.Status())
	}
}

func TestMigrationsOnAClosedDBFails(t *testing.T) {
	db := openTemp(t)
	_ = db.Close()
	if _, err := sqlite.Migrations(t.Context(), db.Read, migrationsFS(1)); err == nil {
		t.Fatal("Migrations on a closed DB succeeded")
	}
	if err := sqlite.Migrate(t.Context(), db, migrationsFS(1)); err == nil {
		t.Fatal("Migrate on a closed DB succeeded")
	}
}

func TestMigrateRejectsABrokenMigration(t *testing.T) {
	db := openTemp(t)
	bad := fstest.MapFS{"00001_bad.sql": {Data: []byte("-- +goose Up\nCREATE TABLE (;\n")}}
	if err := sqlite.Migrate(t.Context(), db, bad); err == nil {
		t.Fatal("a broken migration applied")
	}
	if st := versions(t, db, bad); st.Current != 0 {
		t.Fatalf("current = %d after a failed migration, want 0", st.Current)
	}
}

// ADR-0029: Migrate refuses a database a newer binary migrated, names both versions and changes nothing.
func TestMigrateRefusesANewerDatabase(t *testing.T) {
	for _, binary := range []int{0, 1} {
		db := openTemp(t)
		if err := sqlite.Migrate(t.Context(), db, migrationsFS(2)); err != nil {
			t.Fatal(err)
		}
		err := sqlite.Migrate(t.Context(), db, migrationsFS(binary))
		var newer *sqlite.NewerSchemaError
		if !errors.As(err, &newer) || newer.Database != 2 || newer.Binary != int64(binary) {
			t.Fatalf("binary at %d: Migrate = %v, want a NewerSchemaError naming 2 and %d", binary, err, binary)
		}
		if st := versions(t, db, migrationsFS(2)); st.Status() != sqlite.MigrationsCurrent {
			t.Fatalf("the refusal changed the version: %+v", st)
		}
	}
}
