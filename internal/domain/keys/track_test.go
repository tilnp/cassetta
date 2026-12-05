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

func TestTrackFeat(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song (feat. X)", key: "song", feats: []string{"X"}},
		{in: "Song [ft. X]", key: "song", feats: []string{"X"}},
		{in: "Song (featuring X)", key: "song", feats: []string{"X"}},
		{in: "Song (Feat X)", key: "song", feats: []string{"X"}},
		{in: "Song (FEAT. X)", key: "song", feats: []string{"X"}},
		{in: "Song feat. X", key: "song", feats: []string{"X"}},
		{in: "Song ft. X", key: "song", feats: []string{"X"}},
		{in: "Song Featuring X", key: "song", feats: []string{"X"}},
		{in: "Song feat. X & Y", key: "song", feats: []string{"X & Y"}},
		{in: "Waves [feat. A & B] - C Remix", key: "waves - c remix", feats: []string{"A & B"}},
		{in: "Song (feat. A) - Radio Edit", key: "song - radio edit", feats: []string{"A"}},
		{in: "Song feat. X - Radio Edit", key: "song - radio edit", feats: []string{"X"}},
		{in: "Song feat. X (Bonus)", key: "song", feats: []string{"X"}},
		{in: "Song (feat. X) [Remastered]", key: "song", feats: []string{"X"}},
		{in: "Song (feat. A) (Live) (feat. B)", key: "song (live)", feats: []string{"A", "B"}},
		{in: "Song (Mix (feat. X))", key: "song (mix (feat. x))"},
		{in: "Song (feat. X (Y))", key: "song", feats: []string{"X (Y)"}},
		{in: "  Song  (feat.   TIMID.)  ", key: "song", feats: []string{"TIMID."}},
		// "with" is never a feat.; neither is a word that only starts like one.
		{in: "Song (with X)", key: "song (with x)"},
		{in: "Song - with X", key: "song - with x"},
		{in: "Song (Feather Mix)", key: "song (feather mix)"},
		{in: "Song (feat.)", key: "song (feat.)"},
		{in: "Featuring X", key: "featuring x"},
		{in: "Song ft X", key: "song ft x"},
	})
}
