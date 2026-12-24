package credits_test

import (
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
)

func checkSplit(t *testing.T, r credits.Rules, cases map[string][]string) {
	t.Helper()
	for in, want := range cases {
		if got := r.Split(in); !slices.Equal(got, want) {
			t.Errorf("Split(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitSeparators(t *testing.T) {
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"A":                    {"A"},
		"A, B":                 {"A", "B"},
		"A • B":                {"A", "B"},
		"A•B":                  {"A", "B"},
		"A feat. B":            {"A", "B"},
		"A FEAT. B":            {"A", "B"},
		"A ft. B":              {"A", "B"},
		"A Ft. B":              {"A", "B"},
		"A featuring B":        {"A", "B"},
		"A Featuring B, C • D": {"A", "B", "C", "D"},
		"A, , B":               {"A", "B"},
		"A, A":                 {"A"},
		"A, a":                 {"A"},
		"  A  ,  B ":           {"A", "B"},
		"Bjo\u0308rk, Björk":   {"Bjo\u0308rk"},
		// Not separators.
		"Simon & Garfunkel": {"Simon & Garfunkel"},
		"A,B":               {"A,B"},
		"A feat B":          {"A feat B"},
		"A x B":             {"A x B"},
		// A string that splits to nothing stays one artist.
		", ":  {","},
		"•":   {"•"},
		" • ": {"•"},
	})
}

// TestSplitSeparatorWhiteSpace: a separator's space is any white space, and invisible characters inside a separator don't
// count, as in the identity fold; an invisible character alone is no space (ADR-0008, 2026-12-23).
func TestSplitSeparatorWhiteSpace(t *testing.T) {
	two := []string{"Alpha", "Beta"}
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Alpha,\u00a0Beta":                     two, // no-break space
		"Alpha,\u2009Beta":                     two, // thin space
		"Alpha,\u3000Beta":                     two, // ideographic space
		"Alpha,\tBeta":                         two,
		"Alpha,\u200b Beta":                    two, // zero-width space before the space
		"Alpha,\u200b\ufeff\u00a0Beta":         two,
		"Alpha\u00a0feat.\u00a0Beta":           two,
		"Alpha\u00a0FT.\u2009Beta":             two,
		"Alpha f\u00adeaturing\u200b Beta":     two, // soft hyphen
		"Alpha (feat. Beta\u00a0&\u00a0Gamma)": {"Alpha", "Beta", "Gamma"},
		"Tyler,\u00a0The Creator":              {"Tyler,\u00a0The Creator"},
		"Tyler,\u200b The Creator, Alpha":      {"Tyler,\u200b The Creator", "Alpha"},
		// No space at all.
		"Alpha,\u200bBeta": {"Alpha,\u200bBeta"},
		"Alpha,Beta":       {"Alpha,Beta"},
	})
	// Invisible characters in the admin's separator don't count either, and alone they are no separator.
	checkSplit(t, credits.Rules{Separators: []string{"\u200b,\u200b "}}, map[string][]string{"Alpha, Beta": two, "Alpha,\u200b Beta": two})
	checkSplit(t, credits.Rules{Separators: []string{"\u200b"}}, map[string][]string{"Alpha\u200bBeta": {"Alpha\u200bBeta"}})
	// A replacement character as a separator is one in the name, not a byte of another letter.
	checkSplit(t, credits.Rules{Separators: []string{"\ufffd"}}, map[string][]string{"Bj\u00f6rk": {"Bj\u00f6rk"}, "Alpha\ufffdBeta": two})
	// The admin's separator may hold a no-break space itself.
	checkSplit(t, credits.Rules{Separators: []string{",\u00a0"}}, map[string][]string{"Alpha, Beta": two})
}

