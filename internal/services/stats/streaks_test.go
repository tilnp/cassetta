package stats_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"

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

// A guest sees streak lengths always and their dates only with guest_heatmap on: a streak's first and last day name
// single days (ADR-0014 amendment 2026-12-13, open question 35). The admin always sees them; an unreadable
// guest_heatmap is an error for a guest, never the dates.
func TestGuestStreakDatesNeedTheHeatmap(t *testing.T) {
	f := newFixture(t)
	f.daily("2025-01-01", "2025-01-02", "2025-06-14", "2025-06-15")
	f.guestHeatmap(`false`) // on by default since 2026-12-14
	got := func(ctx context.Context) stats.Streaks {
		t.Helper()
		s, err := f.svc.Streaks(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	guest := got(t.Context())
	if guest.Dated || guest.Longest != (stats.Streak{Days: 2}) || guest.Current == nil ||
		*guest.Current != (stats.Streak{Days: 2}) {
		t.Fatalf("a guest, the heatmap off: %+v (current %+v), want lengths without dates", guest, guest.Current)
	}
	if admin := got(admin(t)); !admin.Dated || streak(admin.Longest) != "2025-01-01..2025-01-02 2" ||
		streak(*admin.Current) != "2025-06-14..2025-06-15 2" {
		t.Fatalf("the admin: %+v, want the dates", admin)
	}
	f.guestHeatmap(`true`)
	if guest := got(t.Context()); !guest.Dated || streak(guest.Longest) != "2025-01-01..2025-01-02 2" {
		t.Fatalf("a guest, the heatmap on: %+v, want the dates", guest)
	}
	f.guestHeatmap(`null`)
	if _, err := f.svc.Streaks(t.Context(), allTime); err == nil || errors.Is(err, errs.ErrForbidden) {
		t.Fatalf("a guest, guest_heatmap unreadable: %v, want an error (a 500)", err)
	}
	if admin := got(admin(t)); !admin.Dated {
		t.Fatalf("the admin, guest_heatmap unreadable: %+v, want the dates", admin)
	}
}

// guestHeatmap stores guest_heatmap as the JSON value given.
func (f *fixture) guestHeatmap(value string) {
	f.t.Helper()
	if err := f.store.SetSetting(f.t.Context(), persistence.SettingGuestHeatmap, json.RawMessage(value)); err != nil {
		f.t.Fatal(err)
	}
}

// Days active count the days with plays; average daily plays divide the plays by calendar days (ADR-0014 amendment
// 2026-12-13): a past timeframe all its days, the current one up to and including today (2025-06-15), all time from
// the first listen's day to today; a future timeframe all its days; nothing played is 0.
func TestStreaksActiveDaysAndAverage(t *testing.T) {
	f := newFixture(t)
	f.daily("2025-05-01", "2025-05-01", "2025-05-10", "2025-06-01", "2025-06-01", "2025-06-01", "2025-06-15")
	for _, c := range []struct {
		name   string
		q      stats.Query
		active int64
		plays  float64
		days   float64
	}{
		{"a past month", q(timeframe.Month, "2025-05"), 2, 3, 31},
		{"the current month", q(timeframe.Month, "2025-06"), 2, 4, 15},
		{"the current year", q(timeframe.Year, "2025"), 4, 7, 166},
		{"the last 7 days", q(timeframe.Last7Days, ""), 1, 1, 7},
		{"all time", allTime, 4, 7, 46},
		{"a future month", q(timeframe.Month, "2025-07"), 0, 0, 31},
		{"a past custom range", stats.Query{Timeframe: timeframe.Custom, From: "2025-05-05", To: "2025-05-14"}, 1, 1, 10},
	} {
		s := f.streaks(c.q)
		if s.ActiveDays != c.active || s.AverageDailyPlays != c.plays/c.days {
			t.Errorf("%s: %d active, average %v; want %d, %v", c.name, s.ActiveDays, s.AverageDailyPlays, c.active, c.plays/c.days)
		}
	}
}

// A rolling window divides by its length in days (ADR-0014 amendment 2026-12-15): the last 24 hours by 1, though they
// start yesterday (14:00 local, the fixture's now) and its days are yesterday and today; the last 7, 30 and 365 days
// by 7, 30 and 365.
func TestStreaksAverageOverARollingWindow(t *testing.T) {
	f := newFixture(t)
	for _, at := range []string{"2025-05-20 12:00", "2025-06-14 13:00", "2025-06-14 15:00", "2025-06-15 09:00"} {
		f.add(f.play(at, "A", "T", ""))
	}
	for _, c := range []struct {
		kind   timeframe.Kind
		active int64
		plays  float64
		days   float64
	}{
		{timeframe.Last24Hours, 2, 2, 1},
		{timeframe.Last7Days, 2, 3, 7},
		{timeframe.Last30Days, 3, 4, 30},
		{timeframe.Last365Days, 3, 4, 365},
	} {
		s := f.streaks(q(c.kind, ""))
		if s.ActiveDays != c.active || s.AverageDailyPlays != c.plays/c.days {
			t.Errorf("%s: %d active, average %v; want %d, %v", c.kind, s.ActiveDays, s.AverageDailyPlays, c.active, c.plays/c.days)
		}
	}
}

// Without listens, days active and the average are 0, all time included (no first listen to count from).
func TestStreaksActiveDaysAndAverageWithoutListens(t *testing.T) {
	f := newFixture(t)
	for _, qq := range []stats.Query{allTime, q(timeframe.Month, "2025-06")} {
		if s := f.streaks(qq); s.ActiveDays != 0 || s.AverageDailyPlays != 0 {
			t.Errorf("%s: %d active, average %v; want 0, 0", qq.Timeframe, s.ActiveDays, s.AverageDailyPlays)
		}
	}
}

// A guest gets the same counts as the admin, with the heatmap off (ADR-0014 amendment 2026-12-13: counts over days
// are always shown); only the streaks' dates are withheld.
func TestStreaksActiveDaysAndAverageForAGuest(t *testing.T) {
	f := newFixture(t)
	f.daily("2025-06-01", "2025-06-02", "2025-06-02")
	f.guestHeatmap(`false`) // on by default since 2026-12-14
	g, err := f.svc.Streaks(t.Context(), allTime)
	if err != nil {
		t.Fatal(err)
	}
	a := f.streaks(allTime)
	if g.ActiveDays != 2 || g.ActiveDays != a.ActiveDays || g.AverageDailyPlays != a.AverageDailyPlays || g.Dated {
		t.Fatalf("a guest %+v, the admin %+v", g, a)
	}
}
