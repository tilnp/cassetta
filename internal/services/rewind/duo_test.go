package rewind_test

import (
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func pair(d *rewind.Duo) string {
	if d == nil {
		return "none"
	}
	return fmt.Sprintf("%s & %s %d", d.A.Name, d.B.Name, d.Plays)
}

func TestBestDuo(t *testing.T) {
	f := newFixture(t)
	f.add(f.times(7, with(f.play("2025-03-03 10:00", "", "One", "LP"), "Beta", "Alpha"))...)
	f.add(f.times(4, with(f.play("2025-03-10 10:00", "", "Two", "LP"), "Alpha", "Gamma", "Beta"))...) // in any order, with others
	f.add(f.times(9, with(f.play("2025-02-10 10:00", "", "Two", "LP"), "Alpha", "Gamma"))...)
	f.add(f.times(30, with(f.play("2025-03-11 10:00", "", "Three", "LP"), "Alpha", "Hush"))...)
	f.add(f.times(30, with(f.play("2025-03-12 10:00", "", "Gone", "LP"), "Alpha", "Gamma"))...)
	f.excludeGone()
	f.hide("artists", "Hush")
	f.guests(everything)
	for address, want := range map[string]string{
		"2025-03":  "Beta & Alpha 11",
		"2025":     "Alpha & Gamma 13",
		"all":      "Alpha & Gamma 13",
		"2025-W10": "none", // 7
		"2025-02":  "none", // 9
	} {
		if a, g := pair(f.open(admin(t), address).Duo), pair(f.open(t.Context(), address).Duo); a != want || g != want {
			t.Errorf("%s: %s, a guest: %s; want %s", address, a, g, want)
		}
	}
}
