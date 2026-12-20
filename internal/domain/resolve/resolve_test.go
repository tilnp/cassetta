package resolve_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
)

var rules = credits.DefaultRules()

// listen resolves in and fails the test on an error.
func listen(t *testing.T, in resolve.Input, r credits.Rules) resolve.Resolved {
	t.Helper()
	got, err := resolve.Listen(in, r)
	if err != nil {
		t.Fatalf("Listen(%+v): %v", in, err)
	}
	return got
}

func TestListenCredit(t *testing.T) {
	got := listen(t, resolve.Input{
		ArtistName:  "A, B",
		TrackName:   "Song (feat. C) - Remastered",
		ArtistNames: []string{"A", "B"},
		MBArtists:   []credits.MBArtist{{CreditName: "A", MBID: "mbid-a", JoinPhrase: ", "}, {CreditName: "B"}},
	}, rules)
	want := resolve.CreditIdentity{
		RawName:     "A, B",
		ArtistNames: `["A","B"]`,
		MBArtists:   `[{"artist_credit_name":"A","artist_mbid":"mbid-a","join_phrase":", "},{"artist_credit_name":"B","artist_mbid":"","join_phrase":""}]`,
		TitleFeats:  `["C"]`,
	}
	if got.Credit != want {
		t.Errorf("Credit = %+v, want %+v", got.Credit, want)
	}
	wantArtists := []resolve.Artist{
		{Name: "A", MBID: "mbid-a", Key: "a"}, {Name: "B", Key: "b"}, {Name: "C", Key: "c"},
	}
	if !slices.Equal(got.Artists, wantArtists) {
		t.Errorf("Artists = %+v, want %+v", got.Artists, wantArtists)
	}
	if got.Primary() != wantArtists[0] {
		t.Errorf("Primary = %+v", got.Primary())
	}
	if got.Track != (resolve.Track{ScopeKey: "a", Key: "song", Title: "Song (feat. C) - Remastered"}) {
		t.Errorf("Track = %+v", got.Track)
	}
	if got.CreditDisplay() != "A, B, C" {
		t.Errorf("CreditDisplay = %q", got.CreditDisplay())
	}
}

func TestListenCreditAbsentLists(t *testing.T) {
	got := listen(t, resolve.Input{ArtistName: "A", TrackName: "Song"}, rules)
	if got.Credit != (resolve.CreditIdentity{RawName: "A"}) {
		t.Errorf("Credit = %+v, want only the raw name", got.Credit)
	}
}

// TestTrackKeyAcrossCredits: a song is keyed by its primary artist, so two scrobbles with different credit strings
// but the same primary artist are one track (ADR-0009).
func TestTrackKeyAcrossCredits(t *testing.T) {
	a := listen(t, resolve.Input{ArtistName: "Artist feat. Guest", TrackName: "Song"}, rules)
	b := listen(t, resolve.Input{ArtistName: "ARTIST", TrackName: "Song (feat. Guest)"}, rules)
	c := listen(t, resolve.Input{ArtistName: "Artist, Other", TrackName: "Song - Remastered 2011"}, rules)
	if a.Track.ScopeKey != b.Track.ScopeKey || a.Track.Key != b.Track.Key ||
		a.Track.ScopeKey != c.Track.ScopeKey || a.Track.Key != c.Track.Key {
		t.Errorf("one song gave different track keys: %+v, %+v, %+v", a.Track, b.Track, c.Track)
	}
	if a.Credit == b.Credit || a.Credit == c.Credit {
		t.Error("different credit strings gave one credit identity")
	}
	other := listen(t, resolve.Input{ArtistName: "Guest, Artist", TrackName: "Song"}, rules)
	if other.Track.ScopeKey == a.Track.ScopeKey {
		t.Error("another primary artist shares the track scope")
	}
}

// An artist name with a feat. part is two credited artists, the first the primary one, so its track is filed under
// it (ADR-0008 amendment of 2026-12-20, area A11).
func TestListenArtistNameFeat(t *testing.T) {
	for _, artist := range []string{"Alpha (feat. Hush)", "Alpha [feat. Hush]"} {
		got := listen(t, resolve.Input{ArtistName: artist, TrackName: "Song (feat. Cee)"}, rules)
		want := []resolve.Artist{{Name: "Alpha", Key: "alpha"}, {Name: "Hush", Key: "hush"}, {Name: "Cee", Key: "cee"}}
		if !slices.Equal(got.Artists, want) || got.Track.ScopeKey != "alpha" {
			t.Errorf("%q: Artists = %+v (track under %q), want %+v under alpha", artist, got.Artists, got.Track.ScopeKey, want)
		}
		if got.Credit.RawName != artist || got.CreditDisplay() != "Alpha, Hush, Cee" {
			t.Errorf("%q: Credit %+v, display %q", artist, got.Credit, got.CreditDisplay())
		}
	}
}
