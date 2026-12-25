package rewind_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func ends(b *rewind.Bookends) string {
	if b == nil {
		return "none"
	}
	one := func(l rewind.Listen) string {
		s := time.Unix(l.At, 0).UTC().Format("2006-01-02 15:04 ") + l.Track.Name + " by"
		for _, a := range l.Track.Credit {
			s += "/" + a.Name
		}
		return s
	}
	if b.Last == nil {
		return one(b.First)
	}
	return one(b.First) + " to " + one(*b.Last)
}

// A guest never gets the card: with every setting on, nothing hidden, and for whatever period.
func TestBookendsAreAdminOnly(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2024-01-01 00:05", "Gone", "Gone", "LP"),
		with(f.play("2024-01-01 00:10", "", "Secret (feat. Hush)", "LP"), "Hush", "Alpha"),
		f.play("2024-06-01 10:00", "Alpha", "Two", "LP"),
		f.play("2024-12-31 23:59", "Beta", "Three", "LP"),
		f.play("2025-01-02 08:00", "Alpha", "Two", "LP"), f.play("2025-06-14 08:00", "Alpha", "Four", "LP"))
	f.excludeGone()
	f.guests(everything)
	first := "2024-01-01 00:10 Secret (feat. Hush) by/Hush/Alpha"
	for _, hidden := range []bool{false, true} {
		if hidden {
			f.hide("artists", "Hush")
		}
		for address, want := range map[string]string{
			"2024":     first + " to 2024-12-31 23:59 Three by/Beta",
			"2025":     "2025-01-02 08:00 Two by/Alpha", // the current year
			"all":      first,
			"2024-01":  "none",
			"2024-W01": "none",
			"2023":     "none",
		} {
			if got := ends(f.open(admin(t), address).Bookends); got != want {
				t.Errorf("hidden %t: %s: %s, want %s", hidden, address, got, want)
			}
			if got := f.open(t.Context(), address).Bookends; got != nil {
				t.Errorf("hidden %t: a guest, %s: %s", hidden, address, ends(got))
			}
		}
	}
	f.now = f.at("2024-12-31 23:59") // the year's last day: it isn't over
	if got := ends(f.open(admin(t), "2024").Bookends); got != first {
		t.Errorf("on New Year's Eve: %s", got)
	}
	f.now = f.now.Add(time.Minute)
	if got, want := ends(f.open(admin(t), "2024").Bookends), fmt.Sprint(first, " to 2024-12-31 23:59 Three by/Beta"); got != want {
		t.Errorf("a minute later: %s, want %s", got, want)
	}
}
