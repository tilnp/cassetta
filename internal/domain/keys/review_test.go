package keys_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// Regression tests for the M2 branch review (docs/history/m2-domain-core.md, Review).

// A dash inside brackets is not a dashed tail.
func TestDashInsideBrackets(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song (Live - 2011) Remastered", key: "song (live - 2011) remastered"},
		{in: "Song (Live - 2011) - Remastered", key: "song (live - 2011)"},
		{in: "Song [A - B] x", key: "song [a - b] x"},
	})
	checkRelease(t, map[string]string{
		"Album (Vol - Deluxe) Edition":  "album (vol - deluxe) edition",
		"Song (Live - 2011) Remastered": "song (live - 2011) remastered",
		"Album (Vol - 2) - Deluxe":      "album (vol - 2)",
	})
}

// A removed bracketed feat. part leaves a space, so the words around it stay apart.
func TestFeatRemovalKeepsWordsApart(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song(feat. X)Remix", key: "song remix", feats: []string{"X"}},
		{in: "Song (feat. X)Remix", key: "song remix", feats: []string{"X"}},
		{in: "A[ft. X]B", key: "a b", feats: []string{"X"}},
	})
}

// A dash before a stripped bracket tag goes with it.
func TestDashBeforeBracketTag(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song - (Remastered)", key: "song"},
		{in: "Song – [Bonus Track]", key: "song"},
		{in: "Song - (Live)", key: "song (live)"},
		{in: "Song - Radio Edit - (Remastered 2011)", key: "song (radio edit)"},
	})
	checkRelease(t, map[string]string{
		"Album - (Deluxe Edition)": "album",
		"Album — [EP]":             "album",
		"- (Deluxe)":               "- (deluxe)",
	})
}

// Feat. parts come back in title order, bracketed or not.
func TestFeatsInTitleOrder(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song feat. A (feat. B)", key: "song", feats: []string{"A", "B"}},
		{in: "Song feat. A - Remix (feat. B) feat. C", key: "song (remix)", feats: []string{"A", "B", "C"}},
		{in: "Song (feat. B) feat. A", key: "song", feats: []string{"B", "A"}},
	})
}

// Commas, colons and semicolons separate a group's words (key version 1).
func TestGroupWordSeparators(t *testing.T) {
	checkRelease(t, map[string]string{
		"Album (Deluxe;Remastered)": "album",
		"Album (Deluxe,Remastered)": "album",
		"Album (Deluxe:Remastered)": "album",
		"Album (Deluxe/Remastered)": "album (deluxe/remastered)",
	})
}

// An unbracketed feat. part stops where a bracketed one starts (M2 re-review).
func TestInlineFeatStopsAtBracketedFeat(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song feat. X (feat. Y) Z", key: "song z", feats: []string{"X", "Y"}},
		{in: "Song feat. X [ft. Y]", key: "song", feats: []string{"X", "Y"}},
		{in: "Song feat. A feat. B", key: "song", feats: []string{"A", "B"}}, // nested parts are named apart (A5 review)
	})
}

// A dash left by a stripped feat. part goes too (M2 re-review).
func TestDashLeftByFeat(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song - (feat. X)", key: "song", feats: []string{"X"}},
		{in: "Song - feat. X", key: "song", feats: []string{"X"}},
		{in: "Song - (feat. X) - Remix", key: "song (remix)", feats: []string{"X"}},
		{in: "Song – [ft. X] – Remix", key: "song (remix)", feats: []string{"X"}},
		{in: "Song - Remix", key: "song (remix)"},
		{in: "Song - Live (feat. X)", key: "song (live)", feats: []string{"X"}},
	})
}

// Only a dash next to a removed feat. part goes; other dashes keep the title's own key (M2 re-review pass 2).
func TestOnlyAdjacentDashGoes(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "- Song (feat. X)", key: "- song", feats: []string{"X"}},
		{in: "Song - - Remix (feat. X)", key: "song - (remix)", feats: []string{"X"}},
		{in: "(feat. X) - Song", key: "song", feats: []string{"X"}},
		{in: "Song - (feat. X) - (feat. Y)", key: "song", feats: []string{"X", "Y"}},
		{in: "Song - (feat. X)(feat. Y)", key: "song", feats: []string{"X", "Y"}},
	})
}

