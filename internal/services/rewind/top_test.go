package rewind_test

import (
	"fmt"
	"slices"
	"testing"

	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

// names are a list's entries as "rank name plays", with the artist for an album and the credit for a track.
func names(entries []rewind.Entry) (out []string) {
	for _, e := range entries {
		s := fmt.Sprintf("%d %s %d", e.Rank, e.Name, e.Plays)
		if e.ArtistName != "" {
			s += " by " + e.ArtistName
		}
		for _, a := range e.Credit {
			s += "/" + a.Name
		}
		out = append(out, s)
	}
	return out
}

func wantNames(t *testing.T, what string, got []rewind.Entry, want ...string) {
	t.Helper()
	if n := names(got); !slices.Equal(n, want) {
		t.Errorf("%s: %q, want %q", what, n, want)
	}
}

func TestTopCards(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2024-05-07 10:00", "Alpha", "Before", "LP"))
	f.add(f.times(4, f.play("2025-03-01 10:00", "Alpha", "One", "LP"))...)
	f.add(f.times(3, with(f.play("2025-03-02 10:00", "", "Duet (feat. Hush)", "EP (feat. Hush)"), "Beta", "Hush"))...)
	f.add(f.times(6, f.play("2025-03-03 10:00", "Hush", "Secret", "Hidden LP"))...)
	f.add(f.times(9, f.play("2025-03-03 12:00", "Alpha", "Gone", "Gone"))...)
	for i := range 5 {
		f.add(f.times(2, f.play(fmt.Sprintf("2025-03-1%d 10:00", i), fmt.Sprint("Artist ", i), fmt.Sprint("Song ", i), fmt.Sprint("Album ", i)))...)
	}
	f.excludeGone()
	f.hide("artists", "Hush")
	f.guests(everything)

	got := f.open(admin(t), "2025-03")
	wantNames(t, "admin's artists", got.TopArtists.Entries, "1 Alpha 4", "2 Beta 3", "3 Artist 0 2", "3 Artist 1 2", "3 Artist 2 2")
	wantNames(t, "admin's albums", got.TopReleases, "1 LP 4 by Alpha", "2 EP (feat. Hush) 3 by Beta", "3 Album 0 2 by Artist 0", "3 Album 1 2 by Artist 1", "3 Album 2 2 by Artist 2")
	wantNames(t, "admin's tracks", got.TopTracks, "1 One 4 by Alpha/Alpha", "2 Duet (feat. Hush) 3 by Beta/Beta/Hush", "3 Song 0 2 by Artist 0/Artist 0",
		"3 Song 1 2 by Artist 1/Artist 1", "3 Song 2 2 by Artist 2/Artist 2")
	if want := 4.0 / 23; got.TopArtists.Share != want || got.TopArtists.Since.String() != "2024-05-07" {
		t.Errorf("the first artist: share %v (want %v) since %s", got.TopArtists.Share, want, got.TopArtists.Since)
	}

	guest := f.open(t.Context(), "2025-03")
	wantNames(t, "guest's artists", guest.TopArtists.Entries, names(got.TopArtists.Entries)...)
	wantNames(t, "guest's albums", guest.TopReleases[:2], "1 LP 4 by Alpha", "2 EP 3 by Beta")
	wantNames(t, "guest's tracks", guest.TopTracks[:2], "1 One 4 by Alpha/Alpha", "2 Duet 3 by Beta/Beta")
	wantNames(t, "admin's albums stay as they were", f.open(admin(t), "2025-03").TopReleases[1:2], "2 EP (feat. Hush) 3 by Beta")
}

// "With you since" is as exact as what the guest may open: 7 May 2024 lies further back than 12 months.
func TestTopArtistSince(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2024-05-07 10:00", "Alpha", "One", "LP"), f.play("2025-03-01 10:00", "Alpha", "One", "LP"))
	reach := func(n int) domain.KindAccess {
		return domain.KindAccess{Enabled: true, Reach: domain.Reach{Previous: n}}
	}
	for want, a := range map[string]domain.Access{ // the newest month is 2025-11
		"":           {Month: reach(17)},
		"2024-05":    {Month: reach(18)},
		"2024-W19":   {Month: reach(18), Week: reach(100)},
		"2024-05-07": {Month: reach(17), SingleDays: true},
	} {
		f.guests(a)
		if got := f.open(t.Context(), "2025-03").TopArtists.Since.String(); got != want {
			t.Errorf("%+v: since %q, want %q", a, got, want)
		}
	}
}

// Without listens there are no lists; with only a hidden artist's, and listens without an album, neither.
func TestTopCardsAreAbsent(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-03-01 10:00", "Hush", "Secret", "LP"), f.play("2025-04-01 10:00", "Alpha", "One", ""))
	f.hide("artists", "Hush")
	for address, lists := range map[string][3]bool{"2025-02": {}, "2025-03": {}, "2025-04": {true, false, true}} {
		got := f.open(admin(t), address)
		if have := [3]bool{got.TopArtists != nil, got.TopReleases != nil, got.TopTracks != nil}; have != lists {
			t.Errorf("%s: %v, want %v", address, have, lists)
		}
	}
}
