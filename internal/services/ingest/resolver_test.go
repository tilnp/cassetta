package ingest

import (
	"testing"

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
