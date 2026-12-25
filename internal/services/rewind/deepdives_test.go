package rewind_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func dives(ds []rewind.DeepDive) string {
	var out []string
	for _, d := range ds {
		out = append(out, fmt.Sprintf("%s/%s %d", d.Release.ArtistName, d.Release.Name, d.Tracks))
	}
	return strings.Join(out, ", ")
}

func TestDeepDives(t *testing.T) {
	f := newFixture(t)
	album := func(day int, artist, title string, tracks int) {
		for i := range tracks {
			f.add(f.play(fmt.Sprintf("2025-03-%02d 10:%02d", day, i), artist, fmt.Sprint(title, " song ", i), title))
		}
	}
	album(3, "Alpha", "Four", 4)
	f.add(f.times(9, f.play("2025-03-03 12:00", "Alpha", "Four song 0", "Four"))...) // the same track again
	album(4, "Alpha", "Five (feat. Hush)", 5)
	album(5, "Beta", "Seven", 7)
	f.add(f.play("2025-03-05 11:00", "Beta", "Gone", "Seven"))
	album(6, "Hush", "Secret", 9)
	album(7, "Gamma", "Also five", 5)
	f.excludeGone()
	f.hide("artists", "Hush")
	f.guests(everything)
	want := "Beta/Seven 7, Alpha/Five (feat. Hush) 5, Gamma/Also five 5"
	for _, address := range []string{"2025-03", "2025", "all"} {
		if got := dives(f.open(admin(t), address).DeepDives); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
		if got := dives(f.open(t.Context(), address).DeepDives); got != strings.Replace(want, " (feat. Hush)", "", 1) {
			t.Errorf("a guest, %s: %s", address, got)
		}
	}
	for _, address := range []string{"2025-W10", "2025-02"} {
		if got := f.open(admin(t), address).DeepDives; got != nil {
			t.Errorf("%s: %s", address, dives(got))
		}
	}
}