// TestSplitInvisibleRunsBoundedWork: long runs of invisible characters inside what could be a separator are read a bounded
// number of times.
func TestSplitInvisibleRunsBoundedWork(t *testing.T) {
	run := strings.Repeat("\u200b", 200_000)
	for name, raw := range map[string]string{
		"one run":    "Alpha," + run + "Beta",
		"every gap":  "Alpha " + strings.Join(strings.Split("feat.", ""), run) + run + " Beta",
		"many short": strings.Repeat(" f\u200b\u200b\u200b,\u200b\u200b", 50_000),
	} {
		rules := credits.DefaultRules()
		rules.Separators = append(rules.Separators, "\u200b,") // as an admin may paste it
		done := make(chan []string, 1)
		go func() { done <- rules.Split(raw) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: Split did not finish within 10 s", name)
		}
	}
}

func TestSplitCustomSeparators(t *testing.T) {
	r := credits.Rules{Separators: []string{" & "}}
	checkSplit(t, r, map[string][]string{"A & B, C": {"A", "B, C"}})
	// The longest separator at a position wins.
	r = credits.Rules{Separators: []string{" f", " feat. "}}
	checkSplit(t, r, map[string][]string{"A feat. B": {"A", "B"}})
}

func TestSplitNeverSplit(t *testing.T) {
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Tyler, The Creator":                     {"Tyler, The Creator"},
		"Tyler, The Creator, Frank Ocean":        {"Tyler, The Creator", "Frank Ocean"},
		"Frank Ocean, Tyler, The Creator":        {"Frank Ocean", "Tyler, The Creator"},
		"Frank Ocean feat. tyler, the creator":   {"Frank Ocean", "tyler, the creator"},
		"TYLER,   THE CREATOR":                   {"TYLER,   THE CREATOR"},
		"Tyler, The Creatorz":                    {"Tyler", "The Creatorz"},
		"Earth, Wind & Fire, Tyler, The Creator": {"Earth, Wind & Fire", "Tyler, The Creator"},
		"Tyler, The Creator, Tyler, The Creator": {"Tyler, The Creator"},
	})
	r := credits.Rules{Separators: []string{", "}, NeverSplit: []string{"A, B", "A, B, C"}}
	// The longest never-split entry wins.
	checkSplit(t, r, map[string][]string{"A, B, C, D": {"A, B, C", "D"}, "A, B, D": {"A, B", "D"}})
}

