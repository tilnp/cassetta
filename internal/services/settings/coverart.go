package settings

import (
	"context"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/persistence"
)

// SetCoverArt stores whether covers are fetched and shown (ADR-0022) and returns it; admin only. It counts from the next
// request on. See write for errs.ErrUnavailable.
func (s *Service) SetCoverArt(ctx context.Context, on bool) (bool, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return false, fmt.Errorf("settings: %w", err)
	}
	if err := s.write(ctx, func(ctx context.Context) error {
		return s.store.SetSetting(ctx, persistence.SettingCoverArt, mustJSON(on))
	}); err != nil {
		return false, fmt.Errorf("settings: store %s: %w", persistence.SettingCoverArt, err)
	}
	return on, nil
}
