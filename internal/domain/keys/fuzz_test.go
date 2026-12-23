package keys_test

import (
	"os"
	"strings"
	"testing"
	"unicode"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// FuzzFeats feeds any title or artist name to the feat. parser's callers (ADR-0023): never a panic (a title reaches it
// in every import and sync), every name a part gives is non-empty and trimmed, and a name with parts keeps something.
func FuzzFeats(f *testing.F) {
	for _, c := range featForms {
		f.Add(c.in)
	}
	for _, s := range []string{
		"  feat. Hidden", "Song feat. ()", "(feat. (feat. X))", "Song feat. A feat. B", "a feat. b\u00a0\u00a0(x)",
		"(feat. X) - (feat. Y) - Song", "Song (feat. A [Remix feat. B] & C)", "（feat. X", "x)feat. y]", "feat.(", "Song feat. A feat. (X)", "feat. A feat. (X) feat. [Y]", "(feat.feat.ft. X)", "Alpha (Beta feat.) Gamma", "Song (feat. A ft. B (Live)) - Edit", "Song feat. (A ft. B (Live)) feat. [C ft. D - E]", "Song 【feat. A〕feat. X】", "〔feat. 【X", "【Mix ［feat. X］ ft. Y】 - Z",
	} {
		f.Add(s)
	}
	if data, err := os.ReadFile(goldenPath("testdata", keys.Version)); err == nil {
		rows, err := parseGolden(data)
		if err != nil {
			f.Fatal(err)
		}
		for _, r := range rows {
			f.Add(r.In)
		}
	}
	f.Fuzz(func(t *testing.T, s string) {
		check := func(fn string, names []string) {
			for _, n := range names {
				if n == "" || n != strings.TrimFunc(n, unicode.IsSpace) {
					t.Errorf("%s(%q) gives the name %q", fn, s, n)
				}
			}
		}
		check("Track", keys.Track(s).Feats)
		_ = keys.WithoutFeats(s)
		rest, feats, _ := keys.NameFeats(s)
		check("NameFeats", feats)
		if len(feats) > 0 && keys.Fold(rest) == "" {
			t.Errorf("NameFeats(%q) = %q, %q: parts and nothing left", s, rest, feats)
		}
	})
}
