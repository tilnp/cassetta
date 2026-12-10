package keys_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// WithoutFeats is a title as a guest sees it: without the feat. parts the track key strips, so a title never names
// an artist the credit leaves out (ADR-0012 amendment). The submitted spelling stays where it can.
func TestWithoutFeats(t *testing.T) {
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
		// A dash variant the raw title's dash rule doesn't know is dropped with the part, in the cleaned form.
		{"Song \u2010 (feat. X)", "Song"},
		{"Song \u2212 feat. X", "Song"},
		// A title that is only feat. parts is left empty: the caller names it (a guest sees "Untitled track", Q31).
		{"(feat. Hidden)", ""},
		{"feat. Hidden", "feat. Hidden"}, // not a feat. part to the key: an unbracketed one follows a word (ADR-0010)
		{"(feat. A) [ft. B]", ""},
		{"(feat.\u200b Hidden)", ""},
		// The key falls back to the whole title here (nothing is left once the tag goes too), the display doesn't.
		{"(feat. Hidden) (Remastered)", "(Remastered)"},
		{"", ""},
	} {
		if got := keys.WithoutFeats(tc.in); got != tc.want {
			t.Errorf("WithoutFeats(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
