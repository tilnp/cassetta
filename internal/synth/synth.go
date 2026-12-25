// Package synth generates seeded synthetic listens shaped like the M0 benchmark (ADR-0013): Zipf popularity over
// tracks, about 30 % multi-artist credits, releases (some compilations), covers and MBIDs, years denser towards the present.
// For benchmarks, tests and the docs' screenshots (Demo): the same Config always gives the same listens.
package synth

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand" // stable across Go versions for a seed (Go 1 compatibility), unlike math/rand/v2's ChaCha8 stream order
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
)

// Config sizes the catalog and the listens.
type Config struct {
	Seed     int64
	Listens  int
	Artists  int
	Credits  int // 30 % of them with 2–3 artists
	Tracks   int
	Releases int       // 5 % of them compilations
	From, To time.Time // listened_at in [From, To), denser towards To
	// Variants is the share of listens that spell their artists, track and release in another case ("ARTIST 1"): the
	// same entities, whose display names must be recounted. The listens are otherwise the same with any share.
	Variants float64
	// Covers is the share of releases whose mapped listens name a cover (RealCovers: as in a real export). The listens
	// are otherwise the same with any share.
	Covers float64
	// Demo gives invented names and a daily rhythm (Demo). Variants has no effect on such names.
	Demo bool
}

