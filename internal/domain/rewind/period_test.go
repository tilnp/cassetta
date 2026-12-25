package rewind_test

import (
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// day is the local day of a date (timeframe.DayOf).
func day(t testing.TB, date string) int64 {
	t.Helper()
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		t.Fatal(err)
	}
	return timeframe.DayOf(d.Unix())
}

func parse(t testing.TB, address string) rewind.Period {
	t.Helper()
	p, err := rewind.Parse(address)
	if err != nil {
		t.Fatalf("Parse(%q): %v", address, err)
	}
	return p
}

// A period's address names its kind and days, and leads to the period before and after it (ADR-0033).
func TestPeriod(t *testing.T) {
	for _, c := range []struct {
		address     string
		kind        timeframe.Kind
		first, last string
		prev, next  string // "": none
	}{
		{"2025", timeframe.Year, "2025-01-01", "2025-12-31", "2024", "2026"},
		{"2025-03", timeframe.Month, "2025-03-01", "2025-03-31", "2025-02", "2025-04"},
		{"2026-01", timeframe.Month, "2026-01-01", "2026-01-31", "2025-12", "2026-02"},   // New Year
		{"2024-02", timeframe.Month, "2024-02-01", "2024-02-29", "2024-01", "2024-03"},   // a leap year
		{"2025-W14", timeframe.Week, "2025-03-31", "2025-04-06", "2025-W13", "2025-W15"}, //
		{"2025-W01", timeframe.Week, "2024-12-30", "2025-01-05", "2024-W52", "2025-W02"}, // starts in the year before
		{"2026-W53", timeframe.Week, "2026-12-28", "2027-01-03", "2026-W52", "2027-W01"}, // a year with a week 53
		{"2020-W53", timeframe.Week, "2020-12-28", "2021-01-03", "2020-W52", "2021-W01"}, //
		{"0001", timeframe.Year, "0001-01-01", "0001-12-31", "", "0002"},                 // the first there is
		{"9999", timeframe.Year, "9999-01-01", "9999-12-31", "9998", ""},                 // the last
		{"0001-01", timeframe.Month, "0001-01-01", "0001-01-31", "", "0001-02"},          //
		{"9999-12", timeframe.Month, "9999-12-01", "9999-12-31", "9999-11", ""},          //
		{"0001-W01", timeframe.Week, "0001-01-01", "0001-01-07", "", "0001-W02"},         //
		{"9999-W51", timeframe.Week, "9999-12-20", "9999-12-26", "9999-W50", ""},         // W52 ends after the last day
	} {
		p := parse(t, c.address)
		if p.Kind != c.kind || p.First != day(t, c.first) || p.Last != day(t, c.last) {
			t.Errorf("%s = %s, %s to %s; want %s, %s to %s", c.address, p.Kind, timeframe.Date(p.First), timeframe.Date(p.Last), c.kind, c.first, c.last)
		}
		if got := p.String(); got != c.address {
			t.Errorf("%s is written %q", c.address, got)
		}
		for _, d := range []int64{p.First, p.Last} {
			if got := rewind.Of(c.kind, d); got != p {
				t.Errorf("the %s of %s is %s, want %s", c.kind, timeframe.Date(d), got, c.address)
			}
		}
		if got, ok := p.Previous(); ok != (c.prev != "") || (ok && got.String() != c.prev) {
			t.Errorf("before %s: %s, %v; want %q", c.address, got, ok, c.prev)
		}
		if got, ok := p.Next(); ok != (c.next != "") || (ok && got.String() != c.next) {
			t.Errorf("after %s: %s, %v; want %q", c.address, got, ok, c.next)
		}
	}
}

func TestPeriodAllTime(t *testing.T) {
	p := parse(t, "all")
	if p.Kind != timeframe.AllTime || p.String() != "all" || p != rewind.Of(timeframe.AllTime, 12345) {
		t.Errorf("all = %+v, written %q", p, p)
	}
	if _, ok := p.Previous(); ok {
		t.Error("all time has a period before it")
	}
	if _, ok := p.Next(); ok {
		t.Error("all time has a period after it")
	}
}

// Rewind has no day, no range and no rolling window; an address has one spelling.
func TestPeriodRefused(t *testing.T) {
	for _, address := range []string{
		"", "2025-03-14", "25", "02025", "0000", "2025-00", "2025-13", "2025-3", "2025-W00", "2025-W54", "2025-W53", "2025-W1", "2025-w14",
		"2025W14", "2025-W14-1", "9999-W52", "All", "all-time", "last-7-days", " 2025", "2025 ", "2025-", "+025", "２０２５",
	} {
		p, err := rewind.Parse(address)
		var ve *errs.ValidationError
		if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0] != (errs.FieldError{Path: "period", Rule: "format"}) {
			t.Errorf("Parse(%q) = %v, %v; want a refusal of the period's format", address, p, err)
		}
	}
}

// FuzzPeriod: never a panic; whatever is accepted is written as it was read, and its neighbours lead back to it.
func FuzzPeriod(f *testing.F) {
	for _, s := range []string{"2025", "2025-03", "2025-W14", "2026-W53", "all", "0001-W01", "9999-W51", "2025-03-14", "2025-W\xff9", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, address string) {
		p, err := rewind.Parse(address)
		if err != nil {
			return
		}
		if p.String() != address {
			t.Fatalf("%q is written %q", address, p)
		}
		if n, ok := p.Next(); ok {
			if back, ok := n.Previous(); !ok || back != p || n.First != p.Last+1 {
				t.Errorf("%s, then %s, back %s", p, n, back)
			}
		}
		if q, ok := p.Previous(); ok {
			if forth, ok := q.Next(); !ok || forth != p {
				t.Errorf("%s, before it %s, forth %s", p, q, forth)
			}
		}
	})
}
