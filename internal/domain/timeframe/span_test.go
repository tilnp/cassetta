package timeframe_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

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
