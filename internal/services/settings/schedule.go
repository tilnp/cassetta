package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
)

// SyncSchedule is whether and how often the ListenBrainz sync runs (ADR-0017). The M6 scheduler aligns the runs to
// local midnight, so the interval divides a day.
type SyncSchedule struct {
	Enabled       bool `json:"enabled"`
	IntervalHours int  `json:"intervalHours"`
}

// DefaultSyncSchedule is a new installation's: on, every 6 hours.
func DefaultSyncSchedule() SyncSchedule { return SyncSchedule{Enabled: true, IntervalHours: 6} }

var syncIntervals = []int{1, 2, 3, 4, 6, 8, 12, 24}

// SyncIntervals are the intervals a SyncSchedule may have, in hours: those that divide a day.
func SyncIntervals() []int { return slices.Clone(syncIntervals) }

func (s SyncSchedule) valid() bool { return slices.Contains(syncIntervals, s.IntervalHours) }

// SetSyncSchedule stores the sync schedule and returns it; admin only. An interval not in SyncIntervals is a
// *errs.ValidationError naming /intervalHours ("enum"), also when the sync is off. See write for errs.ErrUnavailable.
func (s *Service) SetSyncSchedule(ctx context.Context, sch SyncSchedule) (SyncSchedule, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return SyncSchedule{}, fmt.Errorf("settings: %w", err)
	}
	if !sch.valid() {
		return SyncSchedule{}, &errs.ValidationError{Fields: []errs.FieldError{{Path: "/intervalHours", Rule: "enum"}}}
	}
	value, err := json.Marshal(sch)
	if err != nil {
		return SyncSchedule{}, fmt.Errorf("settings: %w", err)
	}
	if err := s.write(ctx, func(ctx context.Context) error {
		return s.store.SetSetting(ctx, persistence.SettingSyncSchedule, value)
	}); err != nil {
		return SyncSchedule{}, fmt.Errorf("settings: store %s: %w", persistence.SettingSyncSchedule, err)
	}
	if s.onSchedule != nil {
		s.onSchedule()
	}
	return sch, nil
}

// OnScheduleChange registers fn, called after each stored change of the sync schedule: it wakes the scheduler.
// Register it before the service is used.
func (s *Service) OnScheduleChange(fn func()) { s.onSchedule = fn }

// SyncConfig is what the sync scheduler reads (ADR-0017): the schedule and the configured zone. It checks no role:
// the scheduler runs no request, and the API doesn't offer it. A missing or malformed setting, or a zone this
// binary doesn't know, is an error.
func (s *Service) SyncConfig(ctx context.Context) (SyncSchedule, *time.Location, error) {
	var sch SyncSchedule
	if err := read(ctx, s.store, persistence.SettingSyncSchedule, &sch); err != nil {
		return SyncSchedule{}, nil, err
	}
	if !sch.valid() {
		return SyncSchedule{}, nil, fmt.Errorf("settings: %s has an invalid interval", persistence.SettingSyncSchedule)
	}
	var zone string
	if err := read(ctx, s.store, persistence.SettingTimezone, &zone); err != nil {
		return SyncSchedule{}, nil, err
	}
	loc, err := domaintime.LoadZone(zone)
	if err != nil {
		return SyncSchedule{}, nil, fmt.Errorf("settings: %s is no zone this binary knows", persistence.SettingTimezone)
	}
	return sch, loc, nil
}
