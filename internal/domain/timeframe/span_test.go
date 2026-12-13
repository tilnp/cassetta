package timeframe_test

import (
	"testing"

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
