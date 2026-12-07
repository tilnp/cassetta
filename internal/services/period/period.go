// Package period decides which timeframes a caller may see statistics for (ADR-0014, ADR-0015).
package period

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Service authorizes timeframes.
type Service struct {
	store persistence.SettingsStore
}

// NewService returns the period service.
func NewService(store persistence.SettingsStore) *Service {
	return &Service{store: store}
}

var unknownKind = &errs.ValidationError{Fields: []errs.FieldError{{Path: "timeframe", Rule: "enum"}}}

// Authorize allows the admin every kind and a guest only the kinds in the guest_timeframes setting (ADR-0014
// amendment); a hidden kind is errs.ErrForbidden. Every stats operation (M7) calls it before it reads anything. A
// kind that isn't one is a *errs.ValidationError naming "timeframe". It fails closed: a guest whose setting can't be
// read gets an error (a 500), never the statistics.
func (s *Service) Authorize(ctx context.Context, kind timeframe.Kind) error {
	if !kind.Valid() {
		return unknownKind
	}
	if access.RoleOf(ctx) == access.Admin {
		return nil
	}
	raw, err := s.store.Setting(ctx, persistence.SettingGuestTimeframes)
	if errors.Is(err, errs.ErrNotFound) {
		return fmt.Errorf("period: %s is unset", persistence.SettingGuestTimeframes) // not a 404
	}
	if err != nil {
		return fmt.Errorf("period: read %s: %w", persistence.SettingGuestTimeframes, err)
	}
	var shown []timeframe.Kind
	if err := json.Unmarshal(raw, &shown); err != nil {
		return fmt.Errorf("period: %s is malformed (%T)", persistence.SettingGuestTimeframes, err)
	}
	if !slices.Contains(shown, kind) {
		return fmt.Errorf("period: %s is hidden from guests: %w", kind, errs.ErrForbidden)
	}
	return nil
}
