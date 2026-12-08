package resolve_test

import (
	"math/rand/v2"
	"reflect"
	"sync"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
)

// batch builds n listens from small pools, so artists, songs and releases repeat in many spellings.
func batch(rng *rand.Rand, n int) []resolve.Input {
	pick := func(s []string) string { return s[rng.IntN(len(s))] }
	artists := []string{
		"A", "a", "A, B", "B • A", "A feat. C", "Tyler, The Creator", "tyler, the creator, A",
		"Various Artists", "Björk", "Bjo\u0308rk", "C ft. D",
	}
	titles := []string{
		"Song", "Song (feat. B & C)", "Song - Remastered 2011", "song [Bonus Track]", "Other (Live)",
		"Other feat. D - Radio Edit", "(feat. X)", "Remastered",
	}
	releases := []string{"", "Album", "Album (Deluxe Edition)", "Album - EP", "ALBUM", "Single"}
	releaseArtists := []string{"", "A", "A, B", "Various Artists", "Tyler, The Creator, B"}
	out := make([]resolve.Input, n)
	for i := range out {
		in := resolve.Input{
			ArtistName:        pick(artists),
			TrackName:         pick(titles),
			ReleaseName:       pick(releases),
			ReleaseArtistName: pick(releaseArtists),
			ReleaseMBID:       pick([]string{"", "rel-1", "rel-2"}),
		}
		if rng.IntN(2) == 0 {
			in.ArtistNames = []string{pick(artists), pick(artists)}
		}
		if rng.IntN(2) == 0 {
			in.MBArtists = []credits.MBArtist{{CreditName: pick(artists), MBID: pick([]string{"", "m1", resolve.VariousArtistsMBID})}}
		}
		out[i] = in
	}
	return out
}

// TestResolutionIgnoresOrder: resolving a shuffled batch gives every listen the same result (ADR-0028: incremental
// ingest and a rebuild see listens in different orders).
func TestResolutionIgnoresOrder(t *testing.T) {
	r := credits.DefaultRules()
	// Spare capacity: a resolver that appended to the shared separator list would leak into later listens.
	r.Separators = append(make([]string, 0, 32), r.Separators...)
	r.Overrides = map[string][]string{"A, B": {"B", "A"}}
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // seeded on purpose: a reproducible property test
	in := batch(rng, 2000)
	first := make([]resolve.Resolved, len(in))
	for i, l := range in {
		first[i] = listen(t, l, r)
	}
	// Shuffled rounds run concurrently: under -race, a resolver that writes to the shared rules is caught.
	var wg sync.WaitGroup
	for round := range 4 {
		perm := rng.Perm(len(in))
		wg.Go(func() {
			for _, i := range perm {
				if got, err := resolve.Listen(in[i], r); err != nil || !reflect.DeepEqual(got, first[i]) {
					t.Errorf("round %d: listen %d resolved differently:\n got  %+v\n want %+v", round, i, got, first[i])
					return
				}
			}
		})
	}
	wg.Wait()
	if len(r.Separators) != len(credits.DefaultRules().Separators) {
		t.Errorf("resolving changed the rules: %q", r.Separators)
	}
}
