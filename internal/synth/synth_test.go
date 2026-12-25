package synth

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
	"github.com/tilnp/cassetta/internal/domain/listen"
)

func small(seed int64) Config {
	c := M0(seed)
	c.Listens, c.Artists, c.Credits, c.Tracks, c.Releases = 5000, 80, 120, 400, 120
	return c
}

func dump(c Config) []string {
	var out []string
	for l := range c.Listen {
		out = append(out, fmt.Sprintf("%+v", l))
	}
	return out
}

// TestDeterministic: the same seed gives the same listens, another seed others.
func TestDeterministic(t *testing.T) {
	a, b, other := dump(small(1)), dump(small(1)), dump(small(2))
	if len(a) != 5000 || !slices.Equal(a, b) {
		t.Fatalf("seed 1 twice: %d and %d listens, equal %v", len(a), len(b), slices.Equal(a, b))
	}
	if slices.Equal(a, other) {
		t.Fatal("seeds 1 and 2 gave the same listens")
	}
}

// TestShape: valid, chronological, unique identities in the configured years, recent years denser, about 30 %
// multi-artist credits, popularity skewed, most listens mapped.
func TestShape(t *testing.T) {
	c := small(7)
	var (
		prev        int64
		perYear     = map[int]int{}
		perTrack    = map[string]int{}
		multi, mapd int
	)
	for l := range c.Listen {
		ts, reason := listen.Validate(l)
		if reason != listen.Valid {
			t.Fatalf("an invalid listen (%s): %+v", reason, l)
		}
		if ts <= prev {
			t.Fatalf("listened_at %d after %d: not strictly increasing", ts, prev)
		}
		prev = ts
		perYear[time.Unix(ts, 0).UTC().Year()]++
		perTrack[l.TrackName+"/"+l.ArtistName]++
		if a, _ := credits.DefaultRules().Artists(l.ArtistName, l.ArtistNames, nil); len(a) > 1 {
			multi++
		}
		if l.Mapping.RecordingMBID != "" {
			mapd++
		}
	}
	if first, last := perYear[c.From.Year()], perYear[c.To.Year()-1]; first == 0 || last <= first {
		t.Errorf("listens in %d: %d, in %d: %d; want recent years denser", c.From.Year(), first, c.To.Year()-1, last)
	}
	for y := range perYear {
		if y < c.From.Year() || y >= c.To.Year() {
			t.Errorf("a listen in %d, outside [%d, %d)", y, c.From.Year(), c.To.Year())
		}
	}
	if share := float64(multi) / float64(c.Listens); share < 0.15 || share > 0.5 {
		t.Errorf("%.0f %% of listens credit several artists, want about 30 %%", share*100)
	}
	if share := float64(mapd) / float64(c.Listens); share < 0.7 {
		t.Errorf("%.0f %% of listens mapped, want most", share*100)
	}
	counts := make([]int, 0, len(perTrack))
	for _, n := range perTrack {
		counts = append(counts, n)
	}
	slices.Sort(counts)
	if top := counts[len(counts)-1]; top < 10*counts[len(counts)/2] {
		t.Errorf("the top track has %d plays, the median %d: want a Zipf-like skew", top, counts[len(counts)/2])
	}
}

// TestCovers: with Covers, most mapped listens of a release name its cover, some releases' listens name two, and nothing
// else about the listens changes.
func TestCovers(t *testing.T) {
	c := small(1)
	plain := dump(c)
	c.Covers = RealCovers
	named, perRelease := 0, map[string]map[string]bool{}
	var without []string
	for l := range c.Listen {
		if id := l.Mapping.CAAReleaseMBID; id != "" {
			if named++; l.ReleaseName == "" || l.Mapping.RecordingMBID == "" {
				t.Fatalf("a cover on a listen without a release or without a mapping: %+v", l)
			}
			if perRelease[l.ReleaseName] == nil {
				perRelease[l.ReleaseName] = map[string]bool{}
			}
			perRelease[l.ReleaseName][id] = true
		}
		l.Mapping.CAAReleaseMBID = ""
		without = append(without, fmt.Sprintf("%+v", l))
	}
	if share := float64(named) / float64(c.Listens); share < 0.4 || share > 0.8 {
		t.Errorf("%.0f %% of listens name a cover, want about 60 %%", share*100)
	}
	if !slices.ContainsFunc(slices.Collect(maps.Values(perRelease)), func(ids map[string]bool) bool { return len(ids) > 1 }) {
		t.Error("no release's listens name different covers: nothing to choose from")
	}
	if !slices.Equal(plain, without) {
		t.Error("the covers changed something else about the listens")
	}
}

func TestMBIDsAreCanonical(t *testing.T) {
	c := small(3)
	c.Covers = RealCovers
	for l := range c.Listen {
		for _, id := range append([]string{l.ReleaseGroupMBID, l.Mapping.RecordingMBID, l.Mapping.CAAReleaseMBID}, l.Mapping.ArtistMBIDs...) {
			if id != "" && !canonical(id) {
				t.Fatalf("MBID %q isn't a lowercase UUID", id)
			}
		}
	}
}

func canonical(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case (c < '0' || c > '9') && (c < 'a' || c > 'f'):
			return false
		}
	}
	return true
}

// TestSmallCatalogs (review): any positive sizes finish, one artist too (a multi-artist credit can't find a second
// artist there, which looped forever).
func TestSmallCatalogs(t *testing.T) {
	for artists := 1; artists <= 3; artists++ {
		c := M0(1)
		c.Listens, c.Artists, c.Credits, c.Tracks, c.Releases = 50, artists, 20, 10, 10
		done := make(chan []string, 1)
		go func() { done <- dump(c) }()
		select {
		case got := <-done:
			if len(got) != 50 {
				t.Fatalf("%d artists: %d listens, want 50", artists, len(got))
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%d artists: the generator doesn't finish", artists)
		}
	}
}

// Variants spells a share of the listens in another case, which changes nothing else, and no entity's key.
func TestVariants(t *testing.T) {
	c := small(3)
	var plain []listen.Raw
	for l := range c.Listen {
		plain = append(plain, l)
	}
	c.Variants = 0.3
	respelled, i := 0, 0
	for l := range c.Listen {
		p := plain[i]
		i++
		if l.TrackName != p.TrackName {
			respelled++
		}
		for _, names := range [][2]string{
			{l.ArtistName, p.ArtistName},
			{l.TrackName, p.TrackName},
			{l.ReleaseName, p.ReleaseName},
			{l.ReleaseArtistName, p.ReleaseArtistName},
			{strings.Join(l.ArtistNames, "|"), strings.Join(p.ArtistNames, "|")},
		} {
			if keys.Fold(names[0]) != keys.Fold(names[1]) {
				t.Fatalf("%q is no spelling of %q", names[0], names[1])
			}
		}
		l.ArtistName, l.TrackName, l.ReleaseName = p.ArtistName, p.TrackName, p.ReleaseName
		l.ReleaseArtistName, l.ArtistNames = p.ReleaseArtistName, p.ArtistNames
		if !reflect.DeepEqual(l, p) {
			t.Fatalf("listen %d differs in more than its spelling:\n%+v\n%+v", i, l, p)
		}
	}
	if i != len(plain) || respelled < i*27/100 || respelled > i*33/100 {
		t.Fatalf("%d of %d listens respelled, want about 30 %%", respelled, i)
	}
}