// The feat. forms the parser missed (iteration 1 review, area A5): each is stripped from the key, credited, and
// dropped from a guest's title (ADR-0010 amendment of 2026-12-20, every feat. fix in the shared parser).
var featForms = []struct {
	in, key string
	feats   []string
	shown   string // WithoutFeats
}{
	// A space after the opening bracket (and before the closing one).
	{"Song ( feat. X )", "song", []string{"X"}, "Song"},
	{"Song [ ft. X]", "song", []string{"X"}, "Song"},
	{"Song (  featuring X  ) (Live)", "song (live)", []string{"X"}, "Song (Live)"},
	// No space after "feat." (after "ft." and "featuring" one is still needed: "Ft.Worth", "Featuringly").
	{"Song feat.X", "song", []string{"X"}, "Song"},
	{"Song (feat.X)", "song", []string{"X"}, "Song"},
	{"Song [Feat.X & Y] - Remix", "song (remix)", []string{"X & Y"}, "Song - Remix"},
	{"feat.X", "feat.x", nil, ""}, // leading: display only (question 32)
	{"Live at Ft.Worth", "live at ft.worth", nil, "Live at Ft.Worth"},
	{"Song (ft.X)", "song (ft.x)", nil, "Song (ft.X)"},
	{"Song featuring.X", "song featuring.x", nil, "Song featuring.X"},
	// A part right after a removed one: an unbracketed part may follow a closing bracket, not only a space.
	{"Song (feat. A)feat. X", "song", []string{"A", "X"}, "Song"},
	{"Song [ft. A]ft. X - Remix", "song (remix)", []string{"A", "X"}, "Song - Remix"},
	{"Song (Live)featuring X", "song (live)", []string{"X"}, "Song (Live)"},
	{"Songfeat. X", "songfeat. x", nil, "Songfeat. X"}, // a letter before it: a word, not a part
	// Fullwidth brackets are brackets to the parser (only to it: "（Live）" isn't a tag group).
	{"Song （feat. X）", "song", []string{"X"}, "Song"},
	{"Song［ft. X］ - Remix", "song (remix)", []string{"X"}, "Song - Remix"},
	{"Song （feat. A）feat. X", "song", []string{"A", "X"}, "Song"},
	{"Song （Live）", "song （live）", nil, "Song （Live）"},
	{"（feat. X） - Song", "song", []string{"X"}, "Song"},
	// So are the CJK lenticular and tortoise-shell brackets (owner decision 2026-12-22), nesting with the others; the
	// corner brackets 「」 and 『』 are quotes, not brackets.
	{"Song 【feat. X】", "song", []string{"X"}, "Song"},
	{"Song〔ft. X〕 - Remix", "song (remix)", []string{"X"}, "Song - Remix"},
	{"Song 【feat. A】feat. X", "song", []string{"A", "X"}, "Song"},
	{"Song 〔feat. A〕 〔feat. X", "song", []string{"A", "X"}, "Song"},
	{"Song feat.【X】", "song", []string{"X"}, "Song"},
	{"Song feat. 〔X & Y〕 Remix", "song remix", []string{"X & Y"}, "Song Remix"},
	{"Song (Remix 〔feat. X〕)", "song (remix)", []string{"X"}, "Song (Remix)"},
	{"Song 【Mix ［feat. X］ Edit】", "song 【mix edit】", []string{"X"}, "Song 【Mix Edit】"},
	{"Song 【Mix ft. X】 (Live)", "song 【mix】 (live)", []string{"X"}, "Song 【Mix】 (Live)"},
	{"【feat. X】 - 〔feat. Y〕 - Song", "song", []string{"X", "Y"}, "Song"},
	{"Song 【Live】", "song 【live】", nil, "Song 【Live】"},
	{"Song 「feat. X」", "song 「feat. x」", nil, "Song 「feat. X」"},
	{"Song 『feat. X』", "song 『feat. x』", nil, "Song 『feat. X』"},
	// An unclosed bracket that opens a feat. part runs to the end of the title.
	{"Song (feat. X", "song", []string{"X"}, "Song"},
	{"Song [ft. X - Remix", "song", []string{"X - Remix"}, "Song"},
	{"Song (Live) (feat. X", "song (live)", []string{"X"}, "Song (Live)"},
	{"Song （feat. X", "song", []string{"X"}, "Song"},
	{"Song (feat. X (Y)", "song", []string{"X (Y)"}, "Song"},
	{"Song (Mix", "song (mix", nil, "Song (Mix"},
	{"(feat. X", "(feat. x", nil, ""}, // nothing else: the key falls back, a guest sees "Untitled track"
	// A nested or later part: inside another group, or after other words in its group. What is left of the group
	// stays, without the spaces the part leaves.
	{"Song (Remix feat. X)", "song (remix)", []string{"X"}, "Song (Remix)"},
	{"Song (Mix (feat. X))", "song (mix)", []string{"X"}, "Song (Mix)"},
	{"Song [Club Mix ft. X] (Live)", "song (club mix) (live)", []string{"X"}, "Song [Club Mix] (Live)"},
	{"Song (Remix feat. X) Extra", "song (remix) extra", []string{"X"}, "Song (Remix) Extra"},
	{"Song (A feat. X - B)", "song (a - b)", []string{"X"}, "Song (A - B)"},
	{"Song (Mix (feat. X) Edit)", "song (mix edit)", []string{"X"}, "Song (Mix Edit)"},
	{"Song (Mix (feat. X)", "song (mix", []string{"X"}, "Song (Mix"},
	{"Song (Remix （feat. X）)", "song (remix)", []string{"X"}, "Song (Remix)"},
	{"Song feat. X) Y", "song) y", []string{"X"}, "Song) Y"}, // a closing bracket ends an unbracketed part
	// A bracketed name: the part takes the group, and a name that is one whole group loses its brackets.
	{"Song feat. (X)", "song", []string{"X"}, "Song"},
	{"Song feat. [X & Y] - Remix", "song (remix)", []string{"X & Y"}, "Song - Remix"},
	{"Song feat. (X) Remix", "song remix", []string{"X"}, "Song Remix"},
	{"Song feat. (X", "song", []string{"X"}, "Song"},
	{"Song feat.（X）", "song", []string{"X"}, "Song"},
	{"Song (feat. (X))", "song", []string{"X"}, "Song"},
	{"Song (feat. [X] )", "song", []string{"X"}, "Song"},
	{"Song (feat. (X) & Y)", "song", []string{"(X) & Y"}, "Song"}, // not one whole group: kept as written
	{"Song feat. ()", "song feat. ()", nil, "Song feat. ()"},      // nobody named
	{"feat. (X) - Song", "feat. (x) (song)", nil, "Song"},         // leading: display only (question 32)
}

