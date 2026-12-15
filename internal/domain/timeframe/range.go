package timeframe

import (
	"math"
	"time"

	domaintime "github.com/tilnp/cassetta/internal/domain/time"
)

// Range is a resolved timeframe: the half-open local_ts range [Start, End) statistics read (ADR-0014), and its first
// and last local day (DayOf numbers, both included). All time is the whole int64 range, without days.
type Range struct {
	Kind        Kind
	Start, End  int64
	First, Last int64 // unused when All
	All         bool
}

// presetDays is how many days, today included, a rolling preset covers.
var presetDays = map[Kind]int64{Last7Days: 7, Last30Days: 30, Last365Days: 365}

// WindowDays is a rolling window's length in days: the last 24 hours 1, the other presets their whole days (ADR-0014
// amendment 2026-12-15: the average daily plays divide by it). 0 for a timeframe of calendar days and for all time.
func (k Kind) WindowDays() int64 {
	if k == Last24Hours {
		return 1
	}
	return presetDays[k]
}

// Range resolves the timeframe. The last 24 hours end now; the other rolling presets end with today, the local day of now in loc (ADR-0014: computed
// from the current wall clock in the configured zone); anchors and custom ranges name local days and don't depend
// on now or loc. A local day is 86,400 s of local_ts, so no DST arithmetic happens here or in a query.
func (s Spec) Range(now time.Time, loc *time.Location) Range {
	r := Range{Kind: s.Kind}
	switch {
	case s.Kind == AllTime:
		r.Start, r.End, r.All = math.MinInt64, math.MaxInt64, true
		return r
	case s.Kind == Last24Hours:
		// The last 24 hours of local wall-clock time up to now (ADR-0014 amendment 2026-12-14): on a DST night 23
		// or 25 real hours, as a DST day is. Its days are the one it starts in and today. During the second pass of
		// a fall-back night's repeated hour it leaves out listens from the first pass's later minutes (their
		// local_ts lies after now's): an accepted limit (ADR-0014 amendment 2026-12-15).
		now := domaintime.LocalTS(now.Unix(), loc)
		r.Start, r.End = now-SecondsPerDay, now+1
		r.First, r.Last = DayOf(r.Start), DayOf(now)
		return r
	case presetDays[s.Kind] > 0:
		r.Last = Today(now, loc)
		r.First = r.Last - presetDays[s.Kind] + 1
	default:
		r.First, r.Last = s.first, s.last
	}
	r.Start, r.End = r.First*SecondsPerDay, (r.Last+1)*SecondsPerDay
	return r
}

// Today is the local day of now in loc.
func Today(now time.Time, loc *time.Location) int64 {
	return DayOf(domaintime.LocalTS(now.Unix(), loc))
}

// Contains reports whether the local day is in the range.
func (r Range) Contains(day int64) bool {
	return r.All || (r.First <= day && day <= r.Last)
}
