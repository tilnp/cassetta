package stats

import (
	"context"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Streak is a run of consecutive local days (timeframe.DayOf) each with at least one counted listen: its first and
// last day, both included, and its length. Days 0 is no streak (First and Last unused).
type Streak struct {
	Days        int64
	First, Last int64
}

// Streaks are a resolved timeframe's longest streak and, when the timeframe includes today, the current one.
type Streaks struct {
	Range   timeframe.Range
	Longest Streak
	Current *Streak // nil when the timeframe doesn't include today
}

// Streaks finds the longest streak inside the timeframe (the earliest on a tie; a run crossing the timeframe's edge
// is cut there) and, when the timeframe includes today, the current one: the run ending today, or yesterday when
// today has no listen yet; else 0. A day counts when it has a counted listen (excluded = 0, ADR-0012); a DST day is
// one day (ADR-0014).
func (s *Service) Streaks(ctx context.Context, q Query) (Streaks, error) {
	sc, err := s.resolve(ctx, q)
	if err != nil {
		return Streaks{}, err
	}
	out := Streaks{Range: sc.rng}
	var days []int64
	if sc.found {
		counts, err := s.store.Heatmap(ctx, sc.read)
		if err != nil {
			return Streaks{}, err
		}
		days = make([]int64, len(counts))
		for i, c := range counts {
			days[i] = c.Day
		}
	}
	out.Longest = longest(days)
	if sc.rng.Contains(sc.today) {
		c := current(days, sc.today, sc.rng)
		out.Current = &c
	}
	return out, nil
}

// longest is the longest run of consecutive days in days (ascending, distinct), the earliest on a tie.
func longest(days []int64) Streak {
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
