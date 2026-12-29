package rewind

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Access is what guests may see of Rewind (ADR-0034), stored as the setting guest_rewind.
type Access struct {
	Year            KindAccess `json:"year"`
	Month           KindAccess `json:"month"`
	Week            KindAccess `json:"week"`
	AllTime         bool       `json:"allTime"`         // it has no reach
	SingleDays      bool       `json:"singleDays"`      // what a single day held: bars per day, top days, streaks, exact dates
	ListeningHabits bool       `json:"listeningHabits"` // plays per hour and per weekday
}

// KindAccess is whether guests may open a kind of Rewind, and how far back.
type KindAccess struct {
	Enabled bool `json:"enabled"`
	Reach
}

// MaxPrevious is the largest number of previous periods a reach can name; more is every one.
const MaxPrevious = 999

// DefaultAccess is what guests may see on a new installation: years and months, as far back as AccessFromKinds has them.
func DefaultAccess() Access {
	return AccessFromKinds([]timeframe.Kind{timeframe.Year, timeframe.Month})
}

// AccessFromKinds is the access of an installation from before Rewind (0.3 and older), or of a backup of one, from the timeframe kinds its
// guests could use: a calendar kind that is off for them stays off, one that is on gets the default reach, everything else starts off.
func AccessFromKinds(guests []timeframe.Kind) Access {
	kind := func(k timeframe.Kind, previous int) KindAccess {
		return KindAccess{Enabled: slices.Contains(guests, k), Reach: Reach{Previous: previous}}
	}
	return Access{Year: kind(timeframe.Year, 5), Month: kind(timeframe.Month, 12), Week: kind(timeframe.Week, 4)}
}

// Any reports whether guests may open any period.
func (a Access) Any() bool { return a.Year.Enabled || a.Month.Enabled || a.Week.Enabled || a.AllTime }

// Valid reports whether every reach is one the settings offer, those that don't count at the moment too.
func (a Access) Valid() bool {
	for _, k := range []KindAccess{a.Year, a.Month, a.Week} {
		if k.Previous < 0 || k.Previous > MaxPrevious {
			return false
		}
	}
	return true
}

// errAccess never quotes what was read.
var errAccess = errors.New("rewind: not an access")

// ParseAccess reads a stored or restored Access: every member is there, no other, and every reach is one the settings offer.
func ParseAccess(raw []byte) (Access, error) {
	type kind struct {
		Enabled   *bool `json:"enabled"`
		Unlimited *bool `json:"unlimited"`
		Lookback  *int  `json:"lookback"`
	}
	var v struct {
		Year            kind  `json:"year"`
		Month           kind  `json:"month"`
		Week            kind  `json:"week"`
		AllTime         *bool `json:"allTime"`
		SingleDays      *bool `json:"singleDays"`
		ListeningHabits *bool `json:"listeningHabits"`
	}
	err := jsonv2.Unmarshal(raw, &v, jsonv2.RejectUnknownMembers(true))
	if err != nil || v.AllTime == nil || v.SingleDays == nil || v.ListeningHabits == nil {
		return Access{}, errAccess
	}
	out := Access{AllTime: *v.AllTime, SingleDays: *v.SingleDays, ListeningHabits: *v.ListeningHabits}
	for _, k := range []struct {
		from kind
		to   *KindAccess
	}{{v.Year, &out.Year}, {v.Month, &out.Month}, {v.Week, &out.Week}} {
		if k.from.Enabled == nil || k.from.Unlimited == nil || k.from.Lookback == nil {
			return Access{}, errAccess
		}
		*k.to = KindAccess{Enabled: *k.from.Enabled, Reach: Reach{All: *k.from.Unlimited, Previous: *k.from.Lookback}}
	}
	if !out.Valid() {
		return Access{}, errAccess
	}
	return out, nil
}
