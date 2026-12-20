package keys_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// TestHugeTitlesAreLinear: an import line may hold a 1 MiB title (ADR-0018); key derivation must not take
// quadratic time on crafted input while the import holds the job lock (M2 re-review).
func TestHugeTitlesAreLinear(t *testing.T) {
	cases := map[string]func() string{
		"many inline feat. parts": func() string { return keys.Track("a" + strings.Repeat(" feat. b ()", 95_000)).Key },
		"one huge group":          func() string { return keys.Track("(x" + strings.Repeat(" feat. a", 130_000) + ")").Key },
		"many remaster tails":     func() string { return keys.Track("A" + strings.Repeat(" - Remastered", 80_000)).Key },
		"many dashed tails":       func() string { return keys.Track("A" + strings.Repeat(" - b", 250_000)).Key },
		"many square groups":      func() string { return keys.Track("A" + strings.Repeat(" [b]", 250_000)).Key },
		"many edition tails":      func() string { return keys.Release("A" + strings.Repeat(" - Deluxe", 110_000)) },
		// The feat. parser reads groups at any depth (A5 review).
		"deep nesting": func() string { return keys.Track(strings.Repeat("(a ", 300_000) + strings.Repeat(")", 300_000)).Key },
		"deep feat. groups": func() string {
			return keys.Track(strings.Repeat("(feat. ", 120_000) + "x" + strings.Repeat(")", 120_000)).Key
		},
		"many unclosed": func() string { return keys.Track("A" + strings.Repeat(" (feat. a", 100_000)).Key },
		"nested named parts": func() string {
			return keys.Track(strings.Repeat("(feat. a ", 100_000) + strings.Repeat(")", 100_000)).Key
		},
		"display, inline parts sharing a stop": func() string {
			return keys.WithoutFeats("a" + strings.Repeat(" feat. b", 100_000) + strings.Repeat("\u00a0", 200_000) + "(x)")
		},
		"artist name, nested parts": func() string {
			rest, _ := keys.NameFeats(strings.Repeat("A (feat. ", 100_000) + strings.Repeat(")", 100_000))
			return rest
		},
		"many leading parts": func() string { return keys.Track(strings.Repeat("(feat. a) - ", 90_000) + "Song").Key },
		"many dashed parts":  func() string { return keys.Track("Song" + strings.Repeat(" - (feat. a)", 90_000)).Key },
		"many nested inline": func() string {
			return keys.Track("A" + strings.Repeat(" (b feat. c", 100_000) + strings.Repeat(")", 100_000)).Key
		},
		"display, deep feat. groups": func() string {
			return keys.WithoutFeats(strings.Repeat("(Mix (feat. a) ", 70_000) + strings.Repeat(")", 70_000))
		},
		"many bracket tags": func() string { return keys.Release("A" + strings.Repeat(" (Deluxe)", 110_000)) },
	}
	for name, f := range cases {
		done := make(chan string, 1)
		go func() { done <- f() }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: no key within 10 s", name)
		}
	}
}
