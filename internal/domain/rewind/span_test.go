package rewind_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// A week and a month can be opened once they are over, a year from 25 December on, as a preview until it is over too (ADR-0033).
func TestAvailable(t *testing.T) {
	for _, c := range []struct {
		period, today      string
		available, preview bool
	}{
		{"2026-W52", "2026-12-26", false, false},
		{"2026-W52", "2026-12-27", false, false}, // its Sunday
		{"2026-W52", "2026-12-28", true, false},  // the Monday after it
		{"2026-W53", "2027-01-03", false, false}, // over New Year
		{"2026-W53", "2027-01-04", true, false},
		{"2026-12", "2026-12-31", false, false},
		{"2026-12", "2027-01-01", true, false},
		{"2028-02", "2028-02-29", false, false},
		{"2028-02", "2028-03-01", true, false},
		{"2026", "2026-12-24", false, false},
		{"2026", "2026-12-25", true, true},
		{"2026", "2026-12-31", true, true},
		{"2026", "2027-01-01", true, false},
		{"2027", "2026-12-25", false, false}, // the next year
		{"2020-W01", "2026-12-25", true, false},
		{"all", "2026-12-25", true, false},
	} {
		p, today := parse(t, c.period), day(t, c.today)
		if a, pre := p.Available(today), p.Preview(today); a != c.available || pre != c.preview {
			t.Errorf("%s on %s: available %v, a preview %v; want %v, %v", c.period, c.today, a, pre, c.available, c.preview)
		}
	}
}

func TestNewest(t *testing.T) {
	for _, c := range []struct{ today, year, month, week string }{
		{"2026-06-15", "2025", "2026-05", "2026-W24"}, // a Monday
		{"2026-06-14", "2025", "2026-05", "2026-W23"},
		{"2026-12-24", "2025", "2026-11", "2026-W51"},
		{"2026-12-25", "2026", "2026-11", "2026-W51"},
		{"2027-01-01", "2026", "2026-12", "2026-W52"},
		{"2027-01-04", "2026", "2026-12", "2026-W53"},
	} {
		for kind, want := range map[timeframe.Kind]string{timeframe.Year: c.year, timeframe.Month: c.month, timeframe.Week: c.week, timeframe.AllTime: "all"} {
			if got := rewind.Newest(kind, day(t, c.today)); got.String() != want || !got.Available(day(t, c.today)) {
				t.Errorf("on %s the newest %s is %s, want %s", c.today, kind, got, want)
			}
		}
	}
}

// A period is compared with the whole one before it, a year's preview with the same dates of the year before, today included on both
// sides (ADR-0033). Dates, not a count of days: in a leap year the two differ.
func TestPreviousSpan(t *testing.T) {
	for _, c := range []struct {
		name, period, today string
		first, last         string // "": nothing to compare with
	}{
		{"a preview, by the date", "2026", "2026-12-25", "2025-01-01", "2025-12-25"},
		{"its last day", "2026", "2026-12-31", "2025-01-01", "2025-12-31"},
		{"a leap year's preview", "2028", "2028-12-25", "2027-01-01", "2027-12-25"},
		{"the preview after a leap year", "2029", "2029-12-26", "2028-01-01", "2028-12-26"},
		{"a year that is over, with the whole year before", "2026", "2027-01-01", "2025-01-01", "2025-12-31"},
		{"a month, with the whole month before", "2026-03", "2026-04-01", "2026-02-01", "2026-02-28"},
		{"January, across New Year", "2026-01", "2026-12-25", "2025-12-01", "2025-12-31"},
		{"a week after a week 53", "2027-W01", "2027-01-11", "2026-12-28", "2027-01-03"},
		{"a week 53", "2026-W53", "2027-06-01", "2026-12-21", "2026-12-27"},
		{"a year before its preview", "2026", "2026-12-24", "", ""},
		{"a running month", "2026-12", "2026-12-25", "", ""},
		{"a running week", "2026-W52", "2026-12-25", "", ""},
		{"a future period", "2027", "2026-12-25", "", ""},
		{"the first year there is", "0001", "2026-12-25", "", ""},
		{"all time", "all", "2026-12-25", "", ""},
	} {
		first, last, ok := parse(t, c.period).PreviousSpan(day(t, c.today))
		if !ok {
			if c.first != "" {
				t.Errorf("%s: %s on %s has nothing to compare with, want %s to %s", c.name, c.period, c.today, c.first, c.last)
			}
			continue
		}
		if c.first == "" || first != day(t, c.first) || last != day(t, c.last) {
			t.Errorf("%s: %s on %s is compared with %s to %s, want %q to %q", c.name, c.period, c.today, timeframe.Date(first), timeframe.Date(last), c.first, c.last)
		}
	}
}

// A preview and all time end with today: a listen dated in the future doesn't count in them. What isn't available has no days.
func TestSpan(t *testing.T) {
	for _, c := range []struct {
		period, today, first, last string
		ok                         bool
	}{
		{"2026", "2026-12-25", "2026-01-01", "2026-12-25", true},
		{"2025", "2026-12-25", "2025-01-01", "2025-12-31", true},
		{"2026", "2026-12-24", "", "", false},
		{"2026-W51", "2026-12-21", "2026-12-14", "2026-12-20", true},
		{"2026-W52", "2026-12-21", "", "", false},
		{"2026-12", "2026-12-31", "", "", false},
		{"2027-01", "2026-12-25", "", "", false},
	} {
		first, last, ok := parse(t, c.period).Span(day(t, c.today))
		if ok != c.ok || (ok && (first != day(t, c.first) || last != day(t, c.last))) {
			t.Errorf("%s on %s runs from %s to %s, %v", c.period, c.today, timeframe.Date(first), timeframe.Date(last), ok)
		}
	}
	first, last, ok := parse(t, "all").Span(day(t, "2026-12-25"))
	if !ok || first >= day(t, "1969-12-31") || last != day(t, "2026-12-25") {
		t.Errorf("all time runs from %d to %d, %v; want every day up to today", first, last, ok)
	}
}
