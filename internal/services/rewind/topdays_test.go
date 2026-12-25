package rewind_test

import (
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

func top(d *rewind.TopDays) string {
	if d == nil {
		return "none"
	}
	var s string
	for _, day := range d.Days {
		s += fmt.Sprintf("%s %d, ", timeframe.Date(day.Day), day.Plays)
	}
	return s + fmt.Sprintf("streak %d %s..%s", d.Streak.Days, timeframe.Date(d.Streak.First), timeframe.Date(d.Streak.Last))
}

func TestTopDays(t *testing.T) {
	f := newFixture(t)
	for day, n := range map[string]int{"2025-02-28": 9, "2025-03-01": 2, "2025-03-02": 1, "2025-03-05": 3, "2025-03-06": 3, "2025-03-07": 1, "2025-03-20": 4, "2025-03-31": 1} {
		f.add(f.times(n, f.play(day+" 10:00", "Alpha", "One", "LP"))...)
	}
	f.add(f.times(4, f.play("2025-03-08 10:00", "Hush", "Secret", "LP"))...) // a hidden artist's plays count
	f.add(f.times(9, f.play("2025-03-09 10:00", "Gone", "Gone", "LP"))...)
	f.excludeGone()
	f.hide("artists", "Hush")
	allowed, closed := everything, everything
	closed.SingleDays = false
	for address, want := range map[string]string{
		"2025-W10": "none",
		"2025-03":  "2025-03-08 4, 2025-03-20 4, 2025-03-05 3, streak 4 2025-03-05..2025-03-08", // a streak is cut at the period's edge
		"2025-02":  "2025-02-28 9, streak 1 2025-02-28..2025-02-28",
		"all":      "2025-02-28 9, 2025-03-08 4, 2025-03-20 4, streak 4 2025-03-05..2025-03-08",
		"2025-04":  "none",
	} {
		f.guests(allowed)
		if a, g := top(f.open(admin(t), address).TopDays), top(f.open(t.Context(), address).TopDays); a != want || g != want {
			t.Errorf("%s: %s; a guest who may: %s; want %s", address, a, g, want)
		}
		f.guests(closed)
		if g := f.open(t.Context(), address).TopDays; g != nil {
			t.Errorf("%s: a guest who may not: %s", address, top(g))
		}
	}
}
