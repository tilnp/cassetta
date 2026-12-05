package resolve_test

import (
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/resolve"
)

// TestBlankNamesAreRejected: a blank artist or track name has no identity; ingest rejects and counts the listen
// (ADR-0006 amendment, owner decision 2026-12-05).
func TestBlankNamesAreRejected(t *testing.T) {
	cases := []struct {
		in   resolve.Input
		want error
	}{
		{resolve.Input{ArtistName: "", TrackName: "Song"}, resolve.ErrBlankArtist},
		{resolve.Input{ArtistName: " \t ", TrackName: "Song"}, resolve.ErrBlankArtist},
		{resolve.Input{ArtistName: "A", TrackName: ""}, resolve.ErrBlankTrack},
		{resolve.Input{ArtistName: "A", TrackName: "   "}, resolve.ErrBlankTrack},
		{resolve.Input{ArtistName: "", TrackName: ""}, resolve.ErrBlankArtist},
	}
	for _, c := range cases {
		if _, err := resolve.Listen(c.in, rules); !errors.Is(err, c.want) {
			t.Errorf("Listen(%q, %q) error = %v, want %v", c.in.ArtistName, c.in.TrackName, err, c.want)
		}
	}
	// A blank submitter list or MusicBrainz name doesn't rescue a blank artist string.
	in := resolve.Input{ArtistName: " ", TrackName: "Song", ArtistNames: []string{"A"}}
	if _, err := resolve.Listen(in, rules); !errors.Is(err, resolve.ErrBlankArtist) {
		t.Errorf("blank artist with a submitter list: error = %v", err)
	}
	// Names that only look odd are fine.
	for _, in := range []resolve.Input{{ArtistName: ",", TrackName: "-"}, {ArtistName: "•", TrackName: "(feat. X)"}} {
		r, err := resolve.Listen(in, rules)
		if err != nil || r.Primary().Key == "" || r.Track.Key == "" {
			t.Errorf("Listen(%q, %q) = %+v, %v", in.ArtistName, in.TrackName, r, err)
		}
	}
}
