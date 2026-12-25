package settings

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// ErrInvalid is a value the settings API wouldn't store. It never quotes the value.
var ErrInvalid = errors.New("settings: not a valid value of a setting the admin can change")

// Check returns value, the JSON of the setting key, as the settings API would store it. ErrInvalid for one it would refuse, and
// for a key it doesn't offer. A restore stores no other (ADR-0019).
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
		return mustJSON(canonical), nil
	case persistence.SettingGuestHeatmap, persistence.SettingGuestShowMore, persistence.SettingCoverArt:
		on, err := strictly[bool](value)
		if err != nil {
			return nil, err
		}
		return mustJSON(on), nil
	case persistence.SettingGuestRewind:
		return checkRewind(value)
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

// checkRewind is Check for guest_rewind: every member is there, and every reach is one the settings offer.
func checkRewind(value json.RawMessage) (json.RawMessage, error) {
	type kind struct {
		Enabled   *bool `json:"enabled"`
		Unlimited *bool `json:"unlimited"`
		Lookback  *int  `json:"lookback"`
	}
	v, err := strictly[struct {
		Year            kind  `json:"year"`
		Month           kind  `json:"month"`
		Week            kind  `json:"week"`
		AllTime         *bool `json:"allTime"`
		SingleDays      *bool `json:"singleDays"`
		ListeningHabits *bool `json:"listeningHabits"`
	}](value)
	if err != nil || v.AllTime == nil || v.SingleDays == nil || v.ListeningHabits == nil {
		return nil, ErrInvalid
	}
	out := rewind.Access{AllTime: *v.AllTime, SingleDays: *v.SingleDays, ListeningHabits: *v.ListeningHabits}
	for _, k := range []struct {
		from kind
		to   *rewind.KindAccess
	}{{v.Year, &out.Year}, {v.Month, &out.Month}, {v.Week, &out.Week}} {
		if k.from.Enabled == nil || k.from.Unlimited == nil || k.from.Lookback == nil {
			return nil, ErrInvalid
		}
		*k.to = rewind.KindAccess{Enabled: *k.from.Enabled, Reach: rewind.Reach{All: *k.from.Unlimited, Previous: *k.from.Lookback}}
	}
	if !out.Valid() {
		return nil, ErrInvalid
	}
	return mustJSON(out), nil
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
