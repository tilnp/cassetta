package keys

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode"
)

// TestCollapseSpacesIsFieldsJoined: collapseSpaces gives what strings.Join(strings.FieldsFunc(s, unicode.IsSpace),
// " ") gave, which it replaced in clean to keep a word-heavy name's memory bounded (A5 re-review pass 5), for every
// space and random text of spaces, letters and invalid UTF-8.
func TestCollapseSpacesIsFieldsJoined(t *testing.T) {
	want := func(s string) string { return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ") }
	cases := []string{"", " ", "a", " a", "a ", "a  b", "a b", "  a \t b\n", "\u00a0a\u2003b\u3000", "a\x85b", "\xff \xfe"}
	for r := rune(0); r <= 0x3000; r++ {
		if unicode.IsSpace(r) {
			cases = append(cases, string(r), "a"+string(r)+"b", string(r)+"a"+string(r)+string(r))
		}
	}
	rnd := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // a fixed seed for test input, no secret
	pieces := []string{" ", "  ", "\t", "\n", "\u00a0", "\u2003", "\u3000", "\u0085", "a", "bc", "é", "\xff", "\xe2\x80"}
	for range 200_000 {
		var b strings.Builder
		for range rnd.IntN(10) {
			b.WriteString(pieces[rnd.IntN(len(pieces))])
		}
		cases = append(cases, b.String())
	}
	for _, s := range cases {
		if got, w := collapseSpaces(s), want(s); got != w {
			t.Fatalf("collapseSpaces(%q) = %q, Join(FieldsFunc) gives %q", s, got, w)
		}
	}
}
