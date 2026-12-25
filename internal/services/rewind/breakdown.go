package rewind

import (
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Breakdown is the period in parts: a week's and a month's days, a year's months, all time's years, up to today, those
// without listens too.
type Breakdown struct {
	By   timeframe.Kind // Day, Month or Year
	Bars []Bar
}

// Bar is a part: its day ("2025-03-14") or its address, and a month's most played track (nil when nothing the charts show
// was heard).
type Bar struct {
	Of                string
	Plays, DurationMS int64
	Track             *Entry
}

// breakdown is nil without listens, and for a guest who may not see what such parts held: days need "Single days", months
// and years that guests may open those kinds at all, however far back (ADR-0034).
func (v view) breakdown() *Breakdown {
	if v.facts.Plays == 0 {
		return nil
	}
	by := timeframe.Day
	first := v.span.first
	switch v.span.kind {
	case timeframe.Year:
		by = timeframe.Month
	case timeframe.AllTime:
		by, first = timeframe.Year, v.facts.Days[0].Day
	}
	if by == timeframe.Day && !v.SeesDays() || by != timeframe.Day && !v.SeesKind(by) {
		return nil
	}
	tracks := map[int64]*Entry{} // by the first day of their month
	if by == timeframe.Month {
		for _, b := range v.facts.Buckets {
			tracks[b.First] = v.track(b.Track, b.TrackPlays)
		}
	}
	out := &Breakdown{By: by}
	days := v.facts.Days
	for day := first; day <= v.span.last; {
		bar, last := Bar{Of: timeframe.Date(day)}, day
		if by != timeframe.Day {
			p := rewind.Of(by, day)
			bar, last = Bar{Of: p.String(), Track: tracks[p.First]}, p.Last
		}
		for len(days) > 0 && days[0].Day <= last {
			bar.Plays += days[0].Plays
			bar.DurationMS += days[0].DurationMS
			days = days[1:]
		}
		out.Bars = append(out.Bars, bar)
		day = last + 1
	}
	return out
}
