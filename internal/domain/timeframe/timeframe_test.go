package timeframe_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// The kinds and their order are ADR-0014's (amendments 2026-12-07 and 2026-12-14).
func TestKinds(t *testing.T) {
	want := []timeframe.Kind{
		"last-24-hours", "last-7-days", "last-30-days", "last-365-days", "day", "week", "month", "year", "custom", "all-time",
	}
	if !slices.Equal(timeframe.Kinds(), want) {
		t.Fatalf("Kinds = %v, want %v", timeframe.Kinds(), want)
	}
	for _, k := range want {
		if !k.Valid() {
			t.Errorf("%s isn't valid", k)
		}
	}
	for _, k := range []timeframe.Kind{"", "All-Time", "all_time", "decade", "all-time "} {
		if k.Valid() {
			t.Errorf("%q is valid", k)
		}
	}
	// Kinds returns a copy.
	timeframe.Kinds()[0] = "x"
	if timeframe.Kinds()[0] != timeframe.Last24Hours {
		t.Fatal("Kinds shares its slice")
	}
}

// A rolling window's length in days, which its average daily plays divide by (ADR-0014 amendment 2026-12-15); 0 for
// a timeframe of calendar days and for all time.
func TestWindowDays(t *testing.T) {
	want := map[timeframe.Kind]int64{"last-24-hours": 1, "last-7-days": 7, "last-30-days": 30, "last-365-days": 365}
	for _, k := range timeframe.Kinds() {
		if got := k.WindowDays(); got != want[k] {
			t.Errorf("%s: %d days, want %d", k, got, want[k])
		}
	}
}

// The defaults are the overview's month, year (both rolling) and all time (ADR-0014 amendments 2026-12-14 and 2026-12-29), in canonical order.
func TestDefaultGuestKinds(t *testing.T) {
	want := []timeframe.Kind{"last-30-days", "last-365-days", "all-time"}
	if got := timeframe.DefaultGuestKinds(); !slices.Equal(got, want) {
		t.Fatalf("DefaultGuestKinds = %v", got)
	}
}

// Guests get the overview's periods at most, never a calendar kind (ADR-0014 amendment 2026-12-29); a list is put in the order of Kinds.
func TestForGuests(t *testing.T) {
	want := []timeframe.Kind{"last-24-hours", "last-7-days", "last-30-days", "last-365-days", "custom", "all-time"}
	if got := timeframe.GuestKinds(); !slices.Equal(got, want) {
		t.Errorf("GuestKinds = %v, want %v", got, want)
	}
	if got := timeframe.ForGuests([]timeframe.Kind{"all-time", "year", "day", "decade", "week", "month", "last-7-days"}); !slices.Equal(got, []timeframe.Kind{"last-7-days", "all-time"}) {
		t.Errorf("ForGuests = %v", got)
	}
	if got := timeframe.ForGuests([]timeframe.Kind{"year"}); got == nil || len(got) != 0 {
		t.Errorf("ForGuests of a calendar kind = %#v, want an empty list", got)
	}
}

// Canonical puts kinds in the order of Kinds.
func TestCanonical(t *testing.T) {
	got := timeframe.Canonical([]timeframe.Kind{"all-time", "day", "last-7-days"})
	if !slices.Equal(got, []timeframe.Kind{"last-7-days", "day", "all-time"}) {
		t.Fatalf("Canonical = %v", got)
	}
	if got := timeframe.Canonical(nil); got == nil || len(got) != 0 {
		t.Fatalf("Canonical(nil) = %#v, want an empty, non-nil list", got)
	}
}
