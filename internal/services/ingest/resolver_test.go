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
