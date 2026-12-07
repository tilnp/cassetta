package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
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
// *errs.ValidationError naming /intervalHours ("enum"), also when the sync is off.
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
	if err := s.store.SetSetting(ctx, persistence.SettingSyncSchedule, value); err != nil {
		return SyncSchedule{}, fmt.Errorf("settings: store %s: %w", persistence.SettingSyncSchedule, err)
	}
	return sch, nil
}
