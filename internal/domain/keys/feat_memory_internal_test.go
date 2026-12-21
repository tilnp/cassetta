package keys

import (
	"runtime"
	"strings"
	"testing"
)

// TestCutFeatsBoundedMemory: the feat. parser alone, read for a key, a guest's title or a name, allocates at most
// 64 MiB for a 1 MiB title of brackets and parts (ADR-0018; A5 re-review: 258 MiB for a part in each of 131,072
// groups, where main's whole Track took 118). The rest of the key (clean's fields) is measured apart, as it predates
// the parser.
func TestCutFeatsBoundedMemory(t *testing.T) {
	const limit = 64 << 20
	for name, s := range map[string]string{
		"opening brackets":        strings.Repeat("(", 1<<20),
		"a part in every group":   strings.Repeat("(", 1<<20-16) + " feat. x",
		"parts in every group":    strings.Repeat("( feat. x", 1<<17),
		"closed part groups":      strings.Repeat("(feat. x) ", 1<<17),
		"inline parts":            "a" + strings.Repeat(" feat. b", 1<<17),
		"dense inline parts":      strings.Repeat(" ft.", 1<<18),
		"a chain of feat. words":  "a feat." + strings.Repeat("feat.", 209_000),
		"chains in spaced groups": "a" + strings.Repeat("( "+strings.Repeat("feat.", 40), (1<<20)/202),
		"chains after spaces":     "a" + strings.Repeat(" feat.feat.feat.feat.feat.feat.feat.feat.(", 1<<20/42),
	} {
		for _, mode := range []featMode{forKey, forDisplay, forName} {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			cutFeats(s, mode)
			runtime.ReadMemStats(&after)
			if n := after.TotalAlloc - before.TotalAlloc; n > limit {
				t.Errorf("cutFeats of %s (mode %d) allocates %d MiB, want at most %d MiB", name, mode, n>>20, limit>>20)
			}
		}
	}
}
