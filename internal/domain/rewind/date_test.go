package rewind_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// A guest's date is as exact as what they may open: the day with "Single days", else the week if that week's Rewind is open to
// them, else the month, else none (ADR-0034). The admin's is the day.
func TestDatePrecision(t *testing.T) {
	today := day(t, "2026-12-25")
	open := func(previous int) rewind.KindAccess {
		return rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: previous}}
	}
	every := rewind.KindAccess{Enabled: true, Reach: rewind.Reach{All: true}}
	for _, c := range []struct {
		name   string
		viewer rewind.Viewer
		date   string
		want   string // as the date is written
	}{
		{"the admin", rewind.Viewer{Admin: true}, "2026-12-08", "2026-12-08"},
		{"single days", rewind.Viewer{Access: rewind.Access{SingleDays: true}}, "1999-01-02", "1999-01-02"},
		{"a week that is open", rewind.Viewer{Access: rewind.Access{Week: open(4), Month: open(12)}}, "2026-12-08", "2026-W50"},
		{"a week too far back, its month open", rewind.Viewer{Access: rewind.Access{Week: open(4), Month: open(12)}}, "2026-03-04", "2026-03"},
		{"weeks off", rewind.Viewer{Access: rewind.Access{Month: open(0)}}, "2026-11-08", "2026-11"},
		{"a month that isn't over, its week is", rewind.Viewer{Access: rewind.Access{Week: every, Month: every}}, "2026-12-20", "2026-W51"},
		{"a week that isn't over, in a month that isn't", rewind.Viewer{Access: rewind.Access{Week: every, Month: every, Year: every}}, "2026-12-21", "2026-12"},
		{"a week that isn't over, today", rewind.Viewer{Access: rewind.Access{Week: every, Month: every}}, "2026-12-25", "2026-12"},
		{"the running month, only the newest open", rewind.Viewer{Access: rewind.Access{Month: open(0)}}, "2026-12-01", "2026-12"},
		{"the running month, months off", rewind.Viewer{Access: rewind.Access{Week: open(0), Month: rewind.KindAccess{Reach: rewind.Reach{All: true}}, Year: every}}, "2026-12-25", ""},
		{"the month after this one", rewind.Viewer{Access: rewind.Access{Week: every, Month: every}}, "2027-01-01", ""},
		{"weeks off, though with a reach", rewind.Viewer{Access: rewind.Access{Week: rewind.KindAccess{Reach: rewind.Reach{All: true}}, Month: every}}, "2026-11-08", "2026-11"},
		{"a month too far back", rewind.Viewer{Access: rewind.Access{Month: open(12), Year: every}}, "2025-10-31", ""},
		{"years and all time name no date", rewind.Viewer{Access: rewind.Access{Year: every, AllTime: true, ListeningHabits: true}}, "2026-12-08", ""},
		{"the week lies in two months", rewind.Viewer{Access: rewind.Access{Week: every}}, "2025-12-31", "2026-W01"},
		{"nothing open", rewind.Viewer{}, "2026-12-25", ""},
	} {
		c.viewer.Today = today
		if got := c.viewer.Date(day(t, c.date)).String(); got != c.want {
			t.Errorf("%s: %s is %q, want %q", c.name, c.date, got, c.want)
		}
	}
}

// The month that is still running is named from its first day on, which is then that day (an accepted limit, ADR-0034), and reads the same once it is over.
func TestDateInTheRunningMonth(t *testing.T) {
	first := day(t, "2026-12-01")
	v := rewind.Viewer{Access: rewind.Access{Month: rewind.KindAccess{Enabled: true}}}
	for v.Today = first; v.Today <= day(t, "2027-01-31"); v.Today++ {
		if got := v.Date(first).String(); got != "2026-12" {
			t.Errorf("on day %d of the month: %q", v.Today-first+1, got)
		}
		if may := v.May(rewind.Of(timeframe.Month, first)); may != (v.Today >= day(t, "2027-01-01")) {
			t.Errorf("on day %d of the month its Rewind is open: %t", v.Today-first+1, may)
		}
	}
}

// Whatever the settings are, a guest's date is never finer than a period they may open that contains it, or the running month where months are open. It doesn't tell the days
// of that period apart, except that a month's days in a week that is open are named by the week (an accepted limit, ADR-0034).
func TestDateIsNeverFinerThanWhatIsOpen(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // random settings, the same every run
	today := day(t, "2026-12-25")
	kind := func() rewind.KindAccess {
		return rewind.KindAccess{Enabled: rng.IntN(2) == 0, Reach: rewind.Reach{All: rng.IntN(4) == 0, Previous: rng.IntN(20)}}
	}
	for range 20_000 {
		v := rewind.Viewer{Today: today, Access: rewind.Access{Year: kind(), Month: kind(), Week: kind(), AllTime: rng.IntN(2) == 0, ListeningHabits: true}}
		d := today - int64(rng.IntN(800))
		got := v.Date(d).String()
		if got == "" {
			continue
		}
		p := parse(t, got) // a day would be refused
		running := p.Kind == timeframe.Month && v.Access.Month.Enabled && p.Contains(today)
		if !v.May(p) && !running || !p.Contains(d) {
			t.Fatalf("%+v: day %d is %s, which isn't open or doesn't contain it", v.Access, d, got)
		}
		for other := p.First; other <= p.Last; other++ {
			if o := v.Date(other).String(); o != got && (p.Kind != timeframe.Month || !v.May(rewind.Of(timeframe.Week, other))) {
				t.Fatalf("%+v: %s tells days apart: %s", v.Access, got, o)
			}
		}
	}
}

// What is said of a week is never a day, and else as exact as a date.
func TestDateOfWeek(t *testing.T) {
	day := timeframe.DayOf(time.Date(2025, 3, 6, 0, 0, 0, 0, time.UTC).Unix()) // a Thursday
	open := rewind.KindAccess{Enabled: true, Reach: rewind.Reach{All: true}}
	for _, tc := range []struct {
		v    rewind.Viewer
		want string
	}{
		{rewind.Viewer{Admin: true}, "2025-W10"},
		{rewind.Viewer{Access: rewind.Access{SingleDays: true}}, "2025-W10"},
		{rewind.Viewer{Access: rewind.Access{Month: open, Week: open}}, "2025-W10"},
		{rewind.Viewer{Access: rewind.Access{Month: open}}, "2025-03"},
		{rewind.Viewer{Access: rewind.Access{Year: open}}, ""},
	} {
		tc.v.Today = day + 400
		if got := tc.v.DateOfWeek(day).String(); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.v, got, tc.want)
		}
	}
	running := rewind.Viewer{Today: day, Access: rewind.Access{Month: open, Week: open}}
	if got := running.DateOfWeek(day).String(); got != "2025-03" {
		t.Errorf("the running week: %q, want its month", got)
	}
}
