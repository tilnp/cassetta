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
		"many bracket tags":       func() string { return keys.Release("A" + strings.Repeat(" (Deluxe)", 110_000)) },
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
