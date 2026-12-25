package rewind_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func found(d *rewind.Discoveries) string {
	if d == nil {
		return "none"
	}
	s := fmt.Sprintf("%d artists, %d albums, %d tracks, top", d.Artists, d.Releases, d.Tracks)
	for _, e := range d.Top {
		s += fmt.Sprintf(" %s %d", e.Name, e.Plays)
	}
	if d.Find != nil {
		s += ", find " + d.Find.Name
	}
	return s
}

func TestDiscoveries(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2024-05-15 10:00", "Alpha", "One", "LP")) // the first listen: 2024, 2024-05, 2024-W20
	f.add(f.times(4, f.play("2024-06-10 10:00", "Beta", "Two", "EP"))...)
	f.add(f.times(5, f.play("2025-02-10 10:00", "Gamma", "Three", "EP"))...)
	f.add(f.play("2025-02-11 10:00", "Alpha", "Four", "LP"), f.play("2025-02-11 11:00", "Beta", "Two", "EP"))
	f.add(f.times(9, f.play("2025-02-12 10:00", "Hush", "Secret", "Hidden"))...)
	f.add(f.times(9, f.play("2025-02-13 10:00", "Gone", "Gone", "Gone"))...)
	f.add(f.times(3, f.play("2025-03-13 10:00", "Alpha", "One", "LP"))...)
	f.exclude("Gone")
	f.hide("artists", "Hush")
	f.guests(everything)
	for address, want := range map[string]string{
		"2024": "none", "2024-05": "none", "2024-W20": "none", "all": "none", // with the first listen
		"2024-06":  "1 artists, 1 albums, 1 tracks, top Beta 4", // 4 plays are no find
		"2024-W24": "1 artists, 1 albums, 1 tracks, top Beta 4",
		"2024-07":  "none", "2025-03": "none", // nothing new
		"2025":     "2 artists, 2 albums, 3 tracks, top Gamma 5, find Gamma",
		"2025-02":  "2 artists, 2 albums, 3 tracks, top Gamma 5, find Gamma",
		"2025-W07": "2 artists, 2 albums, 3 tracks, top Gamma 5, find Gamma",
	} {
		if got := found(f.open(admin(t), address).Discoveries); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
	if got, want := found(f.open(t.Context(), "2025-02").Discoveries), "1 artists, 1 albums, 2 tracks, top Gamma 5, find Gamma"; got != want {
		t.Errorf("a guest: %s, want %s", got, want)
	}
}

// When only hidden things were new, the admin reads how many, a guest gets no card.
func TestDiscoveriesOfHiddenOnly(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2024-05-15 10:00", "Alpha", "One", "LP"), f.play("2025-02-12 10:00", "Hush", "Secret", "Hidden"))
	f.hide("artists", "Hush")
	f.guests(everything)
	if got, want := found(f.open(admin(t), "2025-02").Discoveries), "1 artists, 1 albums, 1 tracks, top"; got != want {
		t.Errorf("admin: %s, want %s", got, want)
	}
	if got := f.open(t.Context(), "2025-02").Discoveries; got != nil {
		t.Errorf("a guest: %s", found(got))
	}
}

// At most five of the new artists are named, the most played first.
func TestDiscoveriesNameFive(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2024-05-15 10:00", "Alpha", "One", "LP"))
	for i := range 7 {
		f.add(f.times(i+1, f.play(fmt.Sprintf("2025-02-1%d 10:00", i), fmt.Sprint("New ", i), "Song", "LP"))...)
	}
	var got []string
	for _, e := range f.open(admin(t), "2025-02").Discoveries.Top {
		got = append(got, e.Name)
	}
	if want := []string{"New 6", "New 5", "New 4", "New 3", "New 2"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}
