package settings_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// On at first, then as the admin left it; no statistic changes (ADR-0036).
func TestShortcuts(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	generation, err := store.DBGeneration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if on, err := svc.Shortcuts(admin(t)); err != nil || !on {
		t.Fatalf("a fresh database: %v, %v; want them on", on, err)
	}
	for _, on := range []bool{false, false, true} {
		if got, err := svc.SetShortcuts(admin(t), on); err != nil || got != on {
			t.Fatalf("SetShortcuts(%v) = %v, %v", on, got, err)
		}
		if got, err := svc.Shortcuts(admin(t)); err != nil || got != on {
			t.Fatalf("read %v, %v; want %v", got, err, on)
		}
	}
	if after, err := store.DBGeneration(t.Context()); err != nil || after != generation {
		t.Errorf("db_generation %d, %v; want %d as before", after, err, generation)
	}
}

func TestShortcutsAreTheAdmins(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	if _, err := svc.Shortcuts(t.Context()); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a guest reads: %v", err)
	}
	if _, err := svc.SetShortcuts(t.Context(), false); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a guest saves: %v", err)
	}
	if on, err := svc.Shortcuts(admin(t)); err != nil || !on {
		t.Errorf("after a guest's save: %v, %v", on, err)
	}
}

// A damaged setting is an internal error that doesn't quote it, and a save puts it right.
func TestShortcutsDamaged(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	for _, bad := range []string{`"secret"`, `null`} {
		if err := store.SetSetting(t.Context(), persistence.SettingShortcuts, json.RawMessage(bad)); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Shortcuts(admin(t)); err == nil || errors.Is(err, errs.ErrNotFound) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if _, err := svc.SetShortcuts(admin(t), false); err != nil {
		t.Error(err)
	}
	if on, err := svc.Shortcuts(admin(t)); err != nil || on {
		t.Errorf("saved over a damaged one: %v, %v", on, err)
	}
}
