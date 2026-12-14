// Package timeframe names the kinds of timeframe statistics are shown for (ADR-0014).
package timeframe

import "slices"

// Kind is a kind of timeframe.
type Kind string

// The kinds (ADR-0014 amendments 2026-12-07 and 2026-12-14).
const (
	Last24Hours Kind = "last-24-hours" // rolling presets: the last 86,400 s of local_ts
	Last7Days   Kind = "last-7-days"   // whole local days ending with today
	Last30Days  Kind = "last-30-days"  //
	Last365Days Kind = "last-365-days" //
	Day         Kind = "day"           // calendar anchors
	Week        Kind = "week"          // ISO week
	Month       Kind = "month"         //
	Year        Kind = "year"          //
	Custom      Kind = "custom"        // a range of days
	AllTime     Kind = "all-time"      //
)

var kinds = []Kind{Last24Hours, Last7Days, Last30Days, Last365Days, Day, Week, Month, Year, Custom, AllTime}

// Kinds lists every kind, in their canonical order.
func Kinds() []Kind { return slices.Clone(kinds) }

// Valid reports whether k is a kind.
func (k Kind) Valid() bool { return slices.Contains(kinds, k) }

// DefaultGuestKinds are the kinds guests may use on a new installation (ADR-0014 amendment 2026-12-14): the
// overview's last 30 and 365 days and all time, Rewind's month and year. Finer kinds show when and how often the
// owner listened, so guests get them only once the admin turns them on.
func DefaultGuestKinds() []Kind { return []Kind{Last30Days, Last365Days, Month, Year, AllTime} }

// Canonical returns the valid kinds of ks in the order of Kinds, each once; never nil.
func Canonical(ks []Kind) []Kind {
	out := []Kind{}
	for _, k := range kinds {
		if slices.Contains(ks, k) {
			out = append(out, k)
		}
	}
	return out
}