// TestSplitBoundedWork: a huge artist string (an import line may hold 1 MiB) splits in roughly linear time; the
// never-split scan must not try every later part for every part.
func TestSplitBoundedWork(t *testing.T) {
	raw := strings.Repeat("A, ", 100_000/3)
	done := make(chan []string, 1)
	go func() { done <- credits.DefaultRules().Split(raw) }()
	select {
	case got := <-done:
		if len(got) != 1 || got[0] != "A" {
			t.Errorf("Split = %d names, want [A]", len(got))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Split of a 100 KB string did not finish within 10 s")
	}
}

// TestSplitIgnoresLBNames: names from LB's MusicBrainz list never keep a split whole; only the never-split list
// (an admin setting) does (owner decision, 2026-12-06).
func TestSplitIgnoresLBNames(t *testing.T) {
	r := credits.DefaultRules()
	dream := []credits.MBArtist{{CreditName: "Dream, Ivory", MBID: "d"}}
	if got, _ := r.Artists("Dream, Ivory", nil, dream); !slices.Equal(got, []credits.Artist{{Name: "Dream"}, {Name: "Ivory"}}) {
		t.Errorf("Artists = %v, want [Dream Ivory]", got)
	}
	c := r.Credit("X", nil, dream, []string{"Dream, Ivory"})
	if want := []credits.Artist{{Name: "X"}, {Name: "Dream"}, {Name: "Ivory"}}; !slices.Equal(c.Artists, want) {
		t.Errorf("title feat. part: Credit = %v, want %v", c.Artists, want)
	}
}

// TestNeverSplitSuggestions: an LB name of 2 to 8 parts that appears whole (as separator-delimited parts, by
// identity fold) in a string being split is recorded, in LB's spelling, as a never-split suggestion for the
// suggestions UI (iteration 3); names the never-split list already holds are not.
func TestNeverSplitSuggestions(t *testing.T) {
	r := credits.DefaultRules()
	withOverride := credits.DefaultRules()
	withOverride.Overrides = map[string][]string{"Dream, Ivory": {"Dream", "Ivory"}}
	mb := func(names ...string) []credits.MBArtist {
		out := make([]credits.MBArtist, len(names))
		for i, n := range names {
			out[i] = credits.MBArtist{CreditName: n}
		}
		return out
	}
	dream := mb("Dream, Ivory")
	cases := []struct {
		name  string
		rules credits.Rules
		raw   string
		names []string
		mb    []credits.MBArtist
		feats []string
		want  []string
	}{
		{"whole string", r, "Dream, Ivory", nil, dream, nil, []string{"Dream, Ivory"}},
		{"inside a longer string", r, "X, Dream, Ivory • Y", nil, dream, nil, []string{"Dream, Ivory"}},
		{"by identity fold, in LB's spelling", r, "DREAM,  IVORY", nil, dream, nil, []string{"Dream, Ivory"}},
		{"only whole parts", r, "Dream, Ivoryz", nil, dream, nil, nil},
		{"no LB list", r, "Dream, Ivory", nil, nil, nil, nil},
		{"the submitter's separate names", r, "Dream, Ivory", []string{"Dream", "Ivory"}, dream, nil, nil},
		{"a submitter's entry being split", r, "X", []string{"Dream, Ivory", "Y"}, dream, nil, []string{"Dream, Ivory"}},
		{"an override is not split", withOverride, "Dream, Ivory", nil, dream, nil, nil},
		{"already never-split", r, "Tyler, The Creator, X", nil, mb("Tyler, The Creator"), nil, nil},
		{"one-part LB names", r, "Klangkarussell, GIVVEN", nil, mb("Klangkarussell", "GIVVEN"), nil, nil},
		{"a title feat. part", r, "X", nil, dream, []string{"Dream, Ivory"}, []string{"Dream, Ivory"}},
		{"once", r, "Dream, Ivory • Dream, Ivory", nil, mb("Dream, Ivory", "dream, ivory"), []string{"Dream, Ivory"}, []string{"Dream, Ivory"}},
		{"overlapping names", r, "A, B, C", nil, mb("A, B", "B, C"), nil, []string{"A, B", "B, C"}},
		{"more than 8 parts", r, "a, b, c, d, e, f, g, h, i", nil, mb("a, b, c, d, e, f, g, h, i"), nil, nil},
		{"8 parts", r, "a, b, c, d, e, f, g, h", nil, mb("a, b, c, d, e, f, g, h"), nil, []string{"a, b, c, d, e, f, g, h"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.rules.Credit(c.raw, c.names, c.mb, c.feats).NeverSplitSuggestions; !slices.Equal(got, c.want) {
				t.Errorf("NeverSplitSuggestions = %q, want %q", got, c.want)
			}
		})
	}
	if got := r.SplitSuggestions("Dream, Ivory, X", dream); !slices.Equal(got, []string{"Dream, Ivory"}) {
		t.Errorf("SplitSuggestions = %q", got)
	}
	if got := withOverride.SplitSuggestions("Dream, Ivory", dream); got != nil {
		t.Errorf("SplitSuggestions with an override = %q, want none", got)
	}
}

// TestSplitLBNamesBoundedWork: a huge artist string with a huge LB list (both come from one import line) is split
// and scanned for suggestions in roughly linear time.
func TestSplitLBNamesBoundedWork(t *testing.T) {
	raw := strings.Repeat("A, ", 300_000/3)
	var mb []credits.MBArtist
	for i := range 20_000 {
		mb = append(mb, credits.MBArtist{CreditName: strings.Repeat("A, ", i%12) + "B"})
	}
	mb = append(mb, credits.MBArtist{CreditName: strings.TrimSuffix(raw, ", ")})
	done := make(chan credits.Credit, 1)
	go func() { done <- credits.DefaultRules().Credit(raw, nil, mb, []string{raw}) }()
	select {
	case got := <-done:
		if len(got.Artists) != 1 || got.Artists[0].Name != "A" || got.NeverSplitSuggestions != nil {
			t.Errorf("Credit = %d names, suggestions %d; want [A], none", len(got.Artists), len(got.NeverSplitSuggestions))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Credit of a 300 KB string with 20,000 LB names did not finish within 10 s")
	}
}

// TestDefaultNeverSplit: a fresh installation seeds the never-split list with three names (owner decision,
// 2026-12-06); the admin adds more.
func TestDefaultNeverSplit(t *testing.T) {
	want := []string{"Tyler, The Creator", "Earth, Wind & Fire", "Crosby, Stills, Nash & Young"}
	if got := credits.DefaultRules().NeverSplit; !slices.Equal(got, want) {
		t.Errorf("DefaultRules().NeverSplit = %q, want %q", got, want)
	}
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Crosby, Stills, Nash & Young": {"Crosby, Stills, Nash & Young"},
		"Blood, Sweat & Tears":         {"Blood", "Sweat & Tears"},
	})
}

