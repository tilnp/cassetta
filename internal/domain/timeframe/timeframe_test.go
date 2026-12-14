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

// The defaults are the overview's month, year and all time (rolling) and Rewind's month and year (ADR-0014 amendment
// 2026-12-14), in canonical order.
func TestDefaultGuestKinds(t *testing.T) {
	want := []timeframe.Kind{"last-30-days", "last-365-days", "month", "year", "all-time"}
	if got := timeframe.DefaultGuestKinds(); !slices.Equal(got, want) {
		t.Fatalf("DefaultGuestKinds = %v", got)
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
