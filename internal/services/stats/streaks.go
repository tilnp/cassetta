package stats

import (
	"context"
	"errors"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Streak is a run of consecutive local days (timeframe.DayOf) each with at least one counted listen: its first and
// last day, both included, and its length. Days 0 is no streak (First and Last unused).
type Streak struct {
	Days        int64
	First, Last int64
}

// Streaks are a resolved timeframe's longest streak and, when the timeframe includes today, the current one. Dated
// is whether the caller may see their days: without it First and Last are 0 and unused, only Days counts. ActiveDays
// and AverageDailyPlays are counts over days, shown to every caller (ADR-0014 amendment 2026-12-13).
type Streaks struct {
	Range             timeframe.Range
	Longest           Streak
	Current           *Streak // nil when the timeframe doesn't include today
	Dated             bool
	ActiveDays        int64   // days with a counted listen
	AverageDailyPlays float64 // plays ÷ calendar days (averageDays)
}

// Streaks finds the longest streak inside the timeframe (the earliest on a tie; a run crossing the timeframe's edge
// is cut there) and, when the timeframe includes today, the current one: the run ending today, or yesterday when
// today has no listen yet; else 0. A day counts when it has a counted listen (excluded = 0, ADR-0012); a DST day is
// one day (ADR-0014). A streak's days name single days, so the caller sees them only where it may see the heatmap
// (period.AuthorizeHeatmap: a guest only with guest_heatmap on); its length always (ADR-0014 amendment 2026-12-13).
// Any other error of that check fails closed. It also counts the days with plays and the average daily plays
// (averageDays), for every caller.
func (s *Service) Streaks(ctx context.Context, q Query) (Streaks, error) {
	return answer(ctx, s.results, func(ctx context.Context) (Streaks, error) { return s.readStreaks(ctx, q) })
}

func (s *Service) readStreaks(ctx context.Context, q Query) (Streaks, error) {
	sc, err := s.resolve(ctx, q)
	if err != nil {
		return Streaks{}, err
	}
	out := Streaks{Range: sc.rng, Dated: true}
	switch err := s.period.AuthorizeHeatmap(ctx); {
	case errors.Is(err, errs.ErrForbidden):
		out.Dated = false
	case err != nil:
		return Streaks{}, err
	}
	var days []int64
	var plays int64
	if sc.found {
		counts, err := s.heatmap(ctx, sc)
		if err != nil {
			return Streaks{}, err
		}
		days = make([]int64, len(counts))
		for i, c := range counts {
			days[i] = c.Day
			plays += c.Plays
		}
	}
	out.ActiveDays = int64(len(days))
	if n := averageDays(sc.rng, sc.today, days); plays > 0 && n > 0 {
		out.AverageDailyPlays = float64(plays) / float64(n)
	}
	out.Longest = undated(LongestStreak(days), out.Dated)
	if sc.rng.Contains(sc.today) {
		c := undated(current(days, sc.today, sc.rng), out.Dated)
		out.Current = &c
	}
	return out, nil
}

// averageDays is how many days the average daily plays divide by (ADR-0014 amendments 2026-12-13 and 2026-12-15): a
// rolling window its length (the last 24 hours 1, though they span two local days); a timeframe of calendar days
// that includes today its days up to today, any other all its days; all time from the first day with plays to today
// (to the last day with plays, should one lie after today). days are ascending; without them all time has no days.
func averageDays(r timeframe.Range, today int64, days []int64) int64 {
	if n := r.Kind.WindowDays(); n > 0 {
		return n
	}
	if r.All {
		if len(days) == 0 {
			return 0
		}
		return max(today, days[len(days)-1]) - days[0] + 1
	}
	if r.Contains(today) {
		return today - r.First + 1
	}
	return r.Last - r.First + 1
}

// undated is st without its days unless dated.
func undated(st Streak, dated bool) Streak {
	if !dated {
		st.First, st.Last = 0, 0
	}
	return st
}

// LongestStreak is the longest run of consecutive days in days (ascending, distinct), the earliest on a tie.
func LongestStreak(days []int64) Streak {
	var best, run Streak
	for _, d := range days {
		if run.Days > 0 && d == run.Last+1 {
			run.Last, run.Days = d, run.Days+1
		} else {
			run = Streak{Days: 1, First: d, Last: d}
		}
		if run.Days > best.Days {
			best = run
		}
	}
	return best
}

// current is the run ending today, or yesterday when today has no listen (and yesterday is in the range).
func current(days []int64, today int64, r timeframe.Range) Streak {
	set := make(map[int64]bool, len(days))
	for _, d := range days {
		set[d] = true
	}
	end := today
	if !set[end] {
		end = today - 1
		if !set[end] || !r.Contains(end) {
			return Streak{}
		}
	}
	s := Streak{Days: 1, First: end, Last: end}
	for set[s.First-1] {
		s.First--
		s.Days++
	}
	return s
}
