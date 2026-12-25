package settings_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// Covers are on for a new installation and can be switched off and on (ADR-0022); the change isn't a change of statistics.
func TestSetCoverArtRoundTrips(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	read := func() bool {
		t.Helper()
		s, err := svc.Read(admin(t))
		if err != nil {
			t.Fatal(err)
		}
		return s.CoverArt
	}
	before, err := store.DBGeneration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !read() {
		t.Error("covers are off on a fresh database")
	}
	for _, on := range []bool{false, true, true, false} {
		if got, err := svc.SetCoverArt(admin(t), on); err != nil || got != on || read() != on {
			t.Fatalf("SetCoverArt(%v) = %v, %v; read %v", on, got, err, read())
		}
	}
	if after, err := store.DBGeneration(t.Context()); err != nil || after != before {
		t.Errorf("db_generation %d, %v; want %d as before", after, err, before)
	}
}

func TestSetCoverArtIsAdminOnly(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	if _, err := svc.SetCoverArt(t.Context(), false); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest: %v, want ErrUnauthorized", err)
	}
	if s, err := svc.Read(admin(t)); err != nil || !s.CoverArt {
		t.Fatalf("a guest's change was stored: %+v, %v", s, err)
	}
}

// A stored value that is no boolean is an internal error.
func TestReadCoverArtMalformed(t *testing.T) {
	store := seededStore(t)
	for _, bad := range []string{`null`, `"on"`, `1`} {
		if err := store.SetSetting(t.Context(), persistence.SettingCoverArt, json.RawMessage(bad)); err != nil {
			t.Fatal(err)
		}
		if _, err := settings.NewService(store).Read(admin(t)); err == nil || errors.Is(err, errs.ErrNotFound) {
			t.Errorf("%s: %v, want an internal error", bad, err)
		}
	}
}