// A feat. part in an artist name is split off by the parser titles use (ADR-0008 amendment of 2026-12-20, area A11):
// the rest's artists first, then the part's names, split like a title's feat. part (" & " too).
func TestSplitFeatParts(t *testing.T) {
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Alpha (feat. Hush)": {"Alpha", "Hush"},
		// A comma before a part still separates the artists around it (#106).
		"Alpha, (feat. Hush) [Beta]":        {"Alpha", "[Beta]", "Hush"},
		"Alpha, (feat. Hush) (Beta), Gamma": {"Alpha", "(Beta)", "Gamma", "Hush"},
		"Alpha, (feat. Hush) (The) Beta":    {"Alpha", "(The) Beta", "Hush"},
		"Alpha, feat. Hush":                 {"Alpha", "Hush"},
		"Alpha [feat. Hush]":                {"Alpha", "Hush"},
		"Alpha （feat. Hush）":                {"Alpha", "Hush"},
		"Alpha 【feat. Hush】":                {"Alpha", "Hush"}, // CJK brackets (owner decision 2026-12-22)
		"Alpha〔ft. Hush〕, Beta":             {"Alpha", "Beta", "Hush"},
		"Alpha ［feat. Hush］":                {"Alpha", "Hush"},
		"Alpha 「feat. Hush」":                {"Alpha 「feat. Hush」"}, // corner brackets are quotes
		"Alpha (feat. Hush & Bee)":          {"Alpha", "Hush", "Bee"},
		"Alpha (feat. Hush), Beta":          {"Alpha", "Beta", "Hush"},
		"Alpha feat.Hush":                   {"Alpha", "Hush"},
		"Alpha (feat. Alpha)":               {"Alpha"},
		"Tyler, The Creator (ft. Kali)":     {"Tyler, The Creator", "Kali"},
		"Alpha (with Hush)":                 {"Alpha (with Hush)"}, // "with" is never a feat. (ADR-0010)
		"(feat. Hush)":                      {"(feat. Hush)"},      // nothing left: the name stays whole
		"feat. Hush":                        {"feat. Hush"},        // a leading part isn't one (as in a key)
	})
	// Question 44: an unbracketed "feat" without a dot splits nothing ("Little Feat" is one artist).
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Little Feat":     {"Little Feat"},
		"Alpha feat Hush": {"Alpha feat Hush"},
	})
	// Only the parts' names are split by " & ": the rest's aren't.
	checkSplit(t, credits.DefaultRules(), map[string][]string{"Simon & Garfunkel (feat. X & Y)": {"Simon & Garfunkel", "X", "Y"}})
}

// An override still wins: it replaces splitting, feat. parts included.
func TestOverrideKeepsAFeatPart(t *testing.T) {
	r := credits.DefaultRules()
	r.Overrides = map[string][]string{"Alpha (feat. Hush)": {"Alpha (feat. Hush)"}}
	if got, src := r.Artists("Alpha (feat. Hush)", nil, nil); len(got) != 1 || got[0].Name != "Alpha (feat. Hush)" ||
		src != credits.SourceOverride {
		t.Errorf("Artists = %v (%v), want the override", got, src)
	}
}

