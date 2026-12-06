package ingest

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
	"github.com/tilnp/cassetta/internal/domain/resolve"
)

func artistOf(name string) resolve.Artist { return resolve.Artist{Name: name, Key: keys.Fold(name)} }

// TestResolverArtists: an artist is found by its key, so two spellings of one fold are one artist, named by the
// spelling that created it; a key that points at another artist (as after a merge, ADR-0007) resolves to that one.
func TestResolverArtists(t *testing.T) {
	s, db := testStore(t)
	var first int64
	withResolver(t, s, func(r *resolver) {
		a, err := r.artist(artistOf("Björk"))
		if err != nil {
			t.Fatal(err)
		}
		b, err := r.artist(artistOf("BJÖRK"))
		if err != nil || b.ID != a.ID || b.Name != "Björk" {
			t.Fatalf("second spelling: %+v, %v; want artist %d named Björk", b, err, a.ID)
		}
		first = a.ID
	})
	withResolver(t, s, func(r *resolver) { // a new transaction: found in the database, not the cache
		a, err := r.artist(artistOf("björk"))
		if err != nil || a.ID != first {
			t.Fatalf("in a later batch: %+v, %v; want artist %d", a, err, first)
		}
	})
	sqlExec(t, db, "INSERT INTO artist_keys (key, artist_id) VALUES ('bjork', 1)")
	withResolver(t, s, func(r *resolver) {
		a, err := r.artist(artistOf("Bjork"))
		if err != nil || a.ID != first {
			t.Fatalf("a moved key: %+v, %v; want artist %d", a, err, first)
		}
	})
	if n := sqlInt(t, db, "SELECT count(*) FROM artists"); n != 1 {
		t.Fatalf("%d artists, want 1", n)
	}
}

