package rewind

import (
	"cmp"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/stats"
)

const maxTopDays = 3

// TopDays are the days with the most plays (the earlier one of equals first) and the longest streak within the period.
type TopDays struct {
	Days   []rewind.Day
	Streak stats.Streak
}

// topDays is nil in a week, and for a guest who may not see what single days held.
func (v view) topDays() *TopDays {
	if v.facts.Plays == 0 || v.span.kind == timeframe.Week || !v.SeesDays() {
		return nil
	}
	days := slices.Clone(v.facts.Days)
	slices.SortStableFunc(days, func(a, b rewind.Day) int { return cmp.Compare(b.Plays, a.Plays) })
	heard := make([]int64, len(v.facts.Days))
	for i, d := range v.facts.Days {
		heard[i] = d.Day
	}
	return &TopDays{Days: slices.Clone(days[:min(maxTopDays, len(days))]), Streak: stats.LongestStreak(heard)}
}
