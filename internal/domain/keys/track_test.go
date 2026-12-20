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
		{in: "Song (Deluxe) - Remastered", key: "song"},
		{in: "Song - Radio Edit - Remastered 2026", key: "song (radio edit)"},
		{in: "Song (Live) [Remastered]", key: "song (live)"},
		// Different performances and mixes stay.
		{in: "Song (Live)", key: "song (live)"},
		{in: "Song (Remix)", key: "song (remix)"},
		{in: "Song (Edit)", key: "song (edit)"},
		{in: "Song (Demo)", key: "song (demo)"},
		{in: "Song (Acoustic)", key: "song (acoustic)"},
		{in: "Song (Acoustic Version)", key: "song (acoustic version)"},
		{in: "Song - Radio Edit", key: "song (radio edit)"},
		{in: "Song (Re-Recorded / Remastered)", key: "song (re-recorded / remastered)"},
		{in: "Song (Remastered Live)", key: "song (remastered live)"},
		// Only trailing groups; a dash needs spaces around it.
		{in: "Song (Remastered) - Radio Edit", key: "song (remastered) (radio edit)"},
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
		{in: "Song - Afro House Remix - Bonus Track", key: "song (afro house remix)"},
		{in: "Song - Bonus Track - Remastered", key: "song"},
		{in: "Song (Bonus Remix)", key: "song (bonus remix)"},
		{in: "Song (Track)", key: "song (track)"},
	})
}

// TestTrackEditionLabels: the release edition labels are stripped from track titles too (owner decision after the
// export key report, 2026-12-06); the store type "EP"/"Single" is not.
func TestTrackEditionLabels(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Black Friday (pretty like the sun) (deluxe version)", key: "black friday (pretty like the sun)"},
		{in: "Song (Deluxe)", key: "song"},
		{in: "Song - Deluxe Edition", key: "song"},
		{in: "Song (Super Deluxe Edition)", key: "song"},
		{in: "Song [Expanded]", key: "song"},
		{in: "Song (10th Anniversary Edition)", key: "song"},
		{in: "Song (The Deluxe Edition)", key: "song"},
		{in: "Song (Complete Edition)", key: "song"},
		{in: "Song (Ultimate Edition)", key: "song"},
		{in: "Song - The Paradise Edition", key: "song"},
		{in: "Song (Collector’s Edition)", key: "song"},
		{in: "Song (Deluxe Edition) [Remastered]", key: "song"},
		{in: "Song (feat. X) (Deluxe Version)", key: "song", feats: []string{"X"}},
		{in: "Song (Live) (Deluxe)", key: "song (live)"},
		// Not edition labels: they stay.
		{in: "Song (EP)", key: "song (ep)"},
		{in: "Song (Single)", key: "song (single)"},
		{in: "Song (Single Version)", key: "song (single version)"},
		{in: "Song (Deluxe Remix)", key: "song (deluxe remix)"},
		{in: "Song (International Deluxe Version)", key: "song (international deluxe version)"},
		{in: "Song (Edition)", key: "song (edition)"},
		{in: "Song (Super)", key: "song (super)"},
		// A whole title that is a label stays.
		{in: "Deluxe Edition", key: "deluxe edition"},
	})
}

// TestTrackBracketForm: "Title - X", "Title (X)" and "Title [X]" are one key, the round-bracket form (owner decision
// after the export key report, 2026-12-06). Every trailing group takes it, from the end; inner brackets stay.
func TestTrackBracketForm(t *testing.T) {
	const waves = "waves (robin schulz radio edit)"
	checkTrack(t, []trackCase{
		{in: "Waves - Robin Schulz Radio Edit", key: waves},
		{in: "Waves (Robin Schulz radio edit)", key: waves},
		{in: "Waves [Robin Schulz Radio Edit]", key: waves},
		{in: "Waves – Robin Schulz Radio Edit", key: waves},
		{in: "Waves - (Robin Schulz Radio Edit)", key: waves},
		{in: "Waves(Robin Schulz Radio Edit)", key: waves},
		{in: "Waves ( Robin Schulz Radio Edit )", key: waves},
		{in: "Song - A - B", key: "song (a) (b)"},
		{in: "Song (A) [B]", key: "song (a) (b)"},
		{in: "Song - A (B)", key: "song (a) (b)"},
		{in: "Song (A) - B", key: "song (a) (b)"},
		{in: "Song [Mix (Edit)]", key: "song (mix (edit))"},
		{in: "Song - A (B) C", key: "song (a (b) c)"},
		{in: "[Intro]", key: "(intro)"},
		{in: "Intro - Part 1", key: "intro (part 1)"},
		{in: "Song ()", key: "song ()"},
		// Stripping still comes first; a whole-title tag falls back in the bracket form.
		{in: "Song - Radio Edit - Remastered 2026", key: "song (radio edit)"},
		{in: "Song (Remastered) - Radio Edit", key: "song (remastered) (radio edit)"},
		{in: "Waves [feat. A & B] - C Remix", key: "waves (c remix)", feats: []string{"A & B"}},
		{in: "[Remastered]", key: "(remastered)"},
		{in: "(Remastered)", key: "(remastered)"},
		// Not a group: no spaced dash, an unbalanced dashed tail, unbalanced brackets.
		{in: "Song-Remix", key: "song-remix"},
		{in: "- Remix", key: "- remix"},
		{in: "Song - Mix (", key: "song - mix ("},
		{in: "Song - Mix )", key: "song - mix )"},
		{in: "Song (Mix", key: "song (mix"},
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
		{in: "Waves [feat. A & B] - C Remix", key: "waves (c remix)", feats: []string{"A & B"}},
		{in: "Song (feat. A) - Radio Edit", key: "song (radio edit)", feats: []string{"A"}},
		{in: "Song feat. X - Radio Edit", key: "song (radio edit)", feats: []string{"X"}},
		{in: "Song feat. X (Bonus)", key: "song", feats: []string{"X"}},
		{in: "Song (feat. X) [Remastered]", key: "song", feats: []string{"X"}},
		{in: "Song (feat. A) (Live) (feat. B)", key: "song (live)", feats: []string{"A", "B"}},
		{in: "Song (Mix (feat. X))", key: "song (mix)", feats: []string{"X"}}, // nested (A5 review)
		{in: "Song (feat. X (Y))", key: "song", feats: []string{"X (Y)"}},
		{in: "  Song  (feat.   TIMID.)  ", key: "song", feats: []string{"TIMID."}},
		// "with" is never a feat.; neither is a word that only starts like one.
		{in: "Song (with X)", key: "song (with x)"},
		{in: "Song - with X", key: "song (with x)"},
		{in: "Song (Feather Mix)", key: "song (feather mix)"},
		{in: "Song (feat.)", key: "song (feat.)"},
		{in: "Featuring X", key: "featuring x"},
		// A leading unbracketed part stays in the key and isn't credited; only a guest's display drops it (Q32).
		{in: "feat. X", key: "feat. x"},
		{in: "Feat. X - Song", key: "feat. x (song)"},
		{in: "Song ft X", key: "song ft x"},
	})
}
