package settings

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/theme"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// ErrInvalid is a value the settings API wouldn't store. It never quotes the value.
var ErrInvalid = errors.New("settings: not a valid value of a setting the admin can change")

// Check returns value, the JSON of the setting key, as the settings API would store it. ErrInvalid for one it would refuse, and
// for a key it doesn't offer. A restore stores no other (ADR-0019). Three exceptions:
//   - The calendar kinds of guest_timeframes, which 0.5 and older offered, stay in it: Seed fills guest_rewind from them when a backup, or
//     the database it was made from, has none (ADR-0034).
//   - Cards of Rewind that this version doesn't know are left out, not refused: a later version may have stored them.
//   - A chosen theme that this version doesn't know is none chosen, for the same reason (ADR-0035).
func Check(key string, value json.RawMessage) (json.RawMessage, error) {
	switch key {
	case persistence.SettingTimezone:
		zone, err := strictly[string](value)
		if err != nil {
			return nil, err
		}
		if _, err := domaintime.LoadZone(zone); err != nil {
			return nil, ErrInvalid
		}
		return mustJSON(zone), nil
	case persistence.SettingGuestTimeframes:
		kinds, err := strictly[[]timeframe.Kind](value)
		if err != nil {
			return nil, err
		}
		canonical := timeframe.Canonical(kinds) // without unknown and repeated ones
		if len(canonical) != len(kinds) {
			return nil, ErrInvalid
		}
		return mustJSON(canonical), nil // the calendar ones too
	case persistence.SettingGuestHeatmap, persistence.SettingGuestShowMore, persistence.SettingCoverArt, persistence.SettingShortcuts:
		on, err := strictly[bool](value)
		if err != nil {
			return nil, err
		}
		return mustJSON(on), nil
	case persistence.SettingGuestRewind:
		a, err := rewind.ParseAccess(value)
		if err != nil {
			return nil, ErrInvalid
		}
		return mustJSON(a), nil
	case persistence.SettingRewindCards:
		off, err := rewind.ParseSwitchedOff(value)
		if err != nil {
			return nil, ErrInvalid
		}
		return mustJSON(off), nil
	case persistence.SettingThemes:
		t, err := theme.Parse(value)
		if err != nil {
			return nil, ErrInvalid
		}
		return mustJSON(t), nil
	case persistence.SettingSyncSchedule:
		v, err := strictly[struct {
			Enabled       *bool `json:"enabled"`
			IntervalHours *int  `json:"intervalHours"`
		}](value)
		if err != nil || v.Enabled == nil || v.IntervalHours == nil {
			return nil, ErrInvalid
		}
		s := SyncSchedule{Enabled: *v.Enabled, IntervalHours: *v.IntervalHours}
		if !s.valid() {
			return nil, ErrInvalid
		}
		return mustJSON(s), nil
	default:
		return nil, ErrInvalid
	}
}

// strictly decodes one JSON value that isn't null: no unknown member, no other type.
func strictly[T any](value json.RawMessage) (T, error) {
	var v *T
	if err := jsonv2.Unmarshal(value, &v, jsonv2.RejectUnknownMembers(true)); err != nil || v == nil {
		var zero T
		return zero, ErrInvalid
	}
	return *v, nil
}
