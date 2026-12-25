package art

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
)

const (
	mbid1 = "11111111-0000-4000-8000-000000000001"
	mbid2 = "22222222-0000-4000-8000-000000000002"
	mbid3 = "33333333-0000-4000-8000-000000000003"
)

func TestChoose(t *testing.T) {
	type c = persistence.CoverCandidate
	for name, tc := range map[string]struct {
		from []c
		want string // the MBID; "" for no cover
	}{
		"nothing":    {nil, ""},
		"one":        {[]c{{MBID: mbid1, Plays: 1}}, mbid1},
		"most plays": {[]c{{MBID: mbid1, Plays: 2, FirstHeard: 1}, {MBID: mbid2, Plays: 3, FirstHeard: 9}}, mbid2},
		"a tie: heard first": {
			[]c{{MBID: mbid1, Plays: 3, FirstHeard: 9}, {MBID: mbid2, Plays: 3, FirstHeard: 1}}, mbid2,
		},
		"a tie in time too: the MBID's bytes": {
			[]c{{MBID: mbid2, Plays: 3, FirstHeard: 1}, {MBID: mbid1, Plays: 3, FirstHeard: 1}}, mbid1,
		},
		"never by row id": {
			[]c{{MBID: mbid2, ReleaseID: 1, Plays: 3}, {MBID: mbid1, ReleaseID: 9, Plays: 3}}, mbid1,
		},
		"not canonical": {
			[]c{
				{MBID: "", Plays: 9},
				{MBID: "AAAAAAAA-0000-4000-8000-00000000000A", Plays: 9},
				{MBID: mbid1 + " ", Plays: 9},
				{MBID: "../../../../../../../../../etc/passwd", Plays: 9},
				{MBID: mbid3, Plays: 1},
			}, mbid3,
		},
		"a hidden album never stands in": {
			[]c{{MBID: mbid1, Plays: 9, Hidden: true}, {MBID: mbid2, Plays: 1}}, mbid2,
		},
		"only hidden albums": {[]c{{MBID: mbid1, Plays: 9, Hidden: true}}, ""},
		"before 1970":        {[]c{{MBID: mbid1, Plays: 1, FirstHeard: 0}, {MBID: mbid2, Plays: 1, FirstHeard: -5}}, mbid2},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := choose(slices.Values(tc.from))
			if got.MBID != tc.want || ok != (tc.want != "") {
				t.Fatalf("choose = %q, %v; want %q", got.MBID, ok, tc.want)
			}
		})
	}
}

// The same candidates in any order give the same cover, so a sync and a rebuild agree (ADR-0028). Two albums with the
// same cover, plays and time are the one case in which only the row id differs; the cover is the same.
func TestChooseIgnoresTheOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a test's own numbers
	ids := []string{mbid1, mbid2, mbid3, "", "x"}
	for range 2000 {
		from := make([]persistence.CoverCandidate, rng.IntN(7))
		for i := range from {
			from[i] = persistence.CoverCandidate{
				MBID: ids[rng.IntN(len(ids))], ReleaseID: rng.Int64N(4), Plays: 1 + rng.Int64N(3),
				FirstHeard: rng.Int64N(3), Hidden: rng.IntN(5) == 0,
			}
		}
		want, wantOK := choose(slices.Values(from))
		rng.Shuffle(len(from), func(i, j int) { from[i], from[j] = from[j], from[i] })
		if got, ok := choose(slices.Values(from)); got != want || ok != wantOK {
			t.Fatalf("%+v: %+v, then %+v in another order", from, want, got)
		}
	}
}