// A part inside a part is split off too, at any depth: no credited name holds a featured artist's.
func TestSplitNestedFeatParts(t *testing.T) {
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Alpha (feat. Beta (feat. Hush))":   {"Alpha", "Beta", "Hush"},
		"Alpha (feat. Beta [ft. Hush & C])": {"Alpha", "Beta", "Hush", "C"},
		"Alpha feat. Beta feat. (Hush)":     {"Alpha", "Beta", "Hush"}, // a bracketed name after another part
	})
	r := credits.DefaultRules()
	if got := r.TitleFeats([]string{"A (feat. B (feat. Hush))"}); !slices.Equal(got, []string{"A", "B", "Hush"}) {
		t.Errorf("TitleFeats = %q, want [A B Hush]", got)
	}
}

// TestSplitSeparatorAtANameEdge: a feat. part's name is trimmed, and where a part was cut from it, so a separator at
// its edge has lost its outer space; it still separates (A5 re-review: "Hush," and "Hidden &" were artists of their
// own, shown to guests with Hush or Hidden hidden; main split them).
func TestSplitSeparatorAtANameEdge(t *testing.T) {
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Alpha feat. Hush, ":               {"Alpha", "Hush"},
		"Alpha, Beta feat. Hush, ":         {"Alpha", "Beta", "Hush"},
		"Alpha ft. Hush, ":                 {"Alpha", "Hush"},
		"Alpha featuring Hush, ":           {"Alpha", "Hush"},
		"Alpha feat. Hush feat. ":          {"Alpha", "Hush"},
		"Alpha feat. Hush ft. ":            {"Alpha", "Hush"},
		"Alpha (feat. Hush & (feat. Cee))": {"Alpha", "Hush", "Cee"},
		"Alpha (feat. (feat. Cee) & Hush)": {"Alpha", "Hush", "Cee"},
		// What is left once the parts are off ends where a separator lost its trailing space too.
		"Alpha (feat. Hush), Beta, ":      {"Alpha", "Beta", "Hush"},
		"Alpha (feat. Hush), Beta feat. ": {"Alpha", "Beta", "Hush"},
		"feat. Alpha (feat. Hush)":        {"feat. Alpha", "Hush"}, // a leading part is no part in a name
		// Nothing but a part: one artist, whatever the part holds.
		"(feat. Hush, Beta)": {"(feat. Hush, Beta)"},
		"( feat. Hush)":      {"( feat. Hush)"},
		"(\u00a0feat. Hush)": {"(\u00a0feat. Hush)"},
	})
	r := credits.DefaultRules()
	for title, want := range map[string][]string{
		"Song (feat. Hidden & (feat. Other))": {"Hidden", "Other"},
		"Song (feat. Hidden, (feat. Other))":  {"Hidden", "Other"},
		"Song (feat. (feat. Other) & Hidden)": {"Hidden", "Other"},
		"Song (feat. Hush, )":                 {"Hush"},
	} {
		if got := r.TitleFeats(keys.Track(title).Feats); !slices.Equal(got, want) {
			t.Errorf("TitleFeats of %q = %q, want %q", title, got, want)
		}
	}
}

// TestSplitUnbracketedPartInAName: in an artist name an unbracketed feat. part runs to the name's end, or to the end
// of the group it is in, as the " feat. " separator does (ADR-0008); a title's tails ("(Live)", " - Remix") aren't
// a name's. A5 re-review: the title grammar left "Alpha (Live)" as the primary artist.
func TestSplitUnbracketedPartInAName(t *testing.T) {
	checkSplit(t, credits.DefaultRules(), map[string][]string{
		"Alpha ft. Hush (Live)":        {"Alpha", "Hush (Live)"},
		"Alpha feat. Hush - Beta":      {"Alpha", "Hush - Beta"},
		"Alpha feat. Hush (feat. Cee)": {"Alpha", "Hush", "Cee"},
		"Alpha feat.Hush (UK)":         {"Alpha", "Hush (UK)"},
		"Alpha (Beta feat. Hush) Cee":  {"Alpha (Beta) Cee", "Hush"},
		"Alpha (Beta feat.) Gamma":     {"Alpha (Beta feat.) Gamma"},
	})
}

