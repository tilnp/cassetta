package rewind_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func moves(c *rewind.Climbers) string {
	if c == nil {
		return "none"
	}
	list := func(ms []rewind.Move) string {
		var out []string
		for _, m := range ms {
			out = append(out, fmt.Sprintf("%s %d>%d", m.Artist.Name, m.Was, m.Now))
		}
		return strings.Join(out, ", ")
	}
	return list(c.In) + " | " + list(c.Out)
}

func TestClimbers(t *testing.T) {
	f := newFixture(t)
	month := func(m string, plays map[string]int) {
		for a, n := range plays {
			f.add(f.times(n, f.play(m+"-05 10:00", a, "Song", "LP"))...)
		}
	}
	month("2025-01", map[string]int{"Alpha": 5, "Beta": 4, "Gamma": 3, "Delta": 2, "Hush": 9})
	month("2025-02", map[string]int{"Alpha": 5, "Beta": 3, "Gamma": 4, "New": 2, "Hush": 1})
	month("2025-04", map[string]int{"Alpha": 1})
	f.hide("artists", "Hush")
	f.guests(everything)
	for address, want := range map[string]string{
		"2025-02": "Gamma 3>2, Beta 2>3, New 0>4 | Delta 4>0", // Alpha stays first
		"2025-01": "none",                                     // nothing heard before
		"2025-03": "none",                                     // nothing heard now
		"2025-04": "none",                                     // nothing heard in March
		"all":     "none",
	} {
		if got := moves(f.open(admin(t), address).Climbers); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
		if got := moves(f.open(t.Context(), address).Climbers); got != want {
			t.Errorf("a guest, %s: %s, want %s", address, got, want)
		}
	}
	month("2025-05", map[string]int{"Alpha": 7})
	if got := moves(f.open(admin(t), "2025-05").Climbers); got != "none" {
		t.Errorf("the same rank: %s", got)
	}
}

// A year's preview is compared with the same days: what was heard later in the last one doesn't count. The listens needn't reach
// back to its first day, unlike for the numbers.
func TestClimbersOfTheSameDays(t *testing.T) {
	f := newFixture(t)
	f.now = f.at("2025-12-25 14:00")
	f.add(f.play("2024-05-10 10:00", "Alpha", "Song", "LP"), f.play("2025-06-10 10:00", "Alpha", "Song", "LP"))
	f.add(f.times(3, f.play("2024-12-26 10:00", "Beta", "Song", "LP"))...)
	f.add(f.times(2, f.play("2025-06-11 10:00", "Beta", "Song", "LP"))...)
	got := f.open(admin(t), "2025")
	if want := "Beta 0>1, Alpha 1>2 | "; moves(got.Climbers) != want {
		t.Errorf("%s, want %s", moves(got.Climbers), want)
	}
	if got.Main.Change != nil {
		t.Errorf("the numbers are compared with a part of the days: %s", change(got.Main.Change))
	}
}

// Ranks beyond the ten are said as they are, and an equal of the tenth hasn't left.
func TestClimbersBeyondTheTopTen(t *testing.T) {
	f := newFixture(t)
	for i := range 13 {
		a := fmt.Sprintf("Artist %02d", i)
		f.add(f.times(13-i, f.play(fmt.Sprintf("2025-01-%02d 10:00", i+1), a, "Song", "LP"))...)
		n := 13 - i
		switch i {
		case 12:
			n = 20 // from 13 to 1
		case 8:
			n = 4 // from 9 to 10, with Artist 09
		case 0:
			n = 1 // from 1 to 13
		}
		f.add(f.times(n, f.play(fmt.Sprintf("2025-02-%02d 10:00", i+1), a, "Song", "LP"))...)
	}
	got := f.open(admin(t), "2025-02").Climbers
	if s := moves(got); !strings.HasPrefix(s, "Artist 12 13>1, ") || !strings.HasSuffix(s, " | Artist 00 1>13") {
		t.Errorf("%s", s)
	}
}
