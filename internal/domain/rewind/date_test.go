package rewind_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// A guest's date is the day with "Single days"; else the week if they may open it, or if it is the running one and weeks are open to them; else the
// month if they may open it, or if it is the running one, months are open and weeks are off; else none (ADR-0034). The admin's is the day.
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
		{"a week that isn't over, in a month that isn't", rewind.Viewer{Access: rewind.Access{Week: every, Month: every, Year: every}}, "2026-12-21", "2026-W52"},
		{"a week that isn't over, today", rewind.Viewer{Access: rewind.Access{Week: every, Month: every}}, "2026-12-25", "2026-W52"},
		{"a week that isn't over, only the newest open", rewind.Viewer{Access: rewind.Access{Week: open(0), Month: every}}, "2026-12-21", "2026-W52"},
		{"a week that isn't over, a day still to come", rewind.Viewer{Access: rewind.Access{Week: open(0)}}, "2026-12-27", "2026-W52"},
		{"the running month before the weeks that are open", rewind.Viewer{Access: rewind.Access{Week: open(0), Month: every, Year: every}}, "2026-12-13", ""},
		{"the running month, only the newest open", rewind.Viewer{Access: rewind.Access{Month: open(0)}}, "2026-12-01", "2026-12"},
		{"the running month, months off", rewind.Viewer{Access: rewind.Access{Month: rewind.KindAccess{Reach: rewind.Reach{All: true}}, Year: every}}, "2026-12-25", ""},
		{"the running week, months off", rewind.Viewer{Access: rewind.Access{Week: open(0), Year: every}}, "2026-12-25", "2026-W52"},
		{"the running month, weeks off though with a reach", rewind.Viewer{Access: rewind.Access{Week: rewind.KindAccess{Reach: rewind.Reach{All: true}}, Month: open(0)}}, "2026-12-25", "2026-12"},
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

// The running period is named from its first day on, which is then that day (an accepted limit, ADR-0034), over New Year and in the 53rd week too. Its own
// Rewind is refused until it is over.
func TestDateInTheRunningWeek(t *testing.T) {
	on := rewind.KindAccess{Enabled: true}
	every := rewind.KindAccess{Enabled: true, Reach: rewind.Reach{All: true}}
	for _, c := range []struct {
		name        string
		week, month rewind.KindAccess
		today, date string
		want        string
	}{
		{"on the week's first day", on, every, "2026-12-28", "2026-12-28", "2026-W53"},
		{"on its third", on, every, "2026-12-30", "2026-12-28", "2026-W53"},
		{"on 1 January", on, every, "2027-01-01", "2027-01-01", "2026-W53"},
		{"on 1 January, months off", on, rewind.KindAccess{}, "2027-01-01", "2027-01-01", "2026-W53"},
		{"on 1 January, of the month that is over", on, every, "2027-01-01", "2026-12-31", "2026-W53"},
		{"on 1 January, weeks off", rewind.KindAccess{}, on, "2027-01-01", "2027-01-01", "2027-01"},
		{"before the only week that is open", on, every, "2026-11-09", "2026-11-01", ""},
	} {
		v := rewind.Viewer{Today: day(t, c.today), Access: rewind.Access{Year: on, Month: c.month, Week: c.week, AllTime: true}}
		if got := v.Date(day(t, c.date)).String(); got != c.want {
			t.Errorf("%s: %s is %q, want %q", c.name, c.date, got, c.want)
		}
		if p := parse(t, "2026-W53"); v.May(p) {
			t.Errorf("%s: %s is open", c.name, p)
		}
	}
}

// onlyOpen is the rule without the running week and month: a date is a period the guest may open, or nothing.
func onlyOpen(v rewind.Viewer, day int64) string {
	for _, kind := range []timeframe.Kind{timeframe.Week, timeframe.Month} {
		if p := rewind.Of(kind, day); v.May(p) {
			return p.String()
		}
	}
	return ""
}

