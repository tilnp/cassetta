package rewind_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// The newest available period and as many before it as the reach says, never before the one with the first listen (ADR-0034).
func TestLookbackWindow(t *testing.T) {
	every := rewind.Reach{All: true}
	for _, c := range []struct {
		name     string
		kind     timeframe.Kind
		reach    rewind.Reach
		first    string // the first listen's day
		from, to string
	}{
		{"0: the newest one only", timeframe.Year, rewind.Reach{}, "2010-05-01", "2026", "2026"},
		{"5 years", timeframe.Year, rewind.Reach{Previous: 5}, "2010-05-01", "2021", "2026"},
		{"12 months", timeframe.Month, rewind.Reach{Previous: 12}, "2010-05-01", "2025-11", "2026-11"},
		{"4 weeks", timeframe.Week, rewind.Reach{Previous: 4}, "2010-05-01", "2026-W47", "2026-W51"},
		{"52 weeks, over New Year", timeframe.Week, rewind.Reach{Previous: 52}, "2010-05-01", "2025-W51", "2026-W51"},
		{"never before the first listen", timeframe.Year, rewind.Reach{Previous: 5}, "2024-02-29", "2024", "2026"},
		{"its week", timeframe.Week, rewind.Reach{Previous: 999}, "2026-12-13", "2026-W50", "2026-W51"},
		{"every period", timeframe.Month, every, "2024-02-29", "2024-02", "2026-11"},
		{"every period, though a number is kept", timeframe.Month, rewind.Reach{All: true, Previous: 1}, "2024-02-29", "2024-02", "2026-11"},
		{"a first listen today", timeframe.Month, every, "2026-12-25", "2026-11", "2026-11"},
		{"a first listen in the future", timeframe.Month, every, "2027-03-01", "2026-11", "2026-11"},
		{"all time", timeframe.AllTime, rewind.Reach{}, "2024-02-29", "all", "all"},
	} {
		from, to := rewind.Window(c.kind, c.reach, day(t, "2026-12-25"), day(t, c.first))
		if from.String() != c.from || to.String() != c.to {
			t.Errorf("%s: %s to %s, want %s to %s", c.name, from, to, c.from, c.to)
		}
	}
}

// Whether a period is within the reach says the same as the window, whatever was heard when.
func TestReachAllows(t *testing.T) {
	today := day(t, "2026-12-25")
	for _, kind := range []timeframe.Kind{timeframe.Year, timeframe.Month, timeframe.Week} {
		for _, reach := range []rewind.Reach{{}, {Previous: 1}, {Previous: 7}, {All: true}} {
			from, to := rewind.Window(kind, reach, today, day(t, "1970-01-01"))
			p, ok := rewind.Of(kind, day(t, "1969-06-01")), true
			for ; ok && p.First <= today+800; p, ok = p.Next() {
				want := (reach.All || p.First >= from.First) && p.First <= to.First
				if got := reach.Allows(p, today); got != want {
					t.Fatalf("%s with %+v: allowed %v, want %v", p, reach, got, want)
				}
			}
		}
	}
	if !(rewind.Reach{}).Allows(parse(t, "all"), today) {
		t.Error("all time has no reach, yet is refused")
	}
}
