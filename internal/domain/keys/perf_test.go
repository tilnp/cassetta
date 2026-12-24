package keys_test

import (
	"runtime"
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
		"artist name, deep groups around parts": func() string {
			rest, _, _ := keys.NameFeats(strings.Repeat("(", 300_000) + strings.Repeat(" feat. a", 60_000))
			return rest
		},
		"artist name, nested parts": func() string {
			rest, _, _ := keys.NameFeats(strings.Repeat("A (feat. ", 100_000) + strings.Repeat(")", 100_000))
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
		"bracketed names after parts": func() string {
			return keys.WithoutFeats("A" + strings.Repeat(" feat. a feat. (b)", 60_000))
		},
		"a chain of feat. words": func() string {
			return keys.WithoutFeats("Song feat." + strings.Repeat("feat.", 200_000) + "X (" + strings.Repeat("feat.", 10_000))
		},
		"inline parts inside a bracketed one": func() string {
			return keys.Track("Song (feat. a" + strings.Repeat(" ft. b (x)", 90_000) + ")").Key
		},
		"many commas before parts":  func() string { return keys.Track("Song" + strings.Repeat(", (feat. a)", 95_000)).Key },
		"parts between tails":       func() string { return keys.Track("Song" + strings.Repeat(", (feat. a) (b)", 65_000)).Key },
		"parts between tails, text": func() string { return keys.Track("Song" + strings.Repeat(" / (feat. a) (b)", 60_000) + " c").Key },
		"many bracket tags":         func() string { return keys.Release("A" + strings.Repeat(" (Deluxe)", 110_000)) },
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

// TestHugeTitlesBoundedMemory: the feat. parser's memory stays a small multiple of a title's length, so a 1 MiB
// import line made of brackets can't take hundreds of MiB (ADR-0018; the A5 re-review measured 494 MiB for 1 MiB of
// "(", every group kept at any depth, and 98 MiB with one part inside them all; main: 18 and 21 MiB). The parser
// alone, on inputs that cost the rest of the key more: TestCutFeatsBoundedMemory. Counted as bytes allocated, which is deterministic; nothing runs alongside, as
// the package's tests aren't parallel.
func TestHugeTitlesBoundedMemory(t *testing.T) {
	const limit = 64 << 20
	for name, s := range map[string]string{
		"opening brackets":           strings.Repeat("(", 1<<20),
		"fullwidth opening brackets": strings.Repeat("（", 1<<18),
		"CJK opening brackets":       strings.Repeat("【〔", 1<<17),
		"CJK groups with parts":      strings.Repeat("【feat. x〕", 1<<20/len("【feat. x〕")),
		"square brackets":            strings.Repeat("[", 1<<20),
		"a part in every group":      strings.Repeat("(", 1<<20-16) + " feat. x",
		"chains in spaced groups":    "a" + strings.Repeat("( "+strings.Repeat("feat.", 40), (1<<20)/202),
		// Not clean: a format character, a dash variant, a non-NFC spelling (pass 6, parsed twice).
		"a part in every group, not clean": "\u200b" + strings.Repeat("(", 1<<20-19) + " feat. x",
		"parts in every group, not clean":  "\u2013" + strings.Repeat("( feat. x", 1<<17-1),
		"dense parts, not clean":           "e\u0301" + strings.Repeat(" ft.", 1<<18-1),
	} {
		for fn, f := range map[string]func(){
			"Track":        func() { keys.Track(s) },
			"WithoutFeats": func() { keys.WithoutFeats(s) },
			"NameFeats":    func() { keys.NameFeats(s) },
		} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			f()
			runtime.ReadMemStats(&after)
			if n := after.TotalAlloc - before.TotalAlloc; n > limit {
				t.Errorf("%s of %s allocates %d MiB, want at most %d MiB", fn, name, n>>20, limit>>20)
			}
		}
	}
}
