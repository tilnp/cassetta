package rewind

import (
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

// AccessFromKinds is the access of an installation that has none yet, from the timeframe kinds its guests may use: a calendar
// kind that is off for them stays off, one that is on gets the default reach, everything else starts off. For the default kinds
// it is the default of a new installation.
func AccessFromKinds(guests []timeframe.Kind) Access {
	kind := func(k timeframe.Kind, previous int) KindAccess {
		return KindAccess{Enabled: slices.Contains(guests, k), Reach: Reach{Previous: previous}}
	}
	return Access{Year: kind(timeframe.Year, 5), Month: kind(timeframe.Month, 12), Week: kind(timeframe.Week, 4)}
}

// Valid reports whether every reach is one the settings offer, those that don't count at the moment too.
func (a Access) Valid() bool {
	for _, k := range []KindAccess{a.Year, a.Month, a.Week} {
		if k.Previous < 0 || k.Previous > MaxPrevious {
			return false
		}
	}
	return true
}
