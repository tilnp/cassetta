package resolve_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
)

func TestReleaseKeyFromSubmittedName(t *testing.T) {
	base := resolve.Input{ArtistName: "A", TrackName: "Song", ReleaseName: "Album (Deluxe Edition)"}
	got := listen(t, base, rules)
	if got.Release == nil {
		t.Fatal("no release for a listen with a release name")
	}
	if got.Release.Key != "album" || got.Release.Title != "Album (Deluxe Edition)" || got.Release.ScopeKey != "a" {
		t.Errorf("Release = %+v", *got.Release)
	}

	// MusicBrainz attributes and the mapping never change the release key (ADR-0009).
	variants := map[string]resolve.Input{}
	v := base
	v.ReleaseMBID = "rel-1"
	variants["release_mbid"] = v
	v = base
	v.ReleaseGroupMBID = "rg-1"
	variants["release_group_mbid"] = v
	v = base
	v.RecordingMBID = "rec-1"
	v.MBArtists = []credits.MBArtist{{CreditName: "A", MBID: "a-1"}}
	variants["mapping"] = v
	for name, in := range variants {
		r := listen(t, in, rules).Release
		if r == nil || r.Key != got.Release.Key || r.ScopeKey != got.Release.ScopeKey {
			t.Errorf("%s changed the release: %+v", name, r)
		}
	}
}

func TestNoReleaseName(t *testing.T) {
	for _, name := range []string{"", "   ", "\u200b\u2060", " \ufeff "} { // format characters only: blank too
		in := resolve.Input{ArtistName: "A", TrackName: "Song", ReleaseName: name, ReleaseMBID: "rel-1"}
		if r := listen(t, in, rules).Release; r != nil {
			t.Errorf("release name %q gave a release: %+v", name, *r)
		}
	}
}
