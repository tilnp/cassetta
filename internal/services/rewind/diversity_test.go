package rewind_test

import (
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func TestDiversity(t *testing.T) {
	f := newFixture(t)
	for i := range 11 { // Artist 0 to 9 are the top ten
		f.add(f.times(12-i, f.play(fmt.Sprintf("2025-03-%02d 10:00", i+1), fmt.Sprint("Artist ", i), "Song", "LP"))...)
	}
	f.add(f.play("2025-03-20 10:00", "Once", "Song", "LP"), f.play("2025-03-20 11:00", "Hush", "Song", "LP"), f.play("2025-03-20 12:00", "Gone", "Gone", "LP"))
	f.excludeGone()
	f.hide("artists", "Hush")
	f.guests(everything)
	want := rewind.Diversity{Share: 75.0 / 79, Top: 10, PlayedOnce: 2}
	if got := f.open(admin(t), "2025-03").Diversity; got == nil || *got != want {
		t.Errorf("admin: %+v, want %+v", got, want)
	}
	want.PlayedOnce = 1
	if got := f.open(t.Context(), "2025-03").Diversity; got == nil || *got != want {
		t.Errorf("a guest: %+v, want %+v", got, want)
	}
	if got := f.open(admin(t), "2025-02").Diversity; got != nil {
		t.Errorf("without listens: %+v", got)
	}
}

// Plays that several top artists share count once: never over 100 %.
func TestDiversityOfSharedPlays(t *testing.T) {
	f := newFixture(t)
	f.add(f.times(3, with(f.play("2025-03-01 10:00", "", "Song", "LP"), "Alpha", "Beta", "Gamma"))...)
	f.add(f.play("2025-03-02 10:00", "Hush", "Song", "LP"))
	f.hide("artists", "Hush")
	if got, want := f.open(admin(t), "2025-03").Diversity, (rewind.Diversity{Share: 0.75, Top: 3, PlayedOnce: 1}); got == nil || *got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}
