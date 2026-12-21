package keys

import (
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestFeatWordIsItsRegexp: featWord reads exactly what the regexp it replaced read, for the words, their cases, every
// byte after them and random text built from their letters.
func TestFeatWordIsItsRegexp(t *testing.T) {
	re := regexp.MustCompile(`(?i)^(?:feat\.|(?:feat|ft\.|featuring)\s)`)
	want := func(s string) int {
		if m := re.FindStringIndex(s); m != nil {
			return m[1]
		}
		return -1
	}
	var cases []string
	for _, w := range []string{"feat.", "feat", "ft.", "featuring", "FEAT.", "Ft.", "FeAtUrInG", "fea", "f", ""} {
		for b := range 256 {
			cases = append(cases, w+string(rune(b)), w+string([]byte{byte(b)})+"X")
		}
		cases = append(cases, w+"\u00a0X", w+"\u2003X", w+"\vX")
	}
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a fixed seed for test input, no secret
	const letters = "featuringFEATURING. \t\v\u00a0X"
	for range 200_000 {
		b := make([]byte, r.IntN(14))
		for i := range b {
			b[i] = letters[r.IntN(len(letters))]
		}
		cases = append(cases, string(b))
	}
	for _, s := range cases {
		if got, w := featWord(s), want(s); got != w {
			t.Fatalf("featWord(%q) = %d, the regexp reads %d", s, got, w)
		}
	}
}

// TestFeatInlineIsItsRegexp: featInline finds exactly what the regexp it replaced found, on random text built from
// the words, the brackets and the spaces around them.
func TestFeatInlineIsItsRegexp(t *testing.T) {
	re := regexp.MustCompile(`(?i)(?:[ )\]]|）|］)(?:feat\.|ft\.|featuring)`)
	r := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // a fixed seed for test input, no secret
	pieces := []string{" ", ")", "]", "）", "］", "(", "feat", "FEAT", ".", "ft", "Ft", "uring", "x", "é", "\u00a0"}
	for range 100_000 {
		var b strings.Builder
		for range r.IntN(12) {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		s := b.String()
		var want [][2]int
		for _, m := range re.FindAllStringIndex(s, -1) {
			want = append(want, [2]int{m[0], m[1]})
		}
		if got := featInline(s); !slices.Equal(got, want) {
			t.Fatalf("featInline(%q) = %v, the regexp finds %v", s, got, want)
		}
	}
}
