package keys

import (
	"math/rand/v2"
	"regexp"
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
