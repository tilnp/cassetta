package keys_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/quick"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

func TestFold(t *testing.T) {
	const (
		nfc = "Björk"       // ö as one code point
		nfd = "Bjo\u0308rk" // o + combining diaeresis
	)
	cases := []struct{ name, in, want string }{
		{"nfc", nfc, "björk"},
		{"nfd becomes nfc", nfd, "björk"},
		{"diacritics kept", "Bjork", "bjork"},
		{"trim", "  Song \t", "song"},
		{"tabs and newlines collapse", "A\tB\nC\r\nD", "a b c d"},
		{"repeated spaces collapse", "A    B", "a b"},
		{"unicode spaces collapse", "A  B", "a b"},
		{"empty", "", ""},
		{"only spaces", " \t\n ", ""},
		{"non-latin lower", "ΣΊΣΥΦΟΣ", "σίσυφοσ"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := keys.Fold(c.in); got != c.want {
				t.Errorf("Fold(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
	if keys.Fold(nfc) != keys.Fold(nfd) {
		t.Error("NFC and NFD spellings fold differently")
	}
	if keys.Fold(nfc) == keys.Fold("Bjork") {
		t.Error(`"Björk" and "Bjork" fold equal; diacritics must be kept`)
	}
}

func TestFoldIdempotent(t *testing.T) {
	f := func(s string) bool { return keys.Fold(keys.Fold(s)) == keys.Fold(s) }
	if err := quick.Check(f, &quick.Config{MaxCount: 5000}); err != nil {
		t.Error(err)
	}
	for _, s := range []string{"Bjo\u0308rk", "İstanbul", "ǅ", "ﬀ", "A\u0345Ι"} {
		if !f(s) {
			t.Errorf("Fold not idempotent for %q: %q → %q", s, keys.Fold(s), keys.Fold(keys.Fold(s)))
		}
	}
}

// TestFoldFinalSigma: all-caps and mixed-case Greek fold to one key (M2 re-review); lower-casing alone keeps ς.
func TestFoldFinalSigma(t *testing.T) {
	if a, b := keys.Fold("ΣΊΣΥΦΟΣ"), keys.Fold("Σίσυφος"); a != b {
		t.Errorf("Fold(ΣΊΣΥΦΟΣ) = %q, Fold(Σίσυφος) = %q; want equal", a, b)
	}
}

// TestFoldFormatChars: invisible format characters (Unicode category Cf) are dropped, so a title with a word joiner
// or zero-width space keys like the plain one (owner decision after the export key report, 2026-12-06). Escapes
// only: no source file holds a raw invisible character.
func TestFoldFormatChars(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"word joiners in front", "\u2060\u2060Butterflies", "butterflies"},
		{"zero-width space inside", "Butter\u200Bflies", "butterflies"},
		{"zero-width non-joiner and joiner", "A\u200C\u200DB", "ab"},
		{"byte order mark", "\uFEFFSong", "song"},
		{"soft hyphen", "Butter\u00ADflies", "butterflies"},
		{"bidi marks", "\u200ESong\u200F", "song"},
		{"between spaces", "A \u2060 B", "a b"},
		{"only format characters", "\u2060\u200B", ""},
		{"supplementary plane tag", "Song\U000E0001", "song"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := keys.Fold(c.in); got != c.want {
				t.Errorf("Fold(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// TestFoldDashVariants: every hyphen and dash variant keys as "-", so "G\u2010Eazy" from LB's mapping and "G-Eazy"
// from a scrobbler are one artist (owner decision, 2026-12-06). Escapes only.
func TestFoldDashVariants(t *testing.T) {
	for _, r := range []rune{'\u2010', '\u2011', '\u2012', '\u2013', '\u2014', '\u2015', '\u2212', '\uFE58', '\uFE63', '\uFF0D'} {
		if got := keys.Fold("A" + string(r) + "B"); got != "a-b" {
			t.Errorf("Fold(%q) = %q, want %q", "A"+string(r)+"B", got, "a-b")
		}
	}
	cases := []struct{ in, want string }{
		{"G\u2010Eazy", "g-eazy"},
		{"Anne\u2010Marie", "anne-marie"},
		{"Song \u2013 Live", "song - live"},
		// Not dashes, or not in the list: they stay.
		{"A~B", "a~b"},
		{"A_B", "a_b"},
		{"A\u2E3AB", "a\u2e3ab"},
		{"A\u2043B", "a\u2043b"},
	}
	for _, c := range cases {
		if got := keys.Fold(c.in); got != c.want {
			t.Errorf("Fold(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestFoldQuoteVariants: apostrophe variants key as "'" and double-quote variants as `"`, so "Rag\u2019n\u2019Bone
// Man" and "Rag'n'Bone Man" are one artist (owner decision, 2026-12-06). Escapes only.
func TestFoldQuoteVariants(t *testing.T) {
	for _, r := range []rune{'\u2019', '\u2018', '\u02BC', '\u2032', '`'} {
		if got := keys.Fold("A" + string(r) + "B"); got != "a'b" {
			t.Errorf("Fold(%q) = %q, want %q", "A"+string(r)+"B", got, "a'b")
		}
	}
	for _, r := range []rune{'\u201C', '\u201D', '\u201E', '\u2033'} {
		if got := keys.Fold("A" + string(r) + "B"); got != `a"b` {
			t.Errorf("Fold(%q) = %q, want %q", "A"+string(r)+"B", got, `a"b`)
		}
	}
	cases := []struct{ in, want string }{
		{"Rag\u2019n\u2019Bone Man", "rag'n'bone man"},
		{"Rag'n'Bone Man", "rag'n'bone man"},
		{"\u201CSong\u201D", `"song"`},
		// Not in the list: they stay.
		{"\u00ABSong\u00BB", "\u00absong\u00bb"},
		{"A\u00B4B", "a\u00b4b"},
	}
	for _, c := range cases {
		if got := keys.Fold(c.in); got != c.want {
			t.Errorf("Fold(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestFoldMapsAfterNFC: NFC turns U+1FEF (Greek varia) into the grave accent, which keys as "'"; mapping before NFC
// left it for a second fold, so Fold wasn't idempotent (found by TestFoldIdempotent).
func TestFoldMapsAfterNFC(t *testing.T) {
	if got := keys.Fold("A\u1FEFB"); got != "a'b" {
		t.Errorf("Fold(%q) = %q, want %q", "A\u1FEFB", got, "a'b")
	}
}

// TestFoldLongMarkRuns: x/text's NFC follows the Stream-Safe Text Format and inserts U+034F after 30 non-starters in a
// row, which no reordering crosses, so canonically equivalent spellings of a name with a longer run of combining marks
// keyed apart (open question 23, owner decision 2026-12-08). Each pair below is canonically equivalent and keys alike,
// through Fold, Track and Release; two marks of one combining class in another order are not equivalent and stay
// apart.
func TestFoldLongMarkRuns(t *testing.T) {
	acutes := func(n int) string { return strings.Repeat("\u0301", n) }
	for _, p := range [][2]string{
		{"Ta" + acutes(30) + "\u0323", "Ta\u0323" + acutes(30)},                    // dot below sorts before the acutes
		{"T\u00e1" + acutes(30), "Ta" + acutes(31)},                                // precomposed and decomposed
		{"T\u1ea1" + acutes(31), "Ta" + acutes(15) + "\u0323" + acutes(16)},        // a mark inside the run
		{"TA" + acutes(30) + "\u0323", "ta\u0323" + acutes(30)},                    // and lower case
		{"Ta" + acutes(40) + "\u0323 (Live)", "Ta\u0323" + acutes(40) + " (Live)"}, // a run past 2 x 30, a tag
	} {
		if a, b := keys.Fold(p[0]), keys.Fold(p[1]); a != b {
			t.Errorf("Fold(%+q) = %+q\nFold(%+q) = %+q; want one key", p[0], a, p[1], b)
		}
		if a, b := keys.Track(p[0]), keys.Track(p[1]); a.Key != b.Key {
			t.Errorf("Track keys of %+q and %+q differ: %+q, %+q", p[0], p[1], a.Key, b.Key)
		}
		if a, b := keys.Release(p[0]), keys.Release(p[1]); a != b {
			t.Errorf("Release keys of %+q and %+q differ: %+q, %+q", p[0], p[1], a, b)
		}
	}
	if keys.Fold("a"+acutes(30)+"\u0300") == keys.Fold("a\u0300"+acutes(30)) {
		t.Error("acutes and a grave of one class in another order keyed alike: they are not equivalent")
	}
}

// TestFoldKeysEquivalentMarkOrdersAlike: swapping two adjacent combining marks of different combining classes gives a
// canonically equivalent spelling, which must key alike, whatever the length of the run (seeded, so repeatable).
func TestFoldKeysEquivalentMarkOrdersAlike(t *testing.T) {
	type mark struct {
		r   rune
		ccc int
	}
	marks := []mark{{0x0301, 230}, {0x0300, 230}, {0x0323, 220}, {0x0331, 220}, {0x031B, 216}, {0x0345, 240}}
	rng := rand.New(rand.NewPCG(23, 2026)) //nolint:gosec // seeded on purpose: a reproducible property test
	for range 500 {
		ms := make([]mark, rng.IntN(80))
		for i := range ms {
			ms[i] = marks[rng.IntN(len(marks))]
		}
		spell := func(ms []mark) string {
			var b strings.Builder
			b.WriteString("Ta")
			for _, m := range ms {
				b.WriteRune(m.r)
			}
			b.WriteString(" b")
			return b.String()
		}
		other := slices.Clone(ms)
		for range len(other) * 3 {
			if len(other) < 2 {
				break
			}
			i := rng.IntN(len(other) - 1)
			if other[i].ccc != other[i+1].ccc {
				other[i], other[i+1] = other[i+1], other[i]
			}
		}
		if a, b := keys.Fold(spell(ms)), keys.Fold(spell(other)); a != b {
			t.Fatalf("Fold(%+q) = %+q\nFold(%+q) = %+q; want one key", spell(ms), a, spell(other), b)
		}
	}
}