func TestFeatForms(t *testing.T) {
	for _, f := range featForms {
		checkTrack(t, []trackCase{{in: f.in, key: f.key, feats: f.feats}})
		if got := keys.WithoutFeats(f.in); got != f.shown {
			t.Errorf("WithoutFeats(%q) = %q, want %q", f.in, got, f.shown)
		}
	}
}

// The dash after each leading feat. part goes with it, not only the first one's (A5 review; ADR-0010 amendment of
// 2026-12-20): a part that only removed text precedes is leading. A dash that is the title's own stays.
func TestDashesAfterLeadingFeats(t *testing.T) {
	cases := []struct{ in, key, shown string }{
		{"(feat. X) - (feat. Y) - Song", "song", "Song"},
		{"(feat. X) - (feat. Y) - (feat. Z) - Song", "song", "Song"},
		{"(feat. X) - (feat. Y) - Song - Remix", "song (remix)", "Song - Remix"},
		{"(feat. X)(feat. Y) - Song", "song", "Song"},
		{"(feat. X) - Song - (feat. Y)", "song", "Song"},
		{"(feat. X) - Song - Remix (feat. Y)", "song (remix)", "Song - Remix"},
		{"(feat. X) - - Song", "- song", "- Song"}, // the second dash is the title's own
	}
	for _, c := range cases {
		checkTrack(t, []trackCase{{in: c.in, key: c.key, feats: keys.Track(c.in).Feats}})
		if got := keys.WithoutFeats(c.in); got != c.shown {
			t.Errorf("WithoutFeats(%q) = %q, want %q", c.in, got, c.shown)
		}
	}
	// Every dash the fold maps to "-" (ADR-0010 amendment of 2026-12-06), spaced.
	for _, d := range []string{"-", "\u2010", "\u2011", "\u2012", "\u2013", "\u2014", "\u2015", "\u2212", "\ufe58", "\ufe63", "\uff0d"} {
		in := "(feat. X) " + d + " (feat. Y) " + d + " Song"
		checkTrack(t, []trackCase{{in: in, key: "song", feats: []string{"X", "Y"}}})
		if got := keys.WithoutFeats(in); got != "Song" {
			t.Errorf("WithoutFeats(%q) = %q, want %q", in, got, "Song")
		}
	}
}