// M0 is the M0 benchmark's shape: 1M listens over 2016–2025, 8,000 artists, 12,000 credits, 40,000 tracks,
// 12,000 releases.
func M0(seed int64) Config {
	return Config{
		Seed: seed, Listens: 1_000_000, Artists: 8_000, Credits: 12_000, Tracks: 40_000, Releases: 12_000,
		From: time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

type artist struct{ name, mbid string }

type credit struct {
	artists []int    // artist indexes, the primary first
	raw     string   // the artist field
	names   []string // additional_info.artist_names, for some multi-artist credits
}

type release struct {
	name, albumArtist, mbid string
	covers                  []string // the MBIDs its mapped listens name as the release with a cover: none, one or two
}

type track struct {
	name, mbid string
	credit     int
	release    int // -1: none
	durationMS int64
	msid       string
}

// mappedShare is the share of a mapped track's listens that carry LB's mapping.
const mappedShare = 0.9

// RealCovers is the share of releases with a cover that makes about 60 % of all listens name one, as in a real export.
const RealCovers = 0.87

// Of the releases with a cover, the share whose listens name two editions, and the share of their listens that name the
// second.
const (
	editionsShare      = 0.2
	secondEditionShare = 0.3
)

type catalog struct {
	artists  []artist
	credits  []credit
	releases []release
	tracks   []track
}

// Listen yields the listens in chronological order (an iter.Seq).
func (c Config) Listen(yield func(listen.Raw) bool) {
	r := rand.New(rand.NewSource(c.Seed)) //nolint:gosec // test data, not security
	cat := c.catalog(r)
	popular := newZipf(r, 1.07, len(cat.tracks))
	spelling := rand.New(rand.NewSource(c.Seed + 1)) //nolint:gosec // test data, not security
	art := rand.New(rand.NewSource(c.Seed + 3))      //nolint:gosec // test data, not security
	cat.addCovers(art, c.Covers)
	from, span := c.From.Unix(), float64(c.To.Unix()-c.From.Unix())
	step := 1 / float64(c.Listens)
	var daily rhythm
	if c.Demo {
		daily = newRhythm(rand.New(rand.NewSource(c.Seed+2)), c.From, c.To) //nolint:gosec // test data, not security
	}
	for i := range c.Listens {
		// u^0.7 is increasing with a shrinking slope: listens get denser towards To, and with fewer listens than
		// seconds per step the timestamps stay strictly increasing.
		u := (float64(i) + 0.5*r.Float64()) * step
		ts := from + int64(span*math.Pow(u, 0.7))
		if c.Demo {
			ts = daily.at(u)
		}
		t := cat.tracks[popular.next()]
		cr := cat.credits[t.credit]
		l := listen.Raw{
			ListenedAt: json.Number(strconv.FormatInt(ts, 10)), RecordingMSID: t.msid, InsertedAt: ts + 5,
			ArtistName: cr.raw, TrackName: t.name, ArtistNames: cr.names, DurationMS: t.durationMS,
		}
		if t.release >= 0 {
			rel := cat.releases[t.release]
			l.ReleaseName, l.ReleaseArtistName, l.ReleaseGroupMBID = rel.name, rel.albumArtist, rel.mbid
		}
		if t.mbid != "" && r.Float64() < mappedShare {
			l.Mapping.RecordingMBID = t.mbid
			for _, a := range cr.artists {
				l.Mapping.ArtistMBIDs = append(l.Mapping.ArtistMBIDs, cat.artists[a].mbid)
				l.Mapping.MBArtists = append(l.Mapping.MBArtists,
					credits.MBArtist{CreditName: cat.artists[a].name, MBID: cat.artists[a].mbid})
			}
			if t.release >= 0 {
				l.Mapping.CAAReleaseMBID = cat.releases[t.release].cover(art)
			}
		}
		if spelling.Float64() < c.Variants {
			respell(&l)
		}
		if !yield(l) {
			return
		}
	}
}

// upper spells the catalog's generated names in another case, which keys alike (ADR-0010).
var upper = strings.NewReplacer("Artist", "ARTIST", "Track", "TRACK", "Release", "RELEASE")

// respell changes the case of a listen's submitted names.
func respell(l *listen.Raw) {
	l.ArtistName, l.TrackName = upper.Replace(l.ArtistName), upper.Replace(l.TrackName)
	l.ReleaseName, l.ReleaseArtistName = upper.Replace(l.ReleaseName), upper.Replace(l.ReleaseArtistName)
	names := slices.Clone(l.ArtistNames) // the catalog's, shared by listens
	for i, n := range names {
		names[i] = upper.Replace(n)
	}
	l.ArtistNames = names
}

// zipf draws indexes in [0, n) with Zipf-distributed popularity, the popular ones spread over the range (a
// multiplicative permutation), so they aren't all the first artists or credits.
type zipf struct {
	z *rand.Zipf
	n uint64
}

// newZipf needs n ≥ 1 (Config sizes are positive).
func newZipf(r *rand.Rand, s float64, n int) zipf {
	u := uint64(max(n, 1)) //nolint:gosec // max(n, 1) is positive
	return zipf{z: rand.NewZipf(r, s, 1, u-1), n: u}
}

func (z zipf) next() int {
	return int((z.z.Uint64()*2654435761 + 12345) % z.n) //nolint:gosec // below n, which came from an int
}

func (c Config) catalog(r *rand.Rand) catalog {
	var cat catalog
	for i := range c.Artists {
		a := artist{name: fmt.Sprintf("Artist %d", i)}
		if c.Demo {
			a.name = artistName(i)
		}
		if r.Float64() < 0.8 {
			a.mbid = mbid(r)
		}
		cat.artists = append(cat.artists, a)
	}
	artistPopularity := newZipf(r, 1.2, c.Artists)
	for range c.Credits {
		cr := credit{artists: []int{artistPopularity.next()}}
		if r.Float64() < 0.3 {
			size := min(2+r.Intn(2), c.Artists) // 2 or 3 distinct artists, as many as there are
			for len(cr.artists) < size {
				if a := r.Intn(c.Artists); !slices.Contains(cr.artists, a) {
					cr.artists = append(cr.artists, a)
				}
			}
		}
		names := make([]string, len(cr.artists))
		for i, a := range cr.artists {
			names[i] = cat.artists[a].name
		}
		switch {
		case len(names) == 1:
			cr.raw = names[0]
		case r.Float64() < 0.5:
			cr.raw = strings.Join(names, ", ")
		default:
			cr.raw = names[0] + " feat. " + strings.Join(names[1:], ", ")
			cr.names = names
		}
		cat.credits = append(cat.credits, cr)
	}
	for i := range c.Releases {
		cr := cat.credits[r.Intn(c.Credits)]
		rel := release{name: fmt.Sprintf("Release %d", i), albumArtist: cat.artists[cr.artists[0]].name}
		if c.Demo {
			rel.name = releaseName(i)
		}
		if r.Float64() < 0.05 {
			rel.albumArtist = "Various Artists"
		}
		if r.Float64() < 0.8 {
			rel.mbid = mbid(r)
		}
		cat.releases = append(cat.releases, rel)
	}
	for i := range c.Tracks {
		t := track{
			name: fmt.Sprintf("Track %d", i), credit: r.Intn(c.Credits), release: -1,
			durationMS: int64(120+r.Intn(300)) * 1000, msid: mbid(r),
		}
		if c.Demo {
			t.name = trackName(i)
		}
		if r.Float64() < 0.9 {
			t.release = r.Intn(c.Releases)
		}
		if r.Float64() < 0.85 {
			t.mbid = mbid(r)
		}
		cat.tracks = append(cat.tracks, t)
	}
	return cat
}

// addCovers gives a share of the releases a cover, from a stream of its own: the rest of the catalog doesn't depend on it.
func (cat *catalog) addCovers(r *rand.Rand, share float64) {
	for i := range cat.releases {
		if r.Float64() >= share {
			continue
		}
		cat.releases[i].covers = []string{mbid(r)}
		if r.Float64() < editionsShare {
			cat.releases[i].covers = append(cat.releases[i].covers, mbid(r))
		}
	}
}

// cover is the MBID one listen names, "" without a cover.
func (rel release) cover(r *rand.Rand) string {
	switch {
	case len(rel.covers) == 0:
		return ""
	case len(rel.covers) > 1 && r.Float64() < secondEditionShare:
		return rel.covers[1]
	default:
		return rel.covers[0]
	}
}

// mbid is a random canonical (lowercase, version 4) UUID.
func mbid(r *rand.Rand) string {
	return fmt.Sprintf("%08x-%04x-4%03x-%04x-%012x", r.Uint32(), r.Intn(1<<16), r.Intn(1<<12),
		0x8000|r.Intn(1<<14), r.Int63n(1<<48))
}
