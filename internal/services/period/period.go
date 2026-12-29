// Package period decides which timeframes a caller may see statistics for (ADR-0014, ADR-0015).
package period

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Service authorizes timeframes.
type Service struct {
	store persistence.SettingsStore
	now   func() time.Time
}

// Options configure the service; zero values take the defaults.
type Options struct {
	Now func() time.Time // the clock of the viewer's today; time.Now by default
}

// NewService returns the period service.
func NewService(store persistence.SettingsStore, opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Service{store: store, now: opts.Now}
}

// Zone reads the configured zone of local_ts (ADR-0014), loaded from the embedded tzdata. Its errors never wrap a
// typed one: an unset, malformed or unknown zone is a 500.
func Zone(ctx context.Context, set persistence.SettingReader) (*time.Location, error) {
	raw, err := set.Setting(ctx, persistence.SettingTimezone)
	if errors.Is(err, errs.ErrNotFound) {
		return nil, fmt.Errorf("period: %s is unset", persistence.SettingTimezone) // not a 404
	}
	if err != nil {
		return nil, fmt.Errorf("period: read %s: %w", persistence.SettingTimezone, err)
	}
	var name string
	if err := json.Unmarshal(raw, &name); err != nil {
		return nil, fmt.Errorf("period: %s is malformed (%T)", persistence.SettingTimezone, err)
	}
	loc, err := domaintime.LoadZone(name)
	if err != nil {
		return nil, fmt.Errorf("period: %s is no zone this binary knows", persistence.SettingTimezone)
	}
	return loc, nil
}

var unknownKind = &errs.ValidationError{Fields: []errs.FieldError{{Path: "timeframe", Rule: "enum"}}}

// Authorize allows the admin every timeframe, and a guest only a kind in the guest_timeframes setting (ADR-0014
// amendment), never a calendar kind, and only a custom range of whole calendar months (ADR-0014 amendment 2026-12-13: never finer than a
// month, so ranges can't be differenced to a day); a refusal is errs.ErrForbidden. Every stats operation (M7)
// calls it with the parsed timeframe before it reads anything. A kind that isn't one is a *errs.ValidationError
// naming "timeframe". It fails closed: a guest whose setting can't be read gets an error (a 500), never the
// statistics.
func (s *Service) Authorize(ctx context.Context, spec timeframe.Spec) error {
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
	if spec.Kind == timeframe.Custom && !spec.WholeMonths() {
		return fmt.Errorf("period: a guest's custom range isn't whole calendar months: %w", errs.ErrForbidden)
	}
	return nil
}

// AuthorizeAny allows the admin, and a guest only while at least one timeframe or kind of Rewind is open to guests: what belongs
// to no timeframe, a cover, is shown to those who may see some statistics. A refusal is errs.ErrForbidden; it fails closed like
// Authorize.
func (s *Service) AuthorizeAny(ctx context.Context) error {
	if access.RoleOf(ctx) == access.Admin {
		return nil
	}
	shown, err := s.guestKinds(ctx)
	if err != nil {
		return err
	}
	if len(shown) > 0 {
		return nil
	}
	rewinds, err := guestRewind(ctx, s.store)
	if err != nil {
		return err
	}
	if !rewinds.Any() {
		return fmt.Errorf("period: no timeframe is open to guests: %w", errs.ErrForbidden)
	}
	return nil
}

// guestKinds reads the guest_timeframes setting, without the calendar kinds that 0.5 and older stored there: they aren't for guests any more
// (ADR-0014 amendment 2026-12-29). Every rule for guests reads the kinds here. Its errors never wrap a typed one: an unset setting is a 500.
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
	return timeframe.ForGuests(shown), nil
}

// AuthorizeHeatmap allows the admin the heatmap, and a guest only when the guest_heatmap setting is on (it shows
// plays per day; on by default, ADR-0014 amendment 2026-12-14); a refusal is errs.ErrForbidden. It fails closed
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
	return guestBool(ctx, s.store, persistence.SettingGuestHeatmap)
}