// A separator that a removed part leaves at the end of a bracket goes with it: a spaced dash, a comma or a spaced slash
// (#106; ADR-0010 amendment of 2026-12-24).
func TestSeparatorLeftAtABracketsEnd(t *testing.T) {
	x := []string{"X"}
	cases := []struct {
		in, key string
		feats   []string
		shown   string
	}{
		{"Song (Remix - feat. X)", "song (remix)", x, "Song (Remix)"},
		{"Song (Remix \u2013 feat. X)", "song (remix)", x, "Song (Remix)"},
		{"Song (Remix \u2212 feat. X)", "song (remix)", x, "Song (Remix)"}, // a dash only the fold knows
		{"Song [Live - ft. X]", "song (live)", x, "Song [Live]"},
		{"Song (Remix, feat. X)", "song (remix)", x, "Song (Remix)"},
		{"Song (Remix / feat. X)", "song (remix)", x, "Song (Remix)"},
		{"Song (Remix - (feat. X))", "song (remix)", x, "Song (Remix)"},
		{"Song (Remix, [feat. X])", "song (remix)", x, "Song (Remix)"},
		{"Song (Remix - (feat. X) (feat. Y))", "song (remix)", []string{"X", "Y"}, "Song (Remix)"},
		{"Song (Remix - feat. X) - Live", "song (remix) (live)", x, "Song (Remix) - Live"},
		{"Song\uff08Remix - feat. X\uff09", "song\uff08remix\uff09", x, "Song\uff08Remix\uff09"},
		// Only the separator next to the part; the others are the title's own.
		{"Song (A - B - feat. X)", "song (a - b)", x, "Song (A - B)"},
		{"Song (A, B, feat. X)", "song (a, b)", x, "Song (A, B)"},
		{"Song (A - B feat. X)", "song (a - b)", x, "Song (A - B)"},
		// Not a separator on its own: a dash or slash that belongs to a word.
		{"Song (Remix- feat. X)", "song (remix-)", x, "Song (Remix-)"},
		{"Song (Remix/ feat. X)", "song (remix/)", x, "Song (Remix/)"},
		// A closing bracket that closes nothing; the comma or slash is the whole title, not a separator.
		{"/ feat. X)", "/)", x, "/)"},
		{", feat. X)", ",)", x, ",)"},
		// Text after the part keeps the separator.
		{"Song (Remix, (feat. X) Live)", "song (remix, live)", x, "Song (Remix, Live)"},
	}
	for _, c := range cases {
		checkTrack(t, []trackCase{{in: c.in, key: c.key, feats: c.feats}})
		if got := keys.WithoutFeats(c.in); got != c.shown {
			t.Errorf("WithoutFeats(%q) = %q, want %q", c.in, got, c.shown)
		}
	}
	for _, in := range []string{"Alpha (Band - feat. Hush)", "Alpha (Band, feat. Hush)"} {
		if rest, feats, _ := keys.NameFeats(in); rest != "Alpha (Band)" || !slices.Equal(feats, []string{"Hush"}) {
			t.Errorf("NameFeats(%q) = %q, %q; want Alpha (Band), [Hush]", in, rest, feats)
		}
	}
}

