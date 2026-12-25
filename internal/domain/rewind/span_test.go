package rewind_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// A period is compared with the same days of the one before it, today included on both sides (ADR-0033). Dates, not a count of
// days: after 29 February the two differ.
func TestPreviousSpan(t *testing.T) {
	for _, c := range []struct {
		name, period, today string
		first, last         string // "": nothing to compare with
	}{
		{"a current year, by the date", "2026", "2026-12-25", "2025-01-01", "2025-12-25"},
		{"its first day", "2026", "2026-01-01", "2025-01-01", "2025-01-01"},
		{"its last day", "2026", "2026-12-31", "2025-01-01", "2025-12-31"},
		{"a past year, with the whole year before", "2025", "2026-12-25", "2024-01-01", "2024-12-31"},
		{"a leap year after its 29 February", "2028", "2028-12-25", "2027-01-01", "2027-12-25"},
		{"on 29 February", "2028", "2028-02-29", "2027-01-01", "2027-02-28"},
		{"the year after a leap year", "2029", "2029-12-25", "2028-01-01", "2028-12-25"},
		{"a current month, by the day's number", "2026-12", "2026-12-25", "2026-11-01", "2026-11-25"},
		{"31 March, all of February", "2026-03", "2026-03-31", "2026-02-01", "2026-02-28"},
		{"30 March, all of February too", "2026-03", "2026-03-30", "2026-02-01", "2026-02-28"},
		{"28 February, not all of January", "2026-02", "2026-02-28", "2026-01-01", "2026-01-28"},
		{"the day after, all of it", "2026-02", "2026-03-01", "2026-01-01", "2026-01-31"},
		{"January, across New Year", "2026-01", "2026-01-10", "2025-12-01", "2025-12-10"},
		{"a current week, by the weekday", "2026-W52", "2026-12-25", "2026-12-14", "2026-12-18"},
		{"a week after a week 53", "2027-W01", "2027-01-05", "2026-12-28", "2026-12-29"},
		{"a week 53", "2026-W53", "2027-06-01", "2026-12-21", "2026-12-27"},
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

// The current period ends with today: a listen dated in the future doesn't count in it.
func TestSpan(t *testing.T) {
	for _, c := range []struct {
		period, today, first, last string
		ok                         bool
	}{
		{"2026", "2026-12-25", "2026-01-01", "2026-12-25", true},
		{"2025", "2026-12-25", "2025-01-01", "2025-12-31", true},
		{"2026-W52", "2026-12-21", "2026-12-21", "2026-12-21", true},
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
