package sqlite_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

const (
	mbid1 = "11111111-1111-4111-8111-111111111111"
	mbid2 = "22222222-2222-4222-8222-222222222222"
)

// cleanupFixture is catalogFixture with MBIDs: track 1 and release 1 each carry mbid1 (a listen's) and mbid2 (no
// listen's); artist 1 carries mbid1 (credit 1 lends it) and mbid2 (no credit's), artist 2 mbid2 (no credit's).
func cleanupFixture(t *testing.T) (*sqlite.DB, *sqlite.Store) {
	t.Helper()
	db := catalogFixture(t)
	exec(t, db,
		`UPDATE listens SET recording_mbid = '`+mbid1+`', release_group_mbid = '`+mbid1+`'`,
		`UPDATE credit_artists SET mbid = '`+mbid1+`' WHERE artist_id = 1`,
		`INSERT INTO entity_mbids (kind, entity_id, mbid) VALUES
		   ('track', 1, '`+mbid1+`'), ('track', 1, '`+mbid2+`'), ('release', 1, '`+mbid1+`'), ('release', 1, '`+mbid2+`'),
		   ('artist', 1, '`+mbid1+`'), ('artist', 1, '`+mbid2+`'), ('artist', 2, '`+mbid2+`')`)
	return db, sqlite.NewStore(db, sqlite.EmbeddedMigrations())
}

func cleanUp(t *testing.T, s *sqlite.Store, touched persistence.Touched) persistence.Cleaned {
	t.Helper()
	var n persistence.Cleaned
	inTx(t, s, func(tx persistence.Tx) {
		var err error
		if n, err = tx.CleanUp(t.Context(), touched); err != nil {
			t.Fatal(err)
		}
	})
	return n
}

func mbids(t *testing.T, db *sqlite.DB) []string {
	t.Helper()
	return queryStrings(t, db, "SELECT kind || ' ' || entity_id || ' ' || substr(mbid, 1, 1) FROM entity_mbids ORDER BY 1")
}

var everything = persistence.Touched{Credits: []int64{1}, Tracks: []int64{1}, Releases: []int64{1}, Artists: []int64{1, 2}}

// TestCleanUpKeepsUsed: an entity used by a listen of any account, a dormant one's included, stays; the touched
// ones that stay lose the MBIDs no listen or credit carries.
func TestCleanUpKeepsUsed(t *testing.T) {
	db, s := cleanupFixture(t)
	exec(t, db, "DELETE FROM listens WHERE account_id = 1") // account 2 (dormant) still has listen 2
	if n := cleanUp(t, s, everything); n != (persistence.Cleaned{}) {
		t.Fatalf("deleted %+v, want nothing", n)
	}
	for table, want := range map[string]int{"credits": 1, "tracks": 1, "releases": 1, "artists": 2} {
		if got := count(t, db, table); got != want {
			t.Errorf("%s: %d rows, want %d", table, got, want)
		}
	}
	if got, want := mbids(t, db), []string{"artist 1 1", "release 1 1", "track 1 1"}; !slices.Equal(got, want) {
		t.Fatalf("entity_mbids %q, want %q", got, want)
	}
}

// TestCleanUpOnlyTouched: an untouched entity keeps its MBIDs, even ones no listen carries.
func TestCleanUpOnlyTouched(t *testing.T) {
	db, s := cleanupFixture(t)
	cleanUp(t, s, persistence.Touched{Tracks: []int64{1}})
	want := []string{"artist 1 1", "artist 1 2", "artist 2 2", "release 1 1", "release 1 2", "track 1 1"}
	if got := mbids(t, db); !slices.Equal(got, want) {
		t.Fatalf("entity_mbids %q, want %q", got, want)
	}
}

// TestCleanUpDeletesOrphans: touched entities without listens go with their keys, credit artists and MBIDs, and
// so do the artists they leave unused.
func TestCleanUpDeletesOrphans(t *testing.T) {
	db, s := cleanupFixture(t)
	exec(t, db, "DELETE FROM listens")
	if n, want := cleanUp(t, s, persistence.Touched{Credits: []int64{1}, Tracks: []int64{1}, Releases: []int64{1}}),
		(persistence.Cleaned{Credits: 1, Tracks: 1, Releases: 1, Artists: 2}); n != want {
		t.Fatalf("deleted %+v, want %+v", n, want)
	}
	for _, table := range []string{
		"credits", "credit_artists", "tracks", "track_keys", "releases", "release_keys",
		"artists", "artist_keys", "entity_mbids",
	} {
		if got := count(t, db, table); got != 0 {
			t.Errorf("%s: %d rows left", table, got)
		}
	}
}

// TestCleanUpKeepsKeyScopes: an artist that only scopes a key (after a merge moved the track away) stays: the key
// still routes its listens.
func TestCleanUpKeepsKeyScopes(t *testing.T) {
	db, s := cleanupFixture(t)
	exec(t, db,
		`INSERT INTO artists (id, name, created_at) VALUES (3, 'C', 0)`,
		`INSERT INTO track_keys (scope_artist_id, key, track_id) VALUES (3, 't', 1)`,
		`INSERT INTO release_keys (scope_artist_id, key, release_id) VALUES (2, 'r2', 1)`)
	if n := cleanUp(t, s, persistence.Touched{Artists: []int64{2, 3}}); n != (persistence.Cleaned{}) {
		t.Fatalf("deleted %+v, want nothing", n)
	}
	exec(t, db, "DELETE FROM listens")
	if n := cleanUp(t, s, persistence.Touched{Tracks: []int64{1}}); n != (persistence.Cleaned{Tracks: 1, Artists: 1}) {
		t.Fatalf("deleted %+v: the track and artist 3, which scoped only its key", n)
	}
	if got := count(t, db, "artists"); got != 2 {
		t.Fatalf("%d artists left, want 2 (1 owns release 1, 2 scopes one of its keys)", got)
	}
}

// Deleting an unused artist reads only what names it, not every credit, track and release: a sync can orphan thousands
// at once. That holds for the check that it is unused and for the foreign key checks of the delete.
func TestUnusedArtistsAreFoundByIndex(t *testing.T) {
	db := catalogFixture(t)
	for _, c := range []struct{ table, column string }{
		{"credits", "primary_artist_id"},
		{"credit_artists", "artist_id"},
		{"tracks", "artist_id"},
		{"releases", "artist_id"},
		{"artist_keys", "artist_id"},
		{"track_keys", "scope_artist_id"},
		{"release_keys", "scope_artist_id"},
	} {
		steps := planSteps(t, db, "SELECT 1 FROM "+c.table+" WHERE "+c.column+" = ?", 1)
		if len(steps) != 1 || !strings.HasPrefix(steps[0], "SEARCH ") {
			t.Errorf("%s by %s: %q, want an index", c.table, c.column, steps)
		}
	}
}