// Outside brackets a comma or a spaced slash right before a removed part goes too, when the title ends there or only its
// tails follow (#106; ADR-0010 amendment of 2026-12-24). Punctuation that isn't next to the part is the title's own.
func TestCommaOrSlashBeforeAFeat(t *testing.T) {
	x := []string{"X"}
	cases := []struct {
		in, key string
		feats   []string
		shown   string
	}{
		{"Song, feat. X", "song", x, "Song"},
		{"Song / feat. X", "song", x, "Song"},
		{"Song, (feat. X)", "song", x, "Song"},
		{"Song / [ft. X]", "song", x, "Song"},
		{"Song , feat. X", "song", x, "Song"},
		{"Song, (feat. X) (feat. Y)", "song", []string{"X", "Y"}, "Song"},
		// Before the title's tails.
		{"Song, feat. X (Live)", "song (live)", x, "Song (Live)"},
		{"Song / feat. X [Live]", "song (live)", x, "Song [Live]"},
		{"Song, feat. X - Live", "song (live)", x, "Song - Live"},
		{"Song / (feat. X) - Live", "song (live)", x, "Song - Live"},
		// The title's own punctuation.
		{"Hello, Goodbye", "hello, goodbye", nil, "Hello, Goodbye"},
		{"Hello, Goodbye (feat. X)", "hello, goodbye", x, "Hello, Goodbye"},
		{"Hello, Goodbye, feat. X", "hello, goodbye", x, "Hello, Goodbye"},
		{"Black / White feat. X", "black / white", x, "Black / White"},
		{"Black / White / feat. X", "black / white", x, "Black / White"},
		{"Black/White, feat. X", "black/white", x, "Black/White"},
		{"Hello, (feat. X) Goodbye", "hello, goodbye", x, "Hello, Goodbye"},
		{"Black / (feat. X) White", "black / white", x, "Black / White"},
		{"(feat. X) Hello, Goodbye", "hello, goodbye", x, "Hello, Goodbye"},
		{"Song,", "song,", nil, "Song,"},
		{"Song/ feat. X", "song/", x, "Song/"},
		{"Hello, Goodbye (A, B feat. X)", "hello, goodbye (a, b)", x, "Hello, Goodbye (A, B)"},
		// The comma or slash is all there is of the title.
		{"/ feat. X", "/", x, "/"},
		{", (feat. X)", ",", x, ","},
	}
	for _, c := range cases {
		checkTrack(t, []trackCase{{in: c.in, key: c.key, feats: c.feats}})
		if got := keys.WithoutFeats(c.in); got != c.shown {
			t.Errorf("WithoutFeats(%q) = %q, want %q", c.in, got, c.shown)
		}
	}
	for in, want := range map[string]string{
		"Alpha, feat. Hush": "Alpha", "Alpha / feat. Hush": "Alpha", "Alpha, Beta, feat. Hush": "Alpha, Beta",
	} {
		if rest, feats, _ := keys.NameFeats(in); rest != want || !slices.Equal(feats, []string{"Hush"}) {
			t.Errorf("NameFeats(%q) = %q, %q; want %q, [Hush]", in, rest, feats, want)
		}
	}
}

