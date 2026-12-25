package synth

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
	"github.com/tilnp/cassetta/internal/domain/listen"
)

// TestListensAreTheBenchmarks: without the demo options the generator gives the listens it gave when the benchmarks'
// numbers were measured (ADR-0013).
func TestListensAreTheBenchmarks(t *testing.T) {
	sum := sha256.Sum256([]byte(strings.Join(dump(small(1)), "\n")))
	if got, want := hex.EncodeToString(sum[:]), "90c716986454a64f97f94521bec5412fb71a0437622fcdcd5a5e3213ac5c9119"; got != want {
		t.Errorf("the listens of seed 1 hash to %s, want %s", got, want)
	}
}

func demo() Config { return Demo(1, time.Date(2026, 3, 10, 15, 4, 5, 0, time.UTC)) }

// TestDemoNames: no generated number is left in a name, every artist, track and release has a name and a key of its own,
// and no name reads as several artists or as an edition.
func TestDemoNames(t *testing.T) {
	c := demo()
	for kind, k := range map[string]struct {
		n    int
		name func(int) string
	}{"artist": {c.Artists, artistName}, "track": {c.Tracks, trackName}, "release": {c.Releases, releaseName}} {
		seen := map[string]string{}
		for i := range k.n {
			name := k.name(i)
			if regexp.MustCompile(`[0-9]`).MatchString(name) {
				t.Errorf("%s %d is named %q", kind, i, name)
			}
			key := keys.Fold(name)
			if other, ok := seen[key]; ok {
				t.Errorf("%s %d is named %q, as another one is (%q)", kind, i, name, other)
			}
			seen[key] = name
			if a, _ := credits.DefaultRules().Artists(name, nil, nil); len(a) != 1 {
				t.Errorf("%s name %q reads as %d artists", kind, name, len(a))
			}
		}
	}
	// Past the word lists the names stay unique.
	if a, b := artistName(0), artistName(len(adjectives)*len(things)); a == b {
		t.Errorf("artists 0 and %d are both %q", len(adjectives)*len(things), a)
	}
}

// TestDemoShape: valid listens in order, none after the last full day, days that differ, some without a listen, and
// none at night.
func TestDemoShape(t *testing.T) {
	c := demo()
	if a, b := dump(c), dump(c); len(a) != c.Listens || !slices.Equal(a, b) {
		t.Fatalf("%d and %d listens, want %d, the same twice", len(a), len(b), c.Listens)
	}
	if want := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC); !c.To.Equal(want) {
		t.Errorf("To = %v, want the start of the day, %v", c.To, want)
	}
	var prev int64
	perDay := map[int64]int{}
	covers := 0
	for l := range c.Listen {
		if l.Mapping.CAAReleaseMBID != "" {
			covers++
		}
		ts, reason := listen.Validate(l)
		if reason != listen.Valid || ts <= prev || ts < c.From.Unix() || ts >= c.To.Unix() {
			t.Fatalf("listen at %d after %d (%s): %+v", ts, prev, reason, l)
		}
		prev = ts
		perDay[ts/86400]++
		if h := time.Unix(ts, 0).UTC().Hour(); h < 7 {
			t.Fatalf("a listen at %d h", h)
		}
	}
	if share := float64(covers) / float64(c.Listens); share < 0.4 || share > 0.8 {
		t.Errorf("%.0f %% of listens name a cover, want about 60 %%", share*100)
	}
	days := int(c.To.Sub(c.From).Hours() / 24)
	if free := days - len(perDay); free < days/100 || free > days/5 {
		t.Errorf("%d of %d days have no listen, want a few", free, days)
	}
	counts := make([]int, 0, len(perDay))
	for _, n := range perDay {
		counts = append(counts, n)
	}
	slices.Sort(counts)
	if low, high := counts[len(counts)/10], counts[len(counts)*9/10]; high < 3*low {
		t.Errorf("a quiet day has %d listens, a busy one %d: want them to differ", low, high)
	}
}
