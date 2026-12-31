package settings

import (
	"context"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Shortcuts is whether the admin's keyboard shortcuts are on (ADR-0036); admin only. They aren't among the Settings: every page of the admin asks for them.
func (s *Service) Shortcuts(ctx context.Context) (bool, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return false, fmt.Errorf("settings: %w", err)
	}
	return readBool(ctx, s.store, persistence.SettingShortcuts)
}

// SetShortcuts stores whether the admin's keyboard shortcuts are on and returns it; admin only. See write for errs.ErrUnavailable.
func (s *Service) SetShortcuts(ctx context.Context, on bool) (bool, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return false, fmt.Errorf("settings: %w", err)
	}
	if err := s.write(ctx, func(ctx context.Context) error {
		return s.store.SetSetting(ctx, persistence.SettingShortcuts, mustJSON(on))
	}); err != nil {
		return false, fmt.Errorf("settings: store %s: %w", persistence.SettingShortcuts, err)
	}
	return on, nil
}