// TestCreditManyPartsBoundedWork: a title of many feat. parts, each named apart, with a long LB list still credits
// in bounded time; the LB names are read once per credit, not once per part or submitter entry (ADR-0018; A5
// re-review: 20,000 parts and 9,000 LB names took minutes while the import held the job lock).
func TestCreditManyPartsBoundedWork(t *testing.T) {
	parts := keys.Track("a" + strings.Repeat(" feat. b", 20_000)).Feats
	entries := make([]string, 20_000)
	for i := range entries {
		entries[i] = "b"
	}
	var mb []credits.MBArtist
	for i := range 9_000 {
		mb = append(mb, credits.MBArtist{CreditName: "a" + strings.Repeat("x", i%50) + ", b"})
	}
	done := make(chan credits.Credit, 2)
	go func() {
		r := credits.DefaultRules()
		done <- r.Credit("a", nil, mb, parts)
		done <- r.Credit("a", entries, mb, nil)
	}()
	for range 2 {
		select {
		case got := <-done:
			if len(got.Artists) == 0 {
				t.Errorf("Credit = %+v, want artists", got)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("Credit of 20,000 parts or entries with 9,000 LB names did not finish within 10 s")
		}
	}
}

// TestTitleFeatsManyPartsBoundedMemory: a 1 MiB title of 81,513 feat. parts is credited in bytes allocated a small
// multiple of it, under -race too (ADR-0018; A5 re-review pass 5: 792 MiB under -race, the leading-part regexp run
// for every part's name, its pooled machine dropped each time; main 70 MiB).
func TestTitleFeatsManyPartsBoundedMemory(t *testing.T) {
	const limit = 128 << 20
	var b strings.Builder
	b.WriteString("a")
	for i := 0; b.Len() < 1<<20-16; i++ {
		b.WriteString(" feat. b" + strconv.Itoa(i))
	}
	parts := keys.Track(b.String()).Feats
	r := credits.DefaultRules()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got := r.TitleFeats(parts)
	runtime.ReadMemStats(&after)
	if len(got) != len(parts) {
		t.Errorf("TitleFeats of %d parts = %d names, want one each", len(parts), len(got))
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > limit {
		t.Errorf("TitleFeats of %d parts allocates %d MiB, want at most %d MiB", len(parts), n>>20, limit>>20)
	}
}

// TestSplitHugeNameBoundedMemory: a 1 MiB artist name with feat. parts splits in bytes allocated a small multiple of
// it, as without them (ADR-0018; A5 re-review pass 5: 156 to 240 MiB, the name cleaned and folded four times and the
// never-split names folded again for every part; main 42 to 51 MiB; pass 6: distinct names folded and deduplicated
// twice, 104 MiB, main 62).
func TestSplitHugeNameBoundedMemory(t *testing.T) {
	const limit = 64 << 20
	var distinct strings.Builder
	for i := 0; distinct.Len() < 1<<20-16; i++ {
		distinct.WriteString("b" + strconv.Itoa(i) + ", ")
	}
	for name, s := range map[string]string{
		"distinct names and a part": distinct.String() + "(feat. x)",
		"words and a part":          strings.Repeat("a ", 1<<19-5) + "(feat. x)",
		"artists with parts":        strings.Repeat("a, b (feat. c) ", (1<<20)/15),
		"unbracketed parts":         "a" + strings.Repeat(" feat. b", 1<<17),
		"words without a part":      strings.Repeat("a ", 1<<19),
	} {
		r := credits.DefaultRules()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		r.Split(s)
		runtime.ReadMemStats(&after)
		if n := after.TotalAlloc - before.TotalAlloc; n > limit {
			t.Errorf("Split of %s allocates %d MiB, want at most %d MiB", name, n>>20, limit>>20)
		}
	}
}
