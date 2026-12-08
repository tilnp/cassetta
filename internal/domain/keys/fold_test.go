package keys_test

import (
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
