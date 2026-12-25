package rewind

import (
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Bookends are the first and the last listen of a year, as they were, also hidden ones; of all time and of the current year only
// the first (Last nil), as the last one is just the latest.
type Bookends struct {
	First Listen
	Last  *Listen
}

// Listen is one listen: its track with the credit it had, and its local time (timeframe.DayOf's seconds).
type Listen struct {
	Track Entry
	At    int64
}

// bookends is for the admin only, whatever guests may see (ADR-0034): a card that left out hidden listens would tell a guest
// something untrue, one that didn't would tell too much.
func (v view) bookends() *Bookends {
	year := v.span.kind == timeframe.Year
	if !v.Admin || v.facts.Plays == 0 || !year && v.span.kind != timeframe.AllTime {
		return nil
	}
	listen := func(p rewind.Play) Listen { return Listen{Track: *v.listen(heard{p.Track, p.Credit}), At: p.At} }
	out := &Bookends{First: listen(v.facts.First)}
	if year && v.Today > v.period.Last {
		last := listen(v.facts.Last)
		out.Last = &last
	}
	return out
}