// A part takes one separator, never two, and a comma that is all its bracket holds stays, as a slash or a dash does (the
// re-review of #126).
func TestAPartTakesOneSeparator(t *testing.T) {
	x := []string{"X"}
	for _, c := range []struct {
		in, key string
		feats   []string
		shown   string
	}{
		{"-, feat. X", "-", x, "-"},
		{"- / (feat. X)", "-", x, "-"},
		{"Song -, feat. X", "song -", x, "Song -"},
		{"Song (A -, feat. X)", "song (a -)", x, "Song (A -)"},
		{"Song -, (feat. X) (feat. Y)", "song -", []string{"X", "Y"}, "Song -"},
		{"Song - (feat. X), (feat. Y)", "song", []string{"X", "Y"}, "Song"}, // one each
		{"Song (, feat. X)", "song (,)", x, "Song (,)"},
		{"Song (/ feat. X)", "song (/)", x, "Song (/)"},
		{"Song (- feat. X)", "song (-)", x, "Song (-)"},
	} {
		checkTrack(t, []trackCase{{in: c.in, key: c.key, feats: c.feats}})
		if got := keys.WithoutFeats(c.in); got != c.shown {
			t.Errorf("WithoutFeats(%q) = %q, want %q", c.in, got, c.shown)
		}
	}
	for _, in := range []string{"-, feat. Hush", "- / feat. Hush", "-, (feat. Hush)"} {
		if rest, feats, _ := keys.NameFeats(in); rest != "-" || !slices.Equal(feats, []string{"Hush"}) {
			t.Errorf("NameFeats(%q) = %q, %q; want -, [Hush]", in, rest, feats)
		}
	}
}

// Several parts, and what counts as a title's tails (the review of #126).
func TestCommaOrSlashBeforeSeveralFeats(t *testing.T) {
	xy := []string{"X", "Y"}
	cases := []struct {
		in, key string
		feats   []string
		shown   string
	}{
		// Each part takes the separator before it, so none is left, whatever they are.
		{"Song, (feat. X), (feat. Y)", "song", xy, "Song"},
		{"Song / (feat. X) / (feat. Y)", "song", xy, "Song"},
		{"Song - (feat. X), (feat. Y)", "song", xy, "Song"},
		{"Song, (feat. X) - (feat. Y)", "song", xy, "Song"},
		{"Song (Remix, (feat. X), (feat. Y))", "song (remix)", xy, "Song (Remix)"},
		{"Song (Remix - (feat. X), (feat. Y))", "song (remix)", xy, "Song (Remix)"},
		{"Song, (feat. X), (feat. Y) (Live)", "song (live)", xy, "Song (Live)"},
		{"Hello, Goodbye, (feat. X), (feat. Y)", "hello, goodbye", xy, "Hello, Goodbye"},
		// Several tails are tails.
		{"Song, feat. X (Live) [Edit] - Mix", "song (live) (edit) (mix)", []string{"X"}, "Song (Live) [Edit] - Mix"},
		{"Song, (feat. X) (Live) (feat. Y)", "song (live)", xy, "Song (Live)"},
		// Text after a bracket: it is no tail, and the title keeps its comma or slash.
		{"Hello, (feat. X) (Goodbye) Friend", "hello, (goodbye) friend", []string{"X"}, "Hello, (Goodbye) Friend"},
		{"Black / (feat. X) [White] Album", "black / [white] album", []string{"X"}, "Black / [White] Album"},
		{"Song (A, (feat. X) (B) C)", "song (a, (b) c)", []string{"X"}, "Song (A, (B) C)"},
	}
	for _, c := range cases {
		checkTrack(t, []trackCase{{in: c.in, key: c.key, feats: c.feats}})
		if got := keys.WithoutFeats(c.in); got != c.shown {
			t.Errorf("WithoutFeats(%q) = %q, want %q", c.in, got, c.shown)
		}
	}
	// An artist name has no tails: a comma or slash before more of the name separates artists (ADR-0008).
	for in, want := range map[string]string{
		"Alpha, (feat. Hush) [Beta]":        "Alpha, [Beta]",
		"Alpha, (feat. Hush) (Beta), Gamma": "Alpha, (Beta), Gamma",
		"Alpha / (feat. Hush) - Beta":       "Alpha / - Beta",
		"Alpha, (feat. Hush) (feat. Hush)":  "Alpha",
		"Alpha, (feat. Hush), (feat. Hush)": "Alpha",
	} {
		if rest, _, _ := keys.NameFeats(in); rest != want {
			t.Errorf("NameFeats(%q) = %q, want %q", in, rest, want)
		}
	}
}

