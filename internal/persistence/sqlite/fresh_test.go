package sqlite_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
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
	opts := persistence.ReplaceOptions{Account: "alice", SafetyCopy: safetyPath(t)}
	if err := live.Replace(t.Context(), fresh, opts); !errors.Is(err, errs.ErrAccountChanged) {
		t.Errorf("another account than expected: %v, want ErrAccountChanged", err)
	}
	if _, err := live.CurrentAccount(t.Context()); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("the account after a refused swap: %v, want none", err)
	}
	opts.Account = ""
	if err := live.Replace(t.Context(), fresh, opts); err != nil {
		t.Fatal(err)
	}
	if len(dirNames(t, opts.SafetyCopy)) != 0 {
		t.Error("a safety copy without an account")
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

// TestSpaceToReplace: the estimate before a restore covers what the swap itself then asks for (TestReplaceNeedsSpace).
func TestSpaceToReplace(t *testing.T) {
	live := sqlite.NewStore(migrated(t), sqlite.EmbeddedMigrations())
	small, err1 := live.SpaceToReplace(t.Context(), 0)
	large, err2 := live.SpaceToReplace(t.Context(), 100<<20)
	if err1 != nil || err2 != nil || small <= sqlite.SpaceReserve || large-small < 300<<20-1<<20 || large-small > 301<<20 {
		t.Errorf("%d and %d (%v, %v); want three times the fresh database more", small, large, err1, err2)
	}
}

// TestFreshDatabaseIsFull: a full disk while it is filled is known as one.
func TestFreshDatabaseIsFull(t *testing.T) {
	fresh, err := sqlite.NewStore(migrated(t), sqlite.EmbeddedMigrations()).FreshDatabase(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fresh.Discard() }()
	a, err := fresh.CreateAccount(t.Context(), "a", false, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.SetMaxPages(t.Context(), fresh, 1); err != nil { // SQLite keeps it at the pages there are
		t.Fatal(err)
	}
	long := strings.Repeat("x", 1<<20)
	for name, write := range map[string]func() error{
		"Write": func() error {
			return fresh.Write(t.Context(), func(tx persistence.Tx) error {
				_, err := tx.CreateArtist(t.Context(), "a", long, time.Unix(0, 0))
				return err
			})
		},
		"CreateAccount": func() error {
			_, err := fresh.CreateAccount(t.Context(), long, true, time.Unix(0, 0))
			return err
		},
		"SetSetting": func() error { return fresh.SetSetting(t.Context(), "a", json.RawMessage(`"`+long+`"`)) },
		"SetSettings": func() error {
			return fresh.SetSettings(t.Context(), map[string]json.RawMessage{"a": json.RawMessage(`"` + long + `"`)})
		},
		"SeedSettings": func() error {
			return fresh.SeedSettings(t.Context(), map[string]json.RawMessage{"a": json.RawMessage(`"` + long + `"`)})
		},
		"AddSyncRun": func() error {
			return fresh.AddSyncRun(t.Context(), persistence.SyncRun{AccountID: a.ID, Mode: persistence.SyncFull, Status: persistence.SyncFailed, Error: long})
		},
	} {
		if err := fresh.NameFullDisk(write()); !errors.Is(err, errs.ErrNotEnoughSpace) {
			t.Errorf("%s: %v, want ErrNotEnoughSpace", name, err)
		}
	}
}

// TestALiveDatabaseIsFull: a full disk is no answer a client can act on when a request writes to the live database (ADR-0025).
func TestALiveDatabaseIsFull(t *testing.T) {
	db := migrated(t)
	exec(t, db, "PRAGMA max_page_count = 1")
	err := sqlite.NewStore(db, nil).SetSetting(t.Context(), "a", json.RawMessage(`"`+strings.Repeat("x", 1<<20)+`"`))
	if err == nil || errors.Is(err, errs.ErrNotEnoughSpace) {
		t.Errorf("%v, want SQLite's own error", err)
	}
}
