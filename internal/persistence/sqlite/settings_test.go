package sqlite_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.SettingsStore = (*sqlite.Store)(nil)

func migratedStore(t *testing.T) *sqlite.Store {
	t.Helper()
	return sqlite.NewStore(migrated(t), sqlite.EmbeddedMigrations())
}

func TestSettingRoundTrip(t *testing.T) {
	s := migratedStore(t)
	if err := s.SetSetting(t.Context(), "theme", json.RawMessage(`{ "name": "dark" }`)); err != nil {
		t.Fatal(err)
	}
	got, err := s.Setting(t.Context(), "theme")
	if err != nil || string(got) != `{"name":"dark"}` {
		t.Fatalf("Setting = %s, %v; want the compacted value", got, err)
	}
	if err := s.SetSetting(t.Context(), "theme", json.RawMessage(`"light"`)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Setting(t.Context(), "theme"); string(got) != `"light"` {
		t.Fatalf("after overwrite: %s", got)
	}
}

func TestSettingMissingIsNotFound(t *testing.T) {
	s := migratedStore(t)
	if _, err := s.Setting(t.Context(), "nope"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSetSettingRefusesInvalidJSON(t *testing.T) {
	s := migratedStore(t)
	for _, v := range []string{"", "{", `"a" "b"`, "nope"} {
		if err := s.SetSetting(t.Context(), "theme", json.RawMessage(v)); err == nil {
			t.Errorf("SetSetting(%q) succeeded", v)
		}
	}
	if _, err := s.Setting(t.Context(), "theme"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("an invalid value was stored: %v", err)
	}
	if err := s.SeedSettings(t.Context(), map[string]json.RawMessage{"a": json.RawMessage(`1`), "b": json.RawMessage(`{`)}); err == nil {
		t.Fatal("SeedSettings accepted invalid JSON")
	}
	if _, err := s.Setting(t.Context(), "a"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("a failed seed wrote part of its values: %v", err)
	}
}

func TestSeedSettingsKeepsSetValues(t *testing.T) {
	s := migratedStore(t)
	seed := map[string]json.RawMessage{"timezone": json.RawMessage(`"UTC"`), "key_version": json.RawMessage(`1`)}
	if err := s.SeedSettings(t.Context(), seed); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(t.Context(), "timezone", json.RawMessage(`"Europe/Ljubljana"`)); err != nil {
		t.Fatal(err)
	}
	seed["db_generation"] = json.RawMessage(`0`)
	if err := s.SeedSettings(t.Context(), seed); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"timezone": `"Europe/Ljubljana"`, "key_version": "1", "db_generation": "0"} {
		if got, err := s.Setting(t.Context(), key); err != nil || string(got) != want {
			t.Errorf("%s = %s, %v; want %s", key, got, err, want)
		}
	}
}

// SetSettings stores several settings in one transaction (the guest access write, ADR-0014 amendment 2026-12-13):
// all of them, or none when one value isn't JSON.
func TestSetSettingsStoresAllOrNone(t *testing.T) {
	s := migratedStore(t)
	if err := s.SetSettings(t.Context(), map[string]json.RawMessage{
		"a": json.RawMessage(`[ 1 ]`), "b": json.RawMessage(`true`),
	}); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"a": `[1]`, "b": `true`} {
		if got, err := s.Setting(t.Context(), k); err != nil || string(got) != want {
			t.Fatalf("Setting(%s) = %s, %v; want %s", k, got, err, want)
		}
	}
	if err := s.SetSettings(t.Context(), map[string]json.RawMessage{
		"a": json.RawMessage(`2`), "b": json.RawMessage(`{`),
	}); err == nil {
		t.Fatal("SetSettings accepted invalid JSON")
	}
	if got, _ := s.Setting(t.Context(), "a"); string(got) != `[1]` {
		t.Fatalf("a failed SetSettings wrote part of its values: a = %s", got)
	}
}

// Settings returns the keys asked for that are set, and an unset one is no error until it is read.
func TestSettingsAtOnce(t *testing.T) {
	store := migratedStore(t)
	if err := store.SetSettings(t.Context(), map[string]json.RawMessage{"a": json.RawMessage(`1`), "b": json.RawMessage(`"x"`)}); err != nil {
		t.Fatal(err)
	}
	got, err := store.Settings(t.Context(), "a", "unset")
	if err != nil || len(got) != 1 {
		t.Fatalf("%v, %v; want a alone", got, err)
	}
	if v, err := got.Setting(t.Context(), "a"); err != nil || string(v) != `1` {
		t.Errorf("a is %s, %v", v, err)
	}
	for _, key := range []string{"unset", "b"} {
		if _, err := got.Setting(t.Context(), key); !errors.Is(err, errs.ErrNotFound) {
			t.Errorf("%s: %v, want ErrNotFound", key, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := store.Settings(ctx, "a"); err == nil {
		t.Error("no error for a canceled read")
	}
}