// A part inside another part is read too, at any depth, so no credited name holds a featured artist (pattern search
// of the A5 review): each part names the text it holds outside its own parts.
func TestNestedFeatParts(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song (feat. A (feat. B))", key: "song", feats: []string{"A", "B"}},
		{in: "Song (feat. A (feat. B (feat. Hush)))", key: "song", feats: []string{"A", "B", "Hush"}},
		{in: "Song feat. A feat. B", key: "song", feats: []string{"A", "B"}},
		{in: "Song (feat. A [Remix feat. B] & C)", key: "song", feats: []string{"A [Remix] & C", "B"}},
		{in: "Song (feat. X (Y))", key: "song", feats: []string{"X (Y)"}}, // "(Y)" is no part: it stays in the name
		{in: "Song (feat. (feat. X))", key: "song", feats: []string{"X"}},
	})
	for _, tc := range []struct {
		in, rest string
		feats    []string
	}{
		{"Alpha (feat. Beta (feat. Hush))", "Alpha", []string{"Beta", "Hush"}},
		{"Alpha feat. Beta (feat. Hush)", "Alpha", []string{"Beta", "Hush"}},
	} {
		rest, feats, _ := keys.NameFeats(tc.in)
		if rest != tc.rest || !slices.Equal(feats, tc.feats) {
			t.Errorf("NameFeats(%q) = %q, %q; want %q, %q", tc.in, rest, feats, tc.rest, tc.feats)
		}
	}
}

// TestBracketedNameAfterAnotherPart: "feat. (X)" right after another unbracketed part takes its group, and the part
// it follows ends with it, so X is credited, cut from the title and never left in another's name (A5 re-review:
// the inner part ran past the outer one's end at the bracket and was dropped, leaving "(X)" in a guest's title).
func TestBracketedNameAfterAnotherPart(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song feat. A feat. (X)", key: "song", feats: []string{"A", "X"}},
		{in: "Song feat. A ft. [X] (Live)", key: "song (live)", feats: []string{"A", "X"}},
		{in: "Song (Remix feat. A feat. (X))", key: "song (remix)", feats: []string{"A", "X"}},
		{in: "Song feat. A feat. B feat. (X)", key: "song", feats: []string{"A", "B", "X"}},
	})
	for _, tc := range []struct{ in, want string }{
		{"Song feat. A feat. (X)", "Song"},
		{"Song (Remix feat. A feat. (X))", "Song (Remix)"},
		{"feat. A feat. (X)", ""}, // a leading part: nothing left
		{"Featuring A, feat. [X] - Song", "Song"},
	} {
		if got := keys.WithoutFeats(tc.in); got != tc.want {
			t.Errorf("WithoutFeats(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if rest, feats, _ := keys.NameFeats("Alpha feat. Beta feat. (Hush)"); rest != "Alpha" || !slices.Equal(feats, []string{"Beta", "Hush"}) {
		t.Errorf("NameFeats = %q, %q; want Alpha, [Beta Hush]", rest, feats)
	}
}

// TestRepeatedFeatWord: a feat. word that starts a part's name is a part of its own, so its name is credited, not
// "feat. X" (A5 re-review: guests saw an artist "feat. Hidden" with Hidden hidden). The space before it ends the
// word before it, which the duplicate check took for the same word; and " ft. " took its following space, so the
// next " ft. " never matched.
func TestRepeatedFeatWord(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song (feat. feat. Hidden)", key: "song", feats: []string{"Hidden"}},
		{in: "Song (feat. ft. Hidden)", key: "song", feats: []string{"Hidden"}},
		{in: "Song (featuring feat. Hidden)", key: "song", feats: []string{"Hidden"}},
		{in: "Song feat. feat. Hidden", key: "song", feats: []string{"Hidden"}},
		{in: "Song ft. ft. Hidden", key: "song", feats: []string{"Hidden"}},
		{in: "Song featuring featuring Hidden", key: "song", feats: []string{"Hidden"}},
		{in: "Song feat. feat. (Hidden)", key: "song", feats: []string{"Hidden"}},
		// "feat." runs into the name, so the word after it starts a part too (second re-review).
		{in: "Song (feat.feat.Hidden)", key: "song", feats: []string{"Hidden"}},
		{in: "Song feat.feat.Hidden", key: "song", feats: []string{"Hidden"}},
		{in: "Song feat.feat.feat.Hidden", key: "song", feats: []string{"Hidden"}},
		{in: "Song (feat.ft. Hidden)", key: "song", feats: []string{"Hidden"}},
		{in: "Song (feat.featuring Hidden)", key: "song", feats: []string{"Hidden"}},
		{in: "Song (feat.ft.Worth)", key: "song", feats: []string{"ft.Worth"}}, // "ft." needs its space
		// Still one word, one part.
		{in: "Song ( feat. Hidden )", key: "song", feats: []string{"Hidden"}},
		{in: "Song ft.Worth", key: "song ft.worth"},
	})
	for _, in := range []string{"Song (feat. feat. Hidden)", "Song ft. ft. Hidden", "Song featuring featuring Hidden"} {
		if got := keys.WithoutFeats(in); got != "Song" {
			t.Errorf("WithoutFeats(%q) = %q, want Song", in, got)
		}
	}
	for _, in := range []string{"feat. feat. Hidden", "  feat. Hidden", "featuring ft. Hidden", "feat.feat.Hidden"} {
		if got := keys.WithoutFeats(in); got != "" {
			t.Errorf("WithoutFeats(%q) = %q, want nothing", in, got)
		}
	}
	for _, in := range []string{"Alpha feat. feat. Hush", "Alpha feat.feat.Hush", "Alpha (feat.feat.Hush)"} {
		if rest, feats, _ := keys.NameFeats(in); rest != "Alpha" || !slices.Equal(feats, []string{"Hush"}) {
			t.Errorf("NameFeats(%q) = %q, %q; want Alpha, [Hush]", in, rest, feats)
		}
	}
}