// guestBool reads a JSON boolean guest setting. Its errors never wrap a typed one: unset, malformed or null is a
// 500.
func guestBool(ctx context.Context, set persistence.SettingReader, key string) (bool, error) {
	raw, err := set.Setting(ctx, key)
	if errors.Is(err, errs.ErrNotFound) {
		return false, fmt.Errorf("period: %s is unset", key) // not a 404
	}
	if err != nil {
		return false, fmt.Errorf("period: read %s: %w", key, err)
	}
	var on *bool
	if err := json.Unmarshal(raw, &on); err != nil {
		return false, fmt.Errorf("period: %s is malformed (%T)", key, err)
	}
	if on == nil {
		return false, fmt.Errorf("period: %s is null", key)
	}
	return *on, nil
}

// Top-list caps (ADR-0012 amendment 2026-12-14): the most entries of a top list a viewer gets.
const (
	MaxTopListLimit   = 500         // the API's limit maximum: one page's most entries, and the admin's viewer value
	NoTopListCap      = math.MaxInt // the admin's cap: none, any rank can be paged to
	GuestTopListLimit = 10          // a guest's: the overview's lists (5 artists, 5 albums, 10 tracks)
	GuestShowMoreTop  = 25          // a guest's with guest_show_more: the "Show more" dialog's top 25
)

// TopListLimit is the caller's top-list cap: the admin none (NoTopListCap), a guest GuestTopListLimit, or
// GuestShowMoreTop with the guest_show_more setting on. It fails closed like AuthorizeHeatmap: a setting that is
// unset, malformed or not a boolean is an error (a 500) for a guest.
func (s *Service) TopListLimit(ctx context.Context) (int, error) {
	if access.RoleOf(ctx) == access.Admin {
		return NoTopListCap, nil
	}
	more, err := guestBool(ctx, s.store, persistence.SettingGuestShowMore)
	if err != nil {
		return 0, err
	}
	if more {
		return GuestShowMoreTop, nil
	}
	return GuestTopListLimit, nil
}

// Viewer is what a caller may use (ADR-0014 amendment 2026-12-13): the frontend offers only these.
type Viewer struct {
	Timeframes             []timeframe.Kind // in canonical order; never nil
	Heatmap                bool
	CustomRangeWholeMonths bool             // true for a guest, false for the admin
	TopListLimit           int              // a guest's top-list cap (TopListLimit); the admin's MaxTopListLimit, one page (no cap)
	Rewind                 []rewind.Opening // what the caller may open of Rewind (ADR-0034); never nil
	Today                  int64            // the local day (timeframe.DayOf) of now in the configured zone
}

// Viewer answers what the caller may use, by the rules Authorize, AuthorizeHeatmap, TopListLimit and AuthorizeRewind enforce: the admin
// every kind, the heatmap, any custom range and MaxTopListLimit (one page: the admin's lists have no cap, so never
// TopListLimit's NoTopListCap, which the spec's maximum of 500 refuses); a guest the guest access settings (a calendar kind and one
// this binary doesn't know left out) and custom ranges of whole calendar months. Both get today in the configured zone, the day the statistics' current
// periods end with. It fails closed like them, and on a zone it can't read.
func (s *Service) Viewer(ctx context.Context) (Viewer, error) {
	v := Viewer{Timeframes: timeframe.Kinds(), Heatmap: true, TopListLimit: MaxTopListLimit}
	if access.RoleOf(ctx) != access.Admin {
		kinds, err := s.guestKinds(ctx)
		if err != nil {
			return Viewer{}, err
		}
		heatmap, err := s.guestHeatmap(ctx)
		if err != nil {
			return Viewer{}, err
		}
		limit, err := s.TopListLimit(ctx)
		if err != nil {
			return Viewer{}, err
		}
		v = Viewer{
			Timeframes: kinds, Heatmap: heatmap, CustomRangeWholeMonths: true, TopListLimit: limit,
		}
	}
	rv, err := s.RewindViewer(ctx)
	if err != nil {
		return Viewer{}, err
	}
	v.Rewind, v.Today = rv.Openings(), rv.Today
	return v, nil
}
