package rewind_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func loyal(l *rewind.Loyal) string {
	if l == nil {
		return "none"
	}
	if l.Count < len(l.Artists) || l.Count > len(l.Artists) && len(l.Artists) < 10 {
		return fmt.Sprintf("%d artists of %d", len(l.Artists), l.Count)
	}
	return fmt.Sprintf("%d: %s", l.Parts, strings.Join(names(l.Artists), ", "))
}

func TestLoyalFavourites(t *testing.T) {
	f := newFixture(t)
	f.now = f.at("2025-12-25 14:00") // 2025 is a preview, its December isn't over
	month := func(m string, artists ...string) {
		for i, a := range artists {
			f.add(f.play(fmt.Sprintf("%s-05 10:%02d", m, i), a, "Song", "LP"))
		}
	}
	month("2025-01", "Alpha", "Beta", "Hush", "Gamma")
	month("2025-02", "Beta", "Alpha", "Hush")
	if got := loyal(f.open(admin(t), "2025").Loyal); got != "none" {
		t.Errorf("two months: %s", got)
	}
	month("2025-04", "Alpha", "Alpha", "Beta", "Hush") // nothing in March
	month("2025-05", "Hush")                           // later hidden: nothing the charts show
	month("2025-12", "Gamma", "Gamma", "Gamma", "Gamma")
	f.hide("artists", "Hush")
	f.guests(everything)
	if got, want := loyal(f.open(admin(t), "2025").Loyal), "3: 2 Alpha 4, 3 Beta 3"; got != want {
		t.Errorf("the preview: %s, want %s", got, want)
	}
	if got, want := loyal(f.open(t.Context(), "2025").Loyal), "3: 2 Alpha 4, 3 Beta 3"; got != want {
		t.Errorf("a guest: %s, want %s", got, want)
	}
	for _, address := range []string{"2025-04", "2025-W14", "2024", "all"} {
		if got := loyal(f.open(admin(t), address).Loyal); got != "none" {
			t.Errorf("%s: %s", address, got)
		}
	}
	f.now = f.at("2026-01-01 00:00") // December is over: Alpha and Beta weren't heard in it
	if got := loyal(f.open(admin(t), "2025").Loyal); got != "none" {
		t.Errorf("in January: %s", got)
	}
	month("2023-12", "Gamma", "Beta") // a year counts for all time, over or not
	if got, want := loyal(f.open(admin(t), "all").Loyal), "2: 1 Gamma 6, 2 Beta 4"; got != want {
		t.Errorf("all time: %s, want %s", got, want)
	}
}

// Rank 11 isn't loyal; the tenth's equals are.
func TestLoyalFavouritesAreOfTheTopTen(t *testing.T) {
	f := newFixture(t)
	for m := 1; m <= 3; m++ {
		for a := range 12 {
			n := 3
			if a == 11 {
				n = 1
			}
			f.add(f.times(n, f.play(fmt.Sprintf("2025-%02d-%02d 10:00", m, a+1), fmt.Sprintf("Artist %02d", a), "Song", "LP"))...)
		}
	}
	got := f.open(admin(t), "2025").Loyal
	if got == nil || len(got.Artists) != 10 || got.Artists[0].Name != "Artist 00" || got.Artists[9].Name != "Artist 09" {
		t.Fatalf("%s", loyal(got))
	}
	f.add(f.times(2, f.play("2025-02-20 10:00", "Artist 10", "Song", "LP"))...)
	if got = f.open(admin(t), "2025").Loyal; got.Artists[0].Name != "Artist 10" || got.Artists[0].Rank != 1 {
		t.Errorf("one of the equals plays more: %s", loyal(got))
	}
}

// Of equals the ones heard first in the year are shown (ADR-0033), however many there are.
func TestLoyalFavouritesOfManyEquals(t *testing.T) {
	f := newFixture(t)
	for m := 1; m <= 3; m++ {
		for a := range 12 {
			f.add(f.play(fmt.Sprintf("2025-%02d-%02d 10:00", m, a+1), fmt.Sprintf("Artist %02d", 12-a), "Song", "LP"))
		}
	}
	got := f.open(admin(t), "2025").Loyal
	want := "3: 1 Artist 12 3, 1 Artist 11 3, 1 Artist 10 3, 1 Artist 09 3, 1 Artist 08 3, 1 Artist 07 3, 1 Artist 06 3, 1 Artist 05 3, 1 Artist 04 3, 1 Artist 03 3"
	if loyal(got) != want {
		t.Errorf("%s, want %s", loyal(got), want)
	}
	if got.Count != 12 {
		t.Errorf("%d loyal artists, want 12", got.Count)
	}
	f.hide("artists", "Artist 01")
	f.guests(everything)
	if got := f.open(t.Context(), "2025").Loyal; got.Count != 11 {
		t.Errorf("a guest: %d loyal artists, want the 11 that are shown", got.Count)
	}
}

// A month counts once it is over: not yet on its last day, and at midnight on New Year's Eve also for the year that was kept.
func TestLoyalFavouritesOnAMonthsLastDay(t *testing.T) {
	f := newFixture(t)
	for _, day := range []string{"2025-01-05", "2025-02-05", "2025-12-05"} {
		f.add(f.play(day+" 10:00", "Alpha", "Song", "LP"))
	}
	for now, want := range map[string]string{"2025-12-31 23:59": "none", "2026-01-01 00:00": "3: 1 Alpha 3"} {
		f.now = f.at(now)
		if got := loyal(f.open(admin(t), "2025").Loyal); got != want {
			t.Errorf("%s: %s, want %s", now, got, want)
		}
	}
}
