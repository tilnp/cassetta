package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Store is what the settings service reads and writes.
type Store interface {
	persistence.SettingsStore
	persistence.AccountStore
}

// Service reads and changes the admin's settings (ADR-0024).
type Service struct {
	store Store
}

// NewService returns the settings service.
func NewService(store Store) *Service {
	return &Service{store: store}
}

// Settings are what the admin sees on the settings page.
type Settings struct {
	LBUsername string // the current account's; "" before setup
	Timezone   string // the IANA zone of local_ts
}

// Read returns the settings; admin only (errs.ErrUnauthorized). A setting that is missing or malformed is an
// internal error, never a client one: the defaults are seeded at startup.
func (s *Service) Read(ctx context.Context) (Settings, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Settings{}, fmt.Errorf("settings: %w", err)
	}
	var out Settings
	a, err := s.store.CurrentAccount(ctx)
	switch {
	case err == nil:
		out.LBUsername = a.LBUsername
	case !errors.Is(err, errs.ErrNotFound):
		return Settings{}, fmt.Errorf("settings: current account: %w", err)
	}
	if err := s.read(ctx, persistence.SettingTimezone, &out.Timezone); err != nil {
		return Settings{}, err
	}
	return out, nil
}

// read decodes key's value into v. Its errors never wrap the typed ones (an unset setting is no 404).
func (s *Service) read(ctx context.Context, key string, v any) error {
	raw, err := s.store.Setting(ctx, key)
	if errors.Is(err, errs.ErrNotFound) {
		return fmt.Errorf("settings: %s is unset", key)
	}
	if err != nil {
		return fmt.Errorf("settings: read %s: %w", key, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("settings: %s is malformed (%T)", key, err) // the error text may quote the value
	}
	return nil
}
