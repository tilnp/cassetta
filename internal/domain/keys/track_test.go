package keys_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

type trackCase struct {
	in    string
	key   string
	feats []string
}

func checkTrack(t *testing.T, cases []trackCase) {
	t.Helper()
	for _, c := range cases {
		got := keys.Track(c.in)
		if got.Key != c.key || !slices.Equal(got.Feats, c.feats) {
			t.Errorf("Track(%q) = {%q %q}, want {%q %q}", c.in, got.Key, got.Feats, c.key, c.feats)
		}
	}
}

func TestTrackRemaster(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song - Remastered 2011", key: "song"},
		{in: "Song (2011 Remaster)", key: "song"},
		{in: "Song [Remastered]", key: "song"},
		{in: "Song - 2011 Remaster", key: "song"},
		{in: "Song - Remastered", key: "song"},
		{in: "Song (Remastered Version)", key: "song"},
		{in: "Song - 2011 Digital Remaster", key: "song"},
		{in: "Song – Digitally Remastered", key: "song"},
		{in: "Song — REMASTERED 2009", key: "song"},
		{in: "Song (Deluxe) - Remastered", key: "song (deluxe)"},
		{in: "Song - Radio Edit - Remastered 2026", key: "song - radio edit"},
		{in: "Song (Live) [Remastered]", key: "song (live)"},
		// Different performances and mixes stay.
		{in: "Song (Live)", key: "song (live)"},
		{in: "Song (Remix)", key: "song (remix)"},
		{in: "Song (Edit)", key: "song (edit)"},
		{in: "Song (Demo)", key: "song (demo)"},
		{in: "Song (Acoustic)", key: "song (acoustic)"},
		{in: "Song (Acoustic Version)", key: "song (acoustic version)"},
		{in: "Song - Radio Edit", key: "song - radio edit"},
		{in: "Song (Re-Recorded / Remastered)", key: "song (re-recorded / remastered)"},
		{in: "Song (Remastered Live)", key: "song (remastered live)"},
		// Only trailing groups; a dash needs spaces around it.
		{in: "Song (Remastered) - Radio Edit", key: "song (remastered) - radio edit"},
		{in: "Song-Remastered", key: "song-remastered"},
		{in: "  Song   [Remastered]  ", key: "song"},
	})
}

func TestTrackBonus(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song - Bonus Track", key: "song"},
		{in: "Song (Bonus Track)", key: "song"},
		{in: "Song (Bonus)", key: "song"},
		{in: "Song [BONUS TRACK]", key: "song"},
		{in: "Song - Bonus", key: "song"},
		{in: "Song - Afro House Remix - Bonus Track", key: "song - afro house remix"},
		{in: "Song - Bonus Track - Remastered", key: "song"},
		{in: "Song (Bonus Remix)", key: "song (bonus remix)"},
		{in: "Song (Track)", key: "song (track)"},
	})
}