// resolved resolves a listen under the default rules.
func resolved(t *testing.T, in resolve.Input) resolve.Resolved {
	t.Helper()
	r, err := resolve.Listen(in, credits.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mbList(t *testing.T, js string) []credits.MBArtist {
	t.Helper()
	l, err := credits.ParseMBArtists(js)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// TestResolverCreditJSONSpellings: equal lists sent in two JSON spellings make one credit (ADR-0008).
func TestResolverCreditJSONSpellings(t *testing.T) {
	s, db := testStore(t)
	one := resolved(t, resolve.Input{
		ArtistName: "A, B", TrackName: "T",
		MBArtists: mbList(t, `[{"artist_credit_name":"A","artist_mbid":"mbid-a","join_phrase":", "},{"artist_credit_name":"B","artist_mbid":"mbid-b","join_phrase":""}]`),
	})
	two := resolved(t, resolve.Input{
		ArtistName: "A, B", TrackName: "T",
		MBArtists: mbList(t, ` [ { "join_phrase" : ", ", "artist_mbid":"mbid-a", "artist_credit_name":"A", "extra": 1 },
		  {"artist_mbid":"mbid-b","artist_credit_name":"B","join_phrase":""} ] `),
	})
	var ids [2]int64
	withResolver(t, s, func(r *resolver) {
		var err error
		if ids[0], err = r.credit(one); err != nil {
			t.Fatal(err)
		}
	})
	withResolver(t, s, func(r *resolver) {
		var err error
		if ids[1], err = r.credit(two); err != nil {
			t.Fatal(err)
		}
	})
	if ids[0] != ids[1] {
		t.Fatalf("two JSON spellings of one list made credits %d and %d", ids[0], ids[1])
	}
	if n := sqlInt(t, db, "SELECT count(*) FROM credits"); n != 1 {
		t.Fatalf("%d credits, want 1", n)
	}
	got := sqlStrings(t, db, `SELECT c.display_name || '|' || c.mb_match || '|' || ca.position || '|' || ca.credited_name || '|' || coalesce(ca.mbid, '')
		FROM credits c JOIN credit_artists ca ON ca.credit_id = c.id ORDER BY ca.position`)
	want := []string{"A, B|agrees|0|A|mbid-a", "A, B|agrees|1|B|mbid-b"}
	if !slices.Equal(got, want) {
		t.Fatalf("credit rows %q, want %q", got, want)
	}
	if p := sqlInt(t, db, "SELECT primary_artist_id FROM credits"); p != sqlInt(t, db, "SELECT artist_id FROM artist_keys WHERE key = 'a'") {
		t.Fatalf("the primary artist is %d, not A", p)
	}
}

// TestResolverCreditMergedArtists: after a merge two folds of one credit can belong to one artist (M2 re-review);
// the credit keeps one row for it, at the lower position, and the positions stay 0, 1, ….
func TestResolverCreditMergedArtists(t *testing.T) {
	s, db := testStore(t)
	withResolver(t, s, func(r *resolver) {
		for _, n := range []string{"A", "C"} {
			if _, err := r.artist(artistOf(n)); err != nil {
				t.Fatal(err)
			}
		}
	})
	sqlExec(t, db, "INSERT INTO artist_keys (key, artist_id) SELECT 'b', artist_id FROM artist_keys WHERE key = 'a'")
	withResolver(t, s, func(r *resolver) {
		if _, err := r.credit(resolved(t, resolve.Input{ArtistName: "A, B, C", TrackName: "T"})); err != nil {
			t.Fatal(err)
		}
	})
	got := sqlStrings(t, db, `SELECT c.display_name || '|' || ca.position || '|' || ca.credited_name
		FROM credits c JOIN credit_artists ca ON ca.credit_id = c.id ORDER BY ca.position`)
	want := []string{"A, C|0|A", "A, C|1|C"}
	if !slices.Equal(got, want) {
		t.Fatalf("credit rows %q, want %q", got, want)
	}
}

// TestResolverTracksAndReleases: a track is a song across releases, keyed under its primary artist; a release is
// keyed under its album artist; a listen without a release name has no release (ADR-0009).
func TestResolverTracksAndReleases(t *testing.T) {
	s, db := testStore(t)
	single := resolved(t, resolve.Input{ArtistName: "A", TrackName: "Song", ReleaseName: "Song - Single"})
	album := resolved(t, resolve.Input{
		ArtistName: "A", TrackName: "Song (2011 Remaster)", ReleaseName: "Album",
		ReleaseArtistName: "B, A",
	})
	bare := resolved(t, resolve.Input{ArtistName: "A", TrackName: "Song"})
	withResolver(t, s, func(r *resolver) {
		t1, rel1, err := r.trackAndRelease(single)
		if err != nil {
			t.Fatal(err)
		}
		t2, rel2, err := r.trackAndRelease(album)
		if err != nil {
			t.Fatal(err)
		}
		t3, rel3, err := r.trackAndRelease(bare)
		if err != nil {
			t.Fatal(err)
		}
		if t1.ID != t2.ID || t1.ID != t3.ID || t1.Name != "Song" {
			t.Fatalf("tracks %+v %+v %+v, want one track named Song", t1, t2, t3)
		}
		if rel1 == nil || rel2 == nil || rel1.ID == rel2.ID || rel3 != nil {
			t.Fatalf("releases %+v %+v %+v, want two and none", rel1, rel2, rel3)
		}
	})
	got := sqlStrings(t, db, `SELECT r.title || ' by ' || a.name FROM releases r JOIN artists a ON a.id = r.artist_id ORDER BY r.id`)
	if want := []string{"Song - Single by A", "Album by B"}; !slices.Equal(got, want) {
		t.Fatalf("releases %q, want %q", got, want)
	}
	if n := sqlInt(t, db, "SELECT count(*) FROM tracks WHERE artist_id = (SELECT artist_id FROM artist_keys WHERE key = 'a')"); n != 1 {
		t.Fatalf("A has %d tracks, want 1", n)
	}
}

// TestResolverCompilation: a release is a compilation when a listen resolves its album artist to Various Artists,
// by name or by MBID (ADR-0009); a later listen that does marks an existing release.
func TestResolverCompilation(t *testing.T) {
	s, db := testStore(t)
	byName := resolved(t, resolve.Input{ArtistName: "A", TrackName: "T", ReleaseName: "Hits", ReleaseArtistName: "various artists"})
	plain := resolved(t, resolve.Input{ArtistName: "A", TrackName: "T", ReleaseName: "Mix", ReleaseArtistName: "VA"})
	byMBID := resolved(t, resolve.Input{
		ArtistName: "A", TrackName: "T", ReleaseName: "Mix", ReleaseArtistName: "VA",
		MBArtists: []credits.MBArtist{{CreditName: "VA", MBID: resolve.VariousArtistsMBID}},
	})
	withResolver(t, s, func(r *resolver) {
		for _, res := range []resolve.Resolved{byName, plain} {
			if _, _, err := r.trackAndRelease(res); err != nil {
				t.Fatal(err)
			}
		}
	})
	got := sqlStrings(t, db, `SELECT title || ' ' || is_compilation FROM releases ORDER BY id`)
	if want := []string{"Hits 1", "Mix 0"}; !slices.Equal(got, want) {
		t.Fatalf("releases %q, want %q", got, want)
	}
	withResolver(t, s, func(r *resolver) {
		if _, rel, err := r.trackAndRelease(byMBID); err != nil || !rel.IsCompilation {
			t.Fatalf("the VA-by-MBID listen: %+v, %v", rel, err)
		}
	})
	got = sqlStrings(t, db, `SELECT title || ' ' || is_compilation FROM releases ORDER BY id`)
	if want := []string{"Hits 1", "Mix 1"}; !slices.Equal(got, want) {
		t.Fatalf("releases %q, want %q", got, want)
	}
}

const (
	mbidA   = "0383dadf-2a4e-4d10-a46a-e9e041da8eb3"
	mbidRec = "b1a9c0e9-d987-4042-ae91-78d6a3267d69"
	mbidRG  = "f5093c06-23e3-404f-aeaa-40f72885ee3a"
)

// TestResolverMBIDs: entity_mbids come from their source fields (docs/schema.md): an artist's from its credited
// MBID, a track's from recording_mbid, a release's from release_group_mbid; only canonical MBIDs, each once.
func TestResolverMBIDs(t *testing.T) {
	s, db := testStore(t)
	withMBIDs := resolved(t, resolve.Input{
		ArtistName: "A, B", TrackName: "T", ReleaseName: "R",
		MBArtists: []credits.MBArtist{{CreditName: "A", MBID: mbidA}, {CreditName: "B", MBID: "not-an-mbid"}},
	})
	bare := resolved(t, resolve.Input{ArtistName: "C", TrackName: "U", ReleaseName: "S"})
	ingestOnce := func() {
		withResolver(t, s, func(r *resolver) {
			for _, l := range []struct {
				res      resolve.Resolved
				rec, rgr string
			}{{withMBIDs, mbidRec, mbidRG}, {withMBIDs, mbidRec, mbidRG}, {bare, "", ""}, {bare, "x", "F5093C06-23E3-404F-AEAA-40F72885EE3A"}} {
				if _, err := r.credit(l.res); err != nil {
					t.Fatal(err)
				}
				tr, rel, err := r.trackAndRelease(l.res)
				if err != nil {
					t.Fatal(err)
				}
				if err := r.addMBIDs(tr, rel, l.rec, l.rgr); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	ingestOnce()
	ingestOnce() // a re-ingest adds none
	got := sqlStrings(t, db, `SELECT kind || ' ' || mbid FROM entity_mbids ORDER BY kind, mbid`)
	want := []string{"artist " + mbidA, "release " + mbidRG, "track " + mbidRec}
	if !slices.Equal(got, want) {
		t.Fatalf("entity_mbids %q, want %q", got, want)
	}
}

func TestIsMBID(t *testing.T) {
	for s, want := range map[string]bool{
		mbidA: true, resolve.VariousArtistsMBID: true, "": false, "x": false, "0383DADF-2A4E-4D10-A46A-E9E041DA8EB3": false,
		mbidA + " ": false, "0383dadf2a4e4d10a46ae9e041da8eb3": false, "0383dadf-2a4e-4d10-a46a-e9e041da8eb": false,
		"g383dadf-2a4e-4d10-a46a-e9e041da8eb3": false, "0383dadf-2a4e-4d10-a46a+e9e041da8eb3": false,
	} {
		if got := isMBID(s); got != want {
			t.Errorf("isMBID(%q) = %v", s, got)
		}
	}
}
