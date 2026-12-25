package sqlite_test

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/pressly/goose/v3"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

const coverMBID = "aaaaaaaa-0000-4000-8000-000000000001"

// coveredFixture is catalogFixture with a cover for its release, its track and its artist, and no listens, so that the
// entities can go.
func coveredFixture(t *testing.T) *sqlite.DB {
	t.Helper()
	db := catalogFixture(t)
	exec(t, db,
		`DELETE FROM listens`,
		`INSERT INTO release_covers (release_id, mbid) VALUES (1, '`+coverMBID+`')`,
		`INSERT INTO track_covers (track_id, release_id) VALUES (1, 1)`,
		`INSERT INTO artist_covers (artist_id, release_id) VALUES (1, 1)`,
	)
	return db
}

// ADR-0003, ADR-0022: covers are owned rows. They go with their entity, and a track or an artist whose cover comes from a
// release that goes, or that loses its own, has none either; the entities themselves stay.
func TestCoversGoWithTheirEntities(t *testing.T) {
	for name, tc := range map[string]struct {
		do                       string
		releases, tracks, artist int // covers left
	}{
		"the release goes":            {`DELETE FROM releases WHERE id = 1`, 0, 0, 0},
		"the release loses its cover": {`DELETE FROM release_covers`, 0, 0, 0},
		"the track goes":              {`DELETE FROM tracks WHERE id = 1`, 1, 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			db := coveredFixture(t)
			exec(t, db, tc.do)
			got := []int{count(t, db, "release_covers"), count(t, db, "track_covers"), count(t, db, "artist_covers")}
			if want := []int{tc.releases, tc.tracks, tc.artist}; !slices.Equal(got, want) {
				t.Errorf("covers left (release, track, artist) = %v, want %v", got, want)
			}
			if n := count(t, db, "artists"); n != 2 {
				t.Errorf("%d artists, want both", n)
			}
		})
	}
	t.Run("the artist goes", func(t *testing.T) {
		db := coveredFixture(t)
		exec(t, db, `INSERT INTO artists (id, name, created_at) VALUES (3, 'C', 0)`,
			`INSERT INTO artist_covers (artist_id, release_id) VALUES (3, 1)`, `DELETE FROM artists WHERE id = 3`)
		if n := count(t, db, "artist_covers"); n != 1 {
			t.Errorf("%d artist covers, want only artist 1's", n)
		}
	})
}

func TestACoverNeedsItsEntityAndARelease(t *testing.T) {
	db := coveredFixture(t)
	exec(t, db, `INSERT INTO releases (id, artist_id, title, created_at) VALUES (2, 1, 'No cover', 0)`)
	for _, q := range []string{
		`INSERT INTO release_covers (release_id, mbid) VALUES (9, '` + coverMBID + `')`,
		`INSERT INTO release_covers (release_id, mbid) VALUES (1, '` + coverMBID + `')`, // one cover each
		`INSERT INTO track_covers (track_id, release_id) VALUES (9, 1)`,
		`INSERT INTO artist_covers (artist_id, release_id) VALUES (9, 1)`,
		`INSERT INTO artist_covers (artist_id, release_id) VALUES (2, 2)`, // a release without a cover
	} {
		if _, err := db.Write.ExecContext(t.Context(), q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}

// TestCoversMigration: 00006 adds the empty cover tables to a filled database of v0.1.0 (schema 5) and leaves everything
// else as it was; down removes them again.
func TestCoversMigration(t *testing.T) {
	v5 := fstest.MapFS{}
	all := sqlite.EmbeddedMigrations()
	names, err := fs.Glob(all, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if v, err := goose.NumericComponent(name); err != nil || v > 5 {
			continue
		}
		data, err := fs.ReadFile(all, name)
		if err != nil {
			t.Fatal(err)
		}
		v5[name] = &fstest.MapFile{Data: data}
	}
	db := openTemp(t)
	if err := sqlite.Migrate(t.Context(), db, v5); err != nil {
		t.Fatal(err)
	}
	fillCatalog(t, db)
	before := schemaNames(t, db, "table")
	if err := sqlite.Migrate(t.Context(), db, all); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{
		"listens": 2, "tracks": 1, "releases": 1, "release_covers": 0, "track_covers": 0, "artist_covers": 0,
	} {
		if n := count(t, db, table); n != want {
			t.Errorf("after up: %d rows in %s, want %d", n, table, want)
		}
	}
	exec(t, db, `INSERT INTO release_covers (release_id, mbid) VALUES (1, '`+coverMBID+`')`,
		`INSERT INTO track_covers (track_id, release_id) VALUES (1, 1)`)

	p, err := goose.NewProvider(goose.DialectSQLite3, db.Write, all)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(t.Context(), 5); err != nil {
		t.Fatal(err)
	}
	if got := schemaNames(t, db, "table"); !slices.Equal(got, before) {
		t.Errorf("tables after down:\n got %v\nwant %v", got, before)
	}
	if n := count(t, db, "listens"); n != 2 {
		t.Errorf("after down: %d listens, want 2", n)
	}
}
