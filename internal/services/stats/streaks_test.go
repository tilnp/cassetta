package stats_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// streak renders a streak as "first..last n", or "0".
func streak(s stats.Streak) string {
	if s.Days == 0 {
		return "0"
	}
	return fmt.Sprintf("%s..%s %d", timeframe.Date(s.First), timeframe.Date(s.Last), s.Days)
}

func (f *fixture) streaks(qq stats.Query) stats.Streaks {
	f.t.Helper()
	s, err := f.svc.Streaks(admin(f.t), qq)
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

// daily adds one listen on each local day, at noon.
func (f *fixture) daily(days ...string) {
	f.t.Helper()
	for _, d := range days {
		f.add(f.play(d+" 12:00", "A", "T", ""))
	}
}

// A gap day breaks a run; the earliest run wins a tie; a day with only excluded listens breaks a run.
func TestStreaksLongest(t *testing.T) {
	f := newFixture(t)
	f.daily("2025-01-01", "2025-01-02", "2025-01-03", "2025-01-05", "2025-01-06", "2025-01-07",
		"2025-02-01", "2025-02-03")
	f.add(f.play("2025-02-02 10:00", "A", "Noise", ""), f.play("2025-02-02 11:00", "A", "Noise", ""))
	f.exclude("Noise")
	s := f.streaks(allTime)
	if got := streak(s.Longest); got != "2025-01-01..2025-01-03 3" {
		t.Fatalf("longest %s", got)
	}
	if got := streak(f.streaks(q(timeframe.Month, "2025-02")).Longest); got != "2025-02-01..2025-02-01 1" {
		t.Fatalf("February's longest %s: the excluded day must break the run", got)
	}
}

// A DST day is one day of a run, however many listens its 23 or 25 hours hold.
func TestStreaksDSTDayCountsOnce(t *testing.T) {
	f := newFixture(t)
	f.daily("2025-03-29", "2025-03-31")
	f.add(f.play("2025-03-30 00:30", "A", "T", ""), f.play("2025-03-30 03:30", "A", "T", ""),
		f.play("2025-03-30 23:30", "A", "T", ""))
	if got := streak(f.streaks(allTime).Longest); got != "2025-03-29..2025-03-31 3" {
		t.Fatalf("longest %s", got)
	}
}

// A run crossing the timeframe's edge is cut at the edge.
func TestStreaksCutAtTheEdge(t *testing.T) {
	f := newFixture(t)
	f.daily("2025-02-26", "2025-02-27", "2025-02-28", "2025-03-01", "2025-03-02", "2025-03-10")
	if got := streak(f.streaks(q(timeframe.Month, "2025-03")).Longest); got != "2025-03-01..2025-03-02 2" {
		t.Fatalf("March's longest %s", got)
	}
	if got := streak(f.streaks(allTime).Longest); got != "2025-02-26..2025-03-02 5" {
		t.Fatalf("all-time longest %s", got)
	}
}

// The current streak ends today, or yesterday while today has no listen yet; else it is 0. A timeframe without today
// has none.
func TestStreaksCurrent(t *testing.T) {
	f := newFixture(t) // today is 2025-06-15 in Ljubljana
	f.daily("2025-06-10", "2025-06-12", "2025-06-13", "2025-06-14")
	cur := func(qq stats.Query) string {
		t.Helper()
		s := f.streaks(qq)
		if s.Current == nil {
			return "none"
		}
		return streak(*s.Current)
	}
	if got := cur(allTime); got != "2025-06-12..2025-06-14 3" {
		t.Fatalf("today without listens: current %s, want yesterday's run", got)
	}
	if got := cur(q(timeframe.Year, "2024")); got != "none" {
		t.Fatalf("2024: current %s", got)
	}
	if got := cur(stats.Query{Timeframe: timeframe.Last7Days}); got != "2025-06-12..2025-06-14 3" {
		t.Fatalf("last 7 days: current %s", got)
	}
	f.daily("2025-06-15")
	if got := cur(allTime); got != "2025-06-12..2025-06-15 4" {
		t.Fatalf("with a listen today: current %s", got)
	}
	f.now = f.now.Add(48 * time.Hour) // 2025-06-17: neither today nor yesterday has a listen
	if got := cur(allTime); got != "0" {
		t.Fatalf("two days later: current %s", got)
	}
	// The current streak is cut at the timeframe's start too: 2025-06-15 is a Sunday, its ISO week began on the 9th.
	f.now = testNow
	if got := cur(q(timeframe.Week, "2025-W24")); got != "2025-06-12..2025-06-15 4" {
		t.Fatalf("this week: current %s", got)
	}
	if got := cur(q(timeframe.Day, "2025-06-15")); got != "2025-06-15..2025-06-15 1" {
		t.Fatalf("today: current %s", got)
	}
}

// No listens: no streak, and a current streak of 0 when the timeframe includes today.
func TestStreaksNone(t *testing.T) {
	f := newFixtureIn(t, "UTC", false)
	s, err := f.svc.Streaks(admin(t), allTime)
	if err != nil || s.Longest.Days != 0 || s.Current == nil || s.Current.Days != 0 {
		t.Fatalf("%+v, %v", s, err)
	}
}
