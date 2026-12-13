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

// Authorize allows the admin every timeframe, and a guest only a kind in the guest_timeframes setting (ADR-0014
// amendment) and only a custom range that spans at least a month (ADR-0014 amendment 2026-12-13); a refusal is
// errs.ErrForbidden. The span counts only up to today, the local day today returns: a range that runs into the
// future holds today's plays alone (security review). today is asked for only for a guest's custom range that spans
// a month on its own, so every other refusal comes before anything is read. Every stats operation (M7) calls it
// with the parsed timeframe before it reads any statistic. A kind that isn't one is a *errs.ValidationError naming
// "timeframe". It fails closed: a guest whose setting can't be read, or whose today can't be told, gets an error (a
// 500), never the statistics.
func (s *Service) Authorize(ctx context.Context, spec timeframe.Spec, today func() (int64, error)) error {
	if !spec.Kind.Valid() {
		return unknownKind
	}
	if access.RoleOf(ctx) == access.Admin {
		return nil
	}
	shown, err := s.guestKinds(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(shown, spec.Kind) {
		return fmt.Errorf("period: %s is hidden from guests: %w", spec.Kind, errs.ErrForbidden)
	}
	if spec.Kind != timeframe.Custom {
		return nil
	}
	if spec.ShorterThanAMonth() {
		return errShortRange
	}
	day, err := today()
	if err != nil {
		return fmt.Errorf("period: today: %w", err)
	}
	if spec.UpTo(day).ShorterThanAMonth() {
		return errShortRange
	}
	return nil
}

var errShortRange = fmt.Errorf("period: a guest's custom range spans less than a month up to today: %w", errs.ErrForbidden)

// guestKinds reads the guest_timeframes setting. Its errors never wrap a typed one: an unset setting is a 500.
func (s *Service) guestKinds(ctx context.Context) ([]timeframe.Kind, error) {
	raw, err := s.store.Setting(ctx, persistence.SettingGuestTimeframes)
	if errors.Is(err, errs.ErrNotFound) {
		return nil, fmt.Errorf("period: %s is unset", persistence.SettingGuestTimeframes) // not a 404
	}
	if err != nil {
		return nil, fmt.Errorf("period: read %s: %w", persistence.SettingGuestTimeframes, err)
	}
	var shown []timeframe.Kind
	if err := json.Unmarshal(raw, &shown); err != nil {
		return nil, fmt.Errorf("period: %s is malformed (%T)", persistence.SettingGuestTimeframes, err)
	}
	return shown, nil
}

// AuthorizeHeatmap allows the admin the heatmap, and a guest only when the guest_heatmap setting is on (off by
// default: it shows plays per day; ADR-0014 amendment 2026-12-13); a refusal is errs.ErrForbidden. It fails closed
// like Authorize: a setting that is unset, malformed or not a boolean is an error (a 500) for a guest.
func (s *Service) AuthorizeHeatmap(ctx context.Context) error {
	if access.RoleOf(ctx) == access.Admin {
		return nil
	}
	on, err := s.guestHeatmap(ctx)
	if err != nil {
		return err
	}
	if !on {
		return fmt.Errorf("period: the heatmap is hidden from guests: %w", errs.ErrForbidden)
	}
	return nil
}

// guestHeatmap reads the guest_heatmap setting. Its errors never wrap a typed one: an unset setting is a 500.
func (s *Service) guestHeatmap(ctx context.Context) (bool, error) {
	raw, err := s.store.Setting(ctx, persistence.SettingGuestHeatmap)
	if errors.Is(err, errs.ErrNotFound) {
		return false, fmt.Errorf("period: %s is unset", persistence.SettingGuestHeatmap) // not a 404
	}
	if err != nil {
		return false, fmt.Errorf("period: read %s: %w", persistence.SettingGuestHeatmap, err)
	}
	var on *bool
	if err := json.Unmarshal(raw, &on); err != nil {
		return false, fmt.Errorf("period: %s is malformed (%T)", persistence.SettingGuestHeatmap, err)
	}
	if on == nil {
		return false, fmt.Errorf("period: %s is null", persistence.SettingGuestHeatmap)
	}
	return *on, nil
}

// Viewer is what a caller may use (ADR-0014 amendment 2026-12-13): the frontend offers only these.
type Viewer struct {
	Timeframes               []timeframe.Kind // in canonical order; never nil
	Heatmap                  bool
	CustomRangeMinimumMonths int // 1 for a guest, 0 for the admin
}

// Viewer answers what the caller may use, by the rules Authorize and AuthorizeHeatmap enforce: the admin every kind,
// the heatmap and any custom range; a guest the guest access settings (a kind this binary doesn't know left out) and
// custom ranges of at least a month. It fails closed like them.
func (s *Service) Viewer(ctx context.Context) (Viewer, error) {
	if access.RoleOf(ctx) == access.Admin {
		return Viewer{Timeframes: timeframe.Kinds(), Heatmap: true}, nil
	}
	kinds, err := s.guestKinds(ctx)
	if err != nil {
		return Viewer{}, err
	}
	heatmap, err := s.guestHeatmap(ctx)
	if err != nil {
		return Viewer{}, err
	}
	return Viewer{Timeframes: timeframe.Canonical(kinds), Heatmap: heatmap, CustomRangeMinimumMonths: 1}, nil
}
