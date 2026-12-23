package keys_test

import (
	"slices"
	"strings"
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
		{"Don’t Stop (feat\u200b. X)", "Don't Stop"},
		{"Don’t Stop (feat.\u200b X)", "Don’t Stop"}, // "feat." runs into the name: the raw title's part is found
		{"Song (feat.\u00a0X)", "Song"},
		// A dash variant the raw title's dash rule doesn't know is dropped with the part, in the cleaned form.
		{"Song \u2010 (feat. X)", "Song"},
		{"Song \u2212 feat. X", "Song"},
		// A title that is only feat. parts is left empty: the caller names it (a guest sees "Untitled track", Q31).
		{"(feat. Hidden)", ""},
		// For display only (Q32), a title that starts with an unbracketed "feat." or "featuring" part (any case) loses
		// it too: the key keeps it (ADR-0010: an unbracketed part follows a word), so it isn't credited. "ft." stays,
		// so "Ft. Lauderdale" is a title.
		{"feat. Hidden", ""},
		{"Feat. Hidden", ""},
		{"FEATURING Hidden", ""},
		{"featuring Hidden", ""},
		{"  feat. Hidden", ""},
		{"\u200bfeat. Hidden", ""},
		{"feat. A feat. B", ""},
		{"feat. Hidden - Song", "Song"},
		{"Featuring Hidden (Live)", "(Live)"},
		{"feat. Hidden (feat. Other)", ""},
		{"ft. Hidden", "ft. Hidden"},
		{"Ft. Lauderdale", "Ft. Lauderdale"},
		{"Ft. Lauderdale (feat. X)", "Ft. Lauderdale"},
		{"Featuring", "Featuring"}, // nobody named: no part
		{"feat.", "feat."},
		{"Feature Presentation", "Feature Presentation"},
		{"Featuringly", "Featuringly"},
		{"feat Hidden", "feat Hidden"}, // unbracketed, "feat" needs its dot, as inline (ADR-0010)
		// Question 44: an unbracketed "feat" without a dot is a word, never a part.
		{"A Feat of Strength", "A Feat of Strength"},
		{"Little Feat", "Little Feat"},
		{"Song feat Hidden", "Song feat Hidden"},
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

// NameFeats splits an artist name's feat. parts off by the title parser (ADR-0008 amendment of 2026-12-20).
func TestNameFeats(t *testing.T) {
	for _, tc := range []struct {
		in, rest string
		feats    []string
	}{
		{"Alpha", "Alpha", nil},
		{"Alpha (feat. Hush)", "Alpha", []string{"Hush"}},
		{"Alpha [ft. Hush & Bee]", "Alpha", []string{"Hush & Bee"}},
		{"Alpha feat. Hush", "Alpha", []string{"Hush"}},
		{"Don’t (feat. X)", "Don’t", []string{"X"}},       // the submitted spelling kept
		{"Alpha (feat\u200b. X)", "Alpha", []string{"X"}}, // a part the raw name hides: the cleaned result
		{"(feat. Hush)", "(feat. Hush)", nil},             // nothing left: whole
		{"feat. Hush", "feat. Hush", nil},                 // leading: no part
		{"Little Feat", "Little Feat", nil},               // question 44
		{"Alpha feat Hush", "Alpha feat Hush", nil},       // question 44: "feat" without a dot, unbracketed
	} {
		rest, feats, _ := keys.NameFeats(tc.in)
		if rest != tc.rest || !slices.Equal(feats, tc.feats) {
			t.Errorf("NameFeats(%q) = %q, %q; want %q, %q", tc.in, rest, feats, tc.rest, tc.feats)
		}
	}
}

// TestNameFeatsRunToTheNamesEnd: in an artist name an unbracketed part runs to the name's end or its group's, not
// to a title's tails (ADR-0008's " feat. " separator; A5 re-review).
func TestNameFeatsRunToTheNamesEnd(t *testing.T) {
	for _, tc := range []struct {
		in, rest string
		feats    []string
	}{
		{"Alpha ft. Hush (Live)", "Alpha", []string{"Hush (Live)"}},
		{"Alpha feat. Hush - Beta", "Alpha", []string{"Hush - Beta"}},
		{"Alpha feat. Hush (feat. Cee)", "Alpha", []string{"Hush", "Cee"}},
		{"Alpha (Beta feat. Hush) Cee", "Alpha (Beta) Cee", []string{"Hush"}},
		{"Alpha (Beta feat. Hush (UK)) Cee", "Alpha (Beta) Cee", []string{"Hush (UK)"}},
		{"Alpha (feat. Hush", "Alpha", []string{"Hush"}},
		// A part that names nobody before its group closes is no part (second re-review: it ran on past the bracket).
		{"Alpha (Beta feat.) Gamma", "Alpha (Beta feat.) Gamma", nil},
		{"Alpha (Beta feat.)", "Alpha (Beta feat.)", nil},
		{"Alpha (Beta feat. ) Gamma", "Alpha (Beta feat. ) Gamma", nil},
	} {
		rest, feats, _ := keys.NameFeats(tc.in)
		if rest != tc.rest || !slices.Equal(feats, tc.feats) {
			t.Errorf("NameFeats(%q) = %q, %q; want %q, %q", tc.in, rest, feats, tc.rest, tc.feats)
		}
	}
	// A title still stops at its tails.
	if k := keys.Track("Song feat. Hush (Live)"); k.Key != "song (live)" || !slices.Equal(k.Feats, []string{"Hush"}) {
		t.Errorf("Track = %+v, want song (live), [Hush]", k)
	}
}

// A title longer than 64 KiB, no real one, keeps its submitted spelling only without feat. parts: with them it is
// shown cleaned, parsed once, so its memory stays bounded (ADR-0018; A5 re-review pass 6). Up to it the spelling stays.
func TestWithoutFeatsHugeTitleCleaned(t *testing.T) {
	for _, tc := range []struct {
		n    int
		want string
	}{
		{64<<10 - len("Don’t  (feat. X)"), "Don’t"},
		{64<<10 - len("Don’t  (feat. X)") + 1, "Don't"},
	} {
		pad := strings.Repeat("a", tc.n)
		if got, want := keys.WithoutFeats(pad+" Don’t (feat. X)"), pad+" "+tc.want; got != want {
			t.Errorf("WithoutFeats of a %d-byte title ends %q, want %q", len(pad)+len(" Don’t (feat. X)"), got[len(pad):], want[len(pad):])
		}
	}
	if s := strings.Repeat("a", 1<<20) + " Don’t"; keys.WithoutFeats(s) != s {
		t.Error("WithoutFeats of a huge title without parts changed it, want it as is")
	}
}