// TestUnbracketedPartInsideABracketedOne: inside a bracketed part all is names, so an unbracketed part there runs to
// the end of its group, as in an artist name, not to a title's tail; the tail stays with its name (third re-review:
// "(feat. Hidden ft. Other (Live))" credited an artist "Hidden (Live)", main Hidden and "Other (Live)").
func TestUnbracketedPartInsideABracketedOne(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Song (feat. Hidden ft. Other (Live))", key: "song", feats: []string{"Hidden", "Other (Live)"}},
		{in: "Song (feat. Hidden ft. Other - Remix)", key: "song", feats: []string{"Hidden", "Other - Remix"}},
		{in: "Song (feat. Hidden ft. Other (Live", key: "song", feats: []string{"Hidden", "Other (Live"}},
		{in: "Song [feat. Hidden featuring Other [Live]] (Remix)", key: "song (remix)", feats: []string{"Hidden", "Other [Live]"}},
		// A group a part takes as its name holds names too (fourth re-review).
		{in: "Song feat. (Hidden ft. Other (Live))", key: "song", feats: []string{"Hidden", "Other (Live)"}},
		{in: "Song feat. (Hidden ft. Other - Remix)", key: "song", feats: []string{"Hidden", "Other - Remix"}},
		{in: "Song feat. [Hidden ft. Other [Live]] (Edit)", key: "song (edit)", feats: []string{"Hidden", "Other [Live]"}},
		{in: "Song feat. A feat. (Hidden ft. Other (Live))", key: "song", feats: []string{"A", "Hidden", "Other (Live)"}},
		// Outside a part a title keeps its tails.
		{in: "Song feat. Hidden ft. Other (Live)", key: "song (live)", feats: []string{"Hidden", "Other"}},
		{in: "Song (Remix feat. A (Live))", key: "song (remix (live))", feats: []string{"A"}},
	})
	if got := keys.WithoutFeats("Song (feat. Hidden ft. Other (Live)) - Edit"); got != "Song - Edit" {
		t.Errorf("WithoutFeats = %q, want Song - Edit", got)
	}
}
