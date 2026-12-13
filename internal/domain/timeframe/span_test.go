package timeframe_test

import (
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// A guest's custom range spans at least a month (ADR-0014 amendment 2026-12-13): its last day may not come before
// the day before the same day of the next month, or that month's last day's when it has no such day.
func TestShorterThanAMonth(t *testing.T) {
	for _, c := range []struct {
		from, to string
		short    bool
	}{
		{"2025-01-01", "2025-01-01", true},
		{"2025-01-01", "2025-01-30", true},
		{"2025-01-01", "2025-01-31", false}, // a calendar month
		{"2025-01-01", "2026-12-31", false},
		{"2025-03-14", "2025-04-12", true},
		{"2025-03-14", "2025-04-13", false},
		{"2025-01-31", "2025-02-26", true}, // February has no 31st: its last day, less one
		{"2025-01-31", "2025-02-27", false},
		{"2024-01-31", "2024-02-27", true}, // a leap year
		{"2024-01-31", "2024-02-28", false},
		{"2025-01-29", "2025-02-27", false}, // no 29 February in 2025: 28 less one
		{"2025-12-15", "2026-01-13", true},  // into the next year
		{"2025-12-15", "2026-01-14", false},
		{"9999-12-01", "9999-12-31", false},
		{"9999-12-02", "9999-12-31", true}, // a month later is past 9999: always short
	} {
		s, err := timeframe.Parse(timeframe.Custom, "", c.from, c.to)
		if err != nil {
			t.Fatalf("Parse(%s, %s): %v", c.from, c.to, err)
		}
		if got := s.ShorterThanAMonth(); got != c.short {
			t.Errorf("%s to %s: ShorterThanAMonth() = %v, want %v", c.from, c.to, got, c.short)
		}
	}
}

func TestShorterThanAMonthOnlyForCustom(t *testing.T) {
	for _, c := range []struct {
		kind   timeframe.Kind
		anchor string
	}{
		{timeframe.Day, "2025-03-14"},
		{timeframe.Week, "2025-W11"},
		{timeframe.Month, "2025-02"},
		{timeframe.Year, "2025"},
		{timeframe.Last7Days, ""},
		{timeframe.Last30Days, ""},
		{timeframe.Last365Days, ""},
		{timeframe.AllTime, ""},
	} {
		s, err := timeframe.Parse(c.kind, c.anchor, "", "")
		if err != nil {
			t.Fatalf("Parse(%s): %v", c.kind, err)
		}
		if s.ShorterThanAMonth() {
			t.Errorf("%s: ShorterThanAMonth() = true, want false (only a custom range has a minimum)", c.kind)
		}
	}
}

// A guest's span counts only up to today (security review): a range that runs into the future holds today's plays
// alone, the day kind by another name.
func TestUpToCapsACustomRangeAtToday(t *testing.T) {
	day := func(s string) int64 {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return timeframe.DayOf(d.Unix())
	}
	s, err := timeframe.Parse(timeframe.Custom, "", "2025-06-15", "2025-07-20")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		today string
		short bool
	}{
		{"2025-06-15", true},  // today alone
		{"2025-07-13", true},  // a day short of a month
		{"2025-07-14", false}, // a month
		{"2025-07-20", false},
		{"2025-09-01", false}, // past the range: nothing to cap
		{"2025-06-14", true},  // the whole range in the future
	} {
		if got := s.UpTo(day(c.today)).ShorterThanAMonth(); got != c.short {
			t.Errorf("today %s: UpTo().ShorterThanAMonth() = %v, want %v", c.today, got, c.short)
		}
	}
	month, err := timeframe.Parse(timeframe.Month, "2025-07", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := month.UpTo(day("2025-07-01")); got != month {
		t.Errorf("UpTo changed a month: %+v, want %+v", got, month)
	}
}

// A guest's custom range is whole calendar months (ADR-0014 amendment 2026-12-13, open question 34): it starts on
// a month's first day and ends on a month's last day.
func TestWholeMonths(t *testing.T) {
	for _, c := range []struct {
		from, to string
		whole    bool
	}{
		{"2025-03-01", "2025-03-31", true},
		{"2025-03-01", "2025-05-31", true},
		{"2025-11-01", "2026-02-28", true}, // across a year
		{"2025-02-01", "2025-02-28", true},
		{"2024-02-01", "2024-02-29", true}, // a leap year
		{"2024-02-01", "2024-02-28", false},
		{"2025-03-02", "2025-03-31", false},
		{"2025-03-01", "2025-03-30", false},
		{"2025-02-28", "2025-03-31", false},
		{"2025-03-01", "2025-04-01", false},
		{"2025-03-01", "2025-03-01", false},
		{"9999-12-01", "9999-12-31", true}, // the last month a timeframe may name
	} {
		s, err := timeframe.Parse(timeframe.Custom, "", c.from, c.to)
		if err != nil {
			t.Fatalf("Parse(%s, %s): %v", c.from, c.to, err)
		}
		if got := s.WholeMonths(); got != c.whole {
			t.Errorf("%s to %s: WholeMonths() = %v, want %v", c.from, c.to, got, c.whole)
		}
	}
	month, err := timeframe.Parse(timeframe.Month, "2025-03", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if month.WholeMonths() {
		t.Error("a month kind: WholeMonths() = true, want false (only a custom range is asked)")
	}
}
