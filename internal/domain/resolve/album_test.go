package resolve_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
)

func album(t *testing.T, in resolve.Input, r credits.Rules) resolve.Release {
	t.Helper()
	in.TrackName, in.ReleaseName = "Song", "Album"
	got := listen(t, in, r).Release
	if got == nil {
		t.Fatal("no release")
	}
	return *got
}

func TestAlbumArtist(t *testing.T) {
	cases := []struct {
		name string
		in   resolve.Input
		want resolve.Artist
	}{
		{"submitted release artist", resolve.Input{ArtistName: "A", ReleaseArtistName: "R"}, resolve.Artist{Name: "R", Key: "r"}},
		{"first of a multi-artist string", resolve.Input{ArtistName: "B", ReleaseArtistName: "A, B"}, resolve.Artist{Name: "A", Key: "a"}},
		{
			"never-split applies",
			resolve.Input{ArtistName: "X", ReleaseArtistName: "Tyler, The Creator, X"},
			resolve.Artist{Name: "Tyler, The Creator", Key: "tyler, the creator"},
		},
		{
			"no release artist: the primary artist with its MBID",
			resolve.Input{ArtistName: "A, B", MBArtists: []credits.MBArtist{{CreditName: "A", MBID: "mbid-a"}}},
			resolve.Artist{Name: "A", MBID: "mbid-a", Key: "a"},
		},
		{
			"a feat. part in the release artist (ADR-0008 amendment of 2026-12-20)",
			resolve.Input{ArtistName: "Beta", ReleaseArtistName: "Alpha (feat. Hush)"},
			resolve.Artist{Name: "Alpha", Key: "alpha"},
		},
		{"blank release artist", resolve.Input{ArtistName: "A", ReleaseArtistName: "  "}, resolve.Artist{Name: "A", Key: "a"}},
		{
			"format characters only are blank",
			resolve.Input{ArtistName: "A", ReleaseArtistName: "\u200b\u2060"},
			resolve.Artist{Name: "A", Key: "a"},
		},
		{
			"an LB name doesn't keep the release artist whole",
			resolve.Input{ArtistName: "X", ReleaseArtistName: "Dream, Ivory, X", MBArtists: []credits.MBArtist{{CreditName: "Dream, Ivory", MBID: "d"}}},
			resolve.Artist{Name: "Dream", Key: "dream"},
		},
		{
			"a credited artist lends its MBID",
			resolve.Input{ArtistName: "A", ReleaseArtistName: "a", MBArtists: []credits.MBArtist{{CreditName: "A", MBID: "mbid-a"}}},
			resolve.Artist{Name: "a", MBID: "mbid-a", Key: "a"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := album(t, c.in, rules)
			if got.AlbumArtist != c.want || got.ScopeKey != c.want.Key {
				t.Errorf("album artist = %+v (scope %q), want %+v", got.AlbumArtist, got.ScopeKey, c.want)
			}
		})
	}
}

func TestAlbumArtistOverride(t *testing.T) {
	r := credits.DefaultRules()
	r.Overrides = map[string][]string{"A, B": {"A, B"}}
	if got := album(t, resolve.Input{ArtistName: "C", ReleaseArtistName: "A, B"}, r); got.AlbumArtist.Name != "A, B" {
		t.Errorf("override ignored: %+v", got.AlbumArtist)
	}
}

func TestCompilation(t *testing.T) {
	cases := []struct {
		name string
		in   resolve.Input
		want bool
	}{
		{"by name", resolve.Input{ArtistName: "A", ReleaseArtistName: "Various Artists"}, true},
		{"by name in another case", resolve.Input{ArtistName: "A", ReleaseArtistName: "VARIOUS ARTISTS"}, true},
		{"by MBID as the primary artist", resolve.Input{
			ArtistName: "VA", MBArtists: []credits.MBArtist{{CreditName: "VA", MBID: resolve.VariousArtistsMBID}},
		}, true},
		{"by name as the primary artist", resolve.Input{ArtistName: "various artists"}, true},
		{"an ordinary album", resolve.Input{ArtistName: "A", ReleaseArtistName: "A"}, false},
		{"various artists only as a later credit", resolve.Input{ArtistName: "A", ReleaseArtistName: "A, Various Artists"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := album(t, c.in, rules); got.IsCompilation != c.want {
				t.Errorf("IsCompilation = %v, want %v (album artist %+v)", got.IsCompilation, c.want, got.AlbumArtist)
			}
		})
	}
}

// TestNeverSplitSuggestions: a listen's suggestions come from every string it splits: the artist field, the title's
// feat. parts and the release artist, once each.
func TestNeverSplitSuggestions(t *testing.T) {
	mb := []credits.MBArtist{{CreditName: "Dream, Ivory"}, {CreditName: "A, B"}, {CreditName: "C, D"}}
	got := listen(t, resolve.Input{
		ArtistName: "Dream, Ivory", TrackName: "Song (feat. C, D)", ReleaseName: "Album",
		ReleaseArtistName: "A, B, dream, ivory", MBArtists: mb,
	}, rules)
	if want := []string{"Dream, Ivory", "C, D", "A, B"}; !slices.Equal(got.NeverSplitSuggestions, want) {
		t.Errorf("NeverSplitSuggestions = %q, want %q", got.NeverSplitSuggestions, want)
	}
	if got := listen(t, resolve.Input{ArtistName: "A, B", TrackName: "Song"}, rules); got.NeverSplitSuggestions != nil {
		t.Errorf("no LB list: NeverSplitSuggestions = %q", got.NeverSplitSuggestions)
	}
}
