package rewind

import (
	"math"

	"github.com/tilnp/cassetta/internal/domain/rewind"
)

// Main is the card every period has: what was heard, and how it changed. The artists, albums and tracks are the different
// ones; a guest's leave out what the charts leave out, so a number never reveals a hidden entity (ADR-0012).
type Main struct {
	Plays, DurationMS, DaysActive int64
	Artists, Releases, Tracks     int64
	Change                        *Change
}

// Change is how the numbers changed against the previous period, in percent, rounded; nil for one that was 0 then.
type Change struct {
	With     rewind.Period // the previous period
	SameDays bool          // compared with its same days only, because the period isn't over
	Plays, DurationMS, DaysActive,
	Artists, Releases, Tracks *int64
}

func (v view) main() Main {
	m := v.totals(v.facts)
	if v.prev == nil || !v.whole { // a part of the days would make every number look grown
		return m
	}
	was := v.totals(v.prev)
	with, _ := v.period.Previous()
	m.Change = &Change{
		With: with, SameDays: v.Today <= v.period.Last,
		Plays: percent(m.Plays, was.Plays), DurationMS: percent(m.DurationMS, was.DurationMS), DaysActive: percent(m.DaysActive, was.DaysActive),
		Artists: percent(m.Artists, was.Artists), Releases: percent(m.Releases, was.Releases), Tracks: percent(m.Tracks, was.Tracks),
	}
	return m
}

// totals are the numbers of some days as the viewer may see them.
func (v view) totals(f *rewind.Facts) Main {
	return Main{
		Plays: f.Plays, DurationMS: f.DurationMS, DaysActive: int64(len(f.Days)),
		Artists: v.count(f.Artists), Releases: v.count(f.Releases), Tracks: v.count(f.Tracks),
	}
}

// count is a number of entities as the viewer may know it.
func (v view) count(c rewind.Counts) int64 {
	if v.Admin {
		return c.All
	}
	return c.Shown
}

func percent(now, was int64) *int64 {
	if was == 0 {
		return nil
	}
	return new(int64(math.Round(float64(now-was) / float64(was) * 100)))
}
