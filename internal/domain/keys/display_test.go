package keys_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// TrackDisplay is the title as a guest sees it: without the feat. parts the track key strips, so a title never names
// an artist the credit leaves out (ADR-0012 amendment). The submitted spelling stays where it can.
func TestTrackDisplay(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Song", "Song"},
		{"Song  Title", "Song  Title"}, // no feat. part: the title as is, spaces included
		{"Song (feat. Hidden)", "Song"},
		{"Song (Feat. Hidden) (Remastered 2011)", "Song (Remastered 2011)"}, // tags stay: only feat. parts go
		{"Song [ft. A & B] (Live)", "Song (Live)"},
		{"Song (feat. A) (featuring B)", "Song"},
		{"Song feat. Hidden - Remix", "Song - Remix"},
		{"Song - feat. Hidden", "Song"},
		{"(feat. Hidden) - Song", "Song"},
		{"Song (with Hidden)", "Song (with Hidden)"}, // "with" is never a feat. (ADR-0010)
		{"Don’t Stop (feat. X)", "Don’t Stop"},       // the submitted apostrophe kept
		{"Song—Title (feat. X)", "Song—Title"},
		// A part the raw title hides (a format character after "feat.") is still removed, in the cleaned form.
		{"Don’t Stop (feat.\u200b X)", "Don't Stop"},
		{"Song (feat.\u00a0X)", "Song"},
		// A title that is only a feat. part stays whole: a title is never blank.
		{"(feat. Hidden)", "(feat. Hidden)"},
		// The key falls back to the whole title here (nothing is left once the tag goes too), the display doesn't.
		{"(feat. Hidden) (Remastered)", "(Remastered)"},
		{"", ""},
	} {
		if got := keys.TrackDisplay(tc.in); got != tc.want {
			t.Errorf("TrackDisplay(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