// Whatever the settings are, a guest's date is a period they may open that contains the day, or nothing. Only a day of the running week (weeks open) or of
// the running month (months open, weeks off) reads otherwise, and then as that period.
func TestDateIsNeverFinerThanWhatIsOpen(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // random settings, the same every run
	from := day(t, "2026-01-01")
	kind := func() rewind.KindAccess {
		return rewind.KindAccess{Enabled: rng.IntN(2) == 0, Reach: rewind.Reach{All: rng.IntN(4) == 0, Previous: rng.IntN(20)}}
	}
	differ := map[timeframe.Kind]int{}
	for range 50_000 {
		today := from + int64(rng.IntN(1100))
		v := rewind.Viewer{Today: today, Access: rewind.Access{Year: kind(), Month: kind(), Week: kind(), AllTime: rng.IntN(2) == 0, ListeningHabits: true}}
		d := today - int64(rng.IntN(10))
		if rng.IntN(2) == 0 {
			d = today - int64(rng.IntN(800))
		}
		got, want := v.Date(d).String(), onlyOpen(v, d)
		week, month := rewind.Of(timeframe.Week, d), rewind.Of(timeframe.Month, d)
		switch {
		case v.Access.Week.Enabled && week.Contains(today):
			want = week.String()
			differ[timeframe.Week]++
		case !v.Access.Week.Enabled && v.Access.Month.Enabled && month.Contains(today):
			want = month.String()
			differ[timeframe.Month]++
		}
		if got != want {
			t.Fatalf("%+v, today %s: %s is %q, want %q", v.Access, timeframe.Date(today), timeframe.Date(d), got, want)
		}
	}
	if differ[timeframe.Week] < 1000 || differ[timeframe.Month] < 1000 {
		t.Errorf("too few days in a running week or month: %v", differ)
	}
}

// told are the days of a page that a guest can tell exactly, as no other day of it has the same name, or none.
func told(name func(day int64) string, first, last int64) map[int64]bool {
	days := map[string][]int64{}
	for d := first; d <= last; d++ {
		n := name(d)
		days[n] = append(days[n], d)
	}
	out := map[int64]bool{}
	for _, same := range days {
		if len(same) == 1 {
			out[same[0]] = true
		}
	}
	return out
}

// Naming the running week or month tells a guest more exact days than naming only what is open (accepted limits, ADR-0034). With weeks 4 back and months 12 back, as the
// settings begin, what one date tells by itself (a comeback has two) is the running week's first day on that day, and with weeks off the running month's: on every page a guest can open, day by day.
func TestExactDaysOfTheRunningWeek(t *testing.T) {
	back := func(n int) rewind.KindAccess {
		return rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: n}}
	}
	// a 53rd week, a New Year in the middle of a week, months of 28, 30 and 31 days, and one that starts with a week
	first, last := day(t, "2026-11-01"), day(t, "2027-04-10")
	for name, c := range map[string]struct {
		week    rewind.KindAccess
		running timeframe.Kind
	}{"weeks 4 back": {back(4), timeframe.Week}, "weeks off": {rewind.KindAccess{}, timeframe.Month}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			more := 0
			for today := first; today <= last; today++ {
				v := rewind.Viewer{Today: today, Access: rewind.Access{Year: back(1), Month: back(12), Week: c.week, AllTime: true}}
				pages := map[string][2]int64{"all": {today - 450, today}}
				for d := today; d > today-400; d-- {
					for _, kind := range []timeframe.Kind{timeframe.Year, timeframe.Month, timeframe.Week} {
						if p := rewind.Of(kind, d); v.May(p) {
							pages[p.String()] = [2]int64{p.First, min(p.Last, today)}
						}
					}
				}
				for page, p := range pages {
					before := told(func(d int64) string { return onlyOpen(v, d) }, p[0], p[1])
					for d := range told(func(d int64) string { return v.Date(d).String() }, p[0], p[1]) {
						if before[d] {
							continue
						}
						more++
						if d != today || d != rewind.Of(c.running, today).First {
							t.Errorf("on %s, %s tells %s", timeframe.Date(today), page, timeframe.Date(d))
						}
					}
				}
			}
			if more == 0 {
				t.Error("no day told: the test proves nothing")
			}
		})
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
	if got := running.DateOfWeek(day).String(); got != "2025-W10" {
		t.Errorf("the running week, weeks open: %q", got)
	}
	running.Access.Week = rewind.KindAccess{}
	if got := running.DateOfWeek(day).String(); got != "2025-03" {
		t.Errorf("the running week, weeks off: %q, want its month", got)
	}
}
