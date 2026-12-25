package sqlite_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.CoverStore = (*sqlite.Store)(nil)

const (
	coverA = "aaaaaaaa-0000-4000-8000-00000000000a"
	coverB = "bbbbbbbb-0000-4000-8000-00000000000b"
)

// coverCatalog: artists 1 (shown), 2 (hidden); releases 1 and 2 of artist 1 (2 is hidden), 3 of artist 2, 4 of artist 1
// without a cover; tracks 1 and 2 of artist 1. listen adds one of account 1 unless told otherwise.
func coverCatalog(t *testing.T) (db *sqlite.DB, listen func(account, at, track int64, release any, caa string, excluded int)) {
	t.Helper()
	db = migrated(t)
	exec(t, db,
		`INSERT INTO accounts (id, lb_username, created_at, is_current) VALUES (1, 'a', 0, 1), (2, 'b', 0, 0)`,
		`INSERT INTO artists (id, name, visibility, created_at) VALUES (1, 'A', 0, 0), (2, 'B', 1, 0)`,
		`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (1, 1, 'T1', 0), (2, 1, 'T2', 0)`,
		`INSERT INTO releases (id, artist_id, title, visibility, created_at) VALUES
		   (1, 1, 'R1', 0, 0), (2, 1, 'R2', 1, 0), (3, 2, 'R3', 0, 0), (4, 1, 'R4', 0, 0)`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (1, 'A', 1, 'A')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (1, 0, 1, 'A')`,
	)
	n := 0
	return db, func(account, at, track int64, release any, caa string, excluded int) {
		t.Helper()
		n++
		if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO listens (account_id, listened_at, recording_msid,
			artist_name, track_name, origin, local_ts, track_id, release_id, credit_id, caa_release_mbid, excluded)
			VALUES (?, ?, ?, 'A', 'T', 'api', ?, ?, ?, 1, nullif(?, ''), ?)`,
			account, at, fmt.Sprint(n), at+3600, track, release, caa, excluded); err != nil {
			t.Fatal(err)
		}
	}
}

// covers collects EachCover's rows as text.
func covers(t *testing.T, s *sqlite.Store, kind persistence.Kind) []string {
	t.Helper()
	var out []string
	if err := s.EachCover(t.Context(), kind, 1, func(r persistence.CoverRow) error {
		out = append(out, fmt.Sprintf("%d: %s from %d, %d plays, first %d, hidden %v, current %v",
			r.EntityID, r.MBID[:1], r.ReleaseID, r.Plays, r.FirstHeard, r.Hidden, r.Current))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	slices.SortStableFunc(out, func(a, b string) int { // the entities come in order, their rows in any
		if a[0] != b[0] {
			return 0
		}
		return slices.Compare([]byte(a), []byte(b))
	})
	return out
}

func equal(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// ADR-0022: what a cover is chosen from. Only the account's counted listens count; a release's candidates are the MBIDs
// its listens name, a track's and an artist's the releases that have a cover, hidden ones marked.
func TestEachCover(t *testing.T) {
	db, listen := coverCatalog(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	listen(1, 200, 1, 1, coverA, 0)
	listen(1, 100, 1, 1, coverA, 0)
	listen(1, 300, 2, 1, coverB, 0)
	listen(1, 400, 1, 1, coverB, 1) // excluded
	listen(1, 401, 1, 1, coverB, 2) // excluded by an entity
	listen(2, 402, 1, 1, coverB, 0) // another account's
	listen(1, 500, 1, 2, coverB, 0)
	listen(1, 600, 2, 3, coverB, 0)
	listen(1, 700, 2, 4, "", 0)
	listen(1, 701, 2, 4, "short", 0) // can't be an MBID
	listen(1, 800, 2, nil, coverB, 0)

	equal(t, "releases", covers(t, s, persistence.KindRelease), []string{
		"1: a from 1, 2 plays, first 3700, hidden false, current false",
		"1: b from 1, 1 plays, first 3900, hidden false, current false",
		"2: b from 2, 1 plays, first 4100, hidden false, current false",
		"3: b from 3, 1 plays, first 4200, hidden false, current false",
	})
	equal(t, "tracks before a release has a cover", covers(t, s, persistence.KindTrack), nil)

	if err := s.ReplaceCovers(t.Context(), persistence.KindRelease, []persistence.CoverChange{
		{EntityID: 1, MBID: coverA}, {EntityID: 2, MBID: coverB}, {EntityID: 3, MBID: coverB},
	}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(
		s.ReplaceCovers(t.Context(), persistence.KindTrack, []persistence.CoverChange{{EntityID: 1, ReleaseID: 1}}),
		s.ReplaceCovers(t.Context(), persistence.KindArtist, []persistence.CoverChange{{EntityID: 2, ReleaseID: 1}}),
	); err != nil {
		t.Fatal(err)
	}
	equal(t, "releases with their current ones", covers(t, s, persistence.KindRelease), []string{
		"1: a from 1, 0 plays, first 0, hidden false, current true",
		"1: a from 1, 2 plays, first 3700, hidden false, current false",
		"1: b from 1, 1 plays, first 3900, hidden false, current false",
		"2: b from 2, 0 plays, first 0, hidden false, current true",
		"2: b from 2, 1 plays, first 4100, hidden false, current false",
		"3: b from 3, 0 plays, first 0, hidden false, current true",
		"3: b from 3, 1 plays, first 4200, hidden false, current false",
	})
	equal(t, "tracks", covers(t, s, persistence.KindTrack), []string{
		"1: a from 1, 0 plays, first 0, hidden false, current true",
		"1: a from 1, 2 plays, first 3700, hidden false, current false",
		"1: b from 2, 1 plays, first 4100, hidden true, current false", // a hidden release
		"2: a from 1, 1 plays, first 3900, hidden false, current false",
		"2: b from 3, 1 plays, first 4200, hidden true, current false", // filed under a hidden artist
	})
	equal(t, "artists", covers(t, s, persistence.KindArtist), []string{
		"1: a from 1, 3 plays, first 3700, hidden false, current false",
		"1: b from 2, 1 plays, first 4100, hidden true, current false",
		"2: a from 1, 0 plays, first 0, hidden false, current true", // no candidate any more, still listed
		"2: b from 3, 1 plays, first 4200, hidden true, current false",
	})
}

func TestEachCoverStopsAtAnErrorAndRefusesAnotherKind(t *testing.T) {
	db, listen := coverCatalog(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	listen(1, 100, 1, 1, coverA, 0)
	listen(1, 200, 1, 2, coverA, 0)
	boom, calls := errors.New("boom"), 0
	if err := s.EachCover(t.Context(), persistence.KindRelease, 1, func(persistence.CoverRow) error {
		calls++
		return boom
	}); !errors.Is(err, boom) || calls != 1 {
		t.Fatalf("%v after %d calls, want fn's error after 1", err, calls)
	}
	if err := s.EachCover(t.Context(), "x", 1, func(persistence.CoverRow) error { return nil }); err == nil {
		t.Fatal("an unknown kind: no error")
	}
	if err := s.ReplaceCovers(t.Context(), "x", []persistence.CoverChange{{EntityID: 1}}); err == nil {
		t.Fatal("replacing an unknown kind: no error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.EachCover(ctx, persistence.KindRelease, 1, func(persistence.CoverRow) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("a canceled read: %v", err)
	}
}

// A replacement sets, changes and removes covers in one transaction, which bumps db_generation once: the charts carry them
// (ADR-0013). Without changes it writes nothing.
func TestReplaceCovers(t *testing.T) {
	db, _ := coverCatalog(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	replace := func(kind persistence.Kind, changes ...persistence.CoverChange) {
		t.Helper()
		if err := s.ReplaceCovers(t.Context(), kind, changes); err != nil {
			t.Fatal(err)
		}
	}
	replace(persistence.KindRelease, persistence.CoverChange{EntityID: 1, MBID: coverA}, persistence.CoverChange{EntityID: 4, MBID: coverA})
	if g := generation(t, s); g != 1 {
		t.Fatalf("generation %d after one replacement, want 1", g)
	}
	replace(persistence.KindTrack, persistence.CoverChange{EntityID: 1, ReleaseID: 1}, persistence.CoverChange{EntityID: 2, ReleaseID: 4})
	replace(persistence.KindArtist, persistence.CoverChange{EntityID: 1, ReleaseID: 1})

	// Another cover for release 1 leaves what points at the release alone; release 4's going takes track 2's along.
	replace(persistence.KindRelease, persistence.CoverChange{EntityID: 1, MBID: coverB}, persistence.CoverChange{EntityID: 4})
	equal(t, "releases", queryStrings(t, db, `SELECT release_id || ' ' || mbid FROM release_covers`), []string{"1 " + coverB})
	equal(t, "tracks", queryStrings(t, db, `SELECT track_id || ' ' || release_id FROM track_covers`), []string{"1 1"})
	equal(t, "artists", queryStrings(t, db, `SELECT artist_id || ' ' || release_id FROM artist_covers`), []string{"1 1"})

	replace(persistence.KindRelease, persistence.CoverChange{EntityID: 4, MBID: coverA})
	replace(persistence.KindTrack, persistence.CoverChange{EntityID: 1, ReleaseID: 4})
	replace(persistence.KindArtist, persistence.CoverChange{EntityID: 1})
	equal(t, "tracks", queryStrings(t, db, `SELECT track_id || ' ' || release_id FROM track_covers`), []string{"1 4"})
	equal(t, "artists", queryStrings(t, db, `SELECT artist_id || ' ' || release_id FROM artist_covers`), nil)

	before := generation(t, s)
	replace(persistence.KindRelease)
	if g := generation(t, s); g != before {
		t.Fatalf("no changes: generation %d, want %d", g, before)
	}
	// All or nothing.
	if err := s.ReplaceCovers(t.Context(), persistence.KindTrack, []persistence.CoverChange{
		{EntityID: 2, ReleaseID: 4}, {EntityID: 99, ReleaseID: 4},
	}); err == nil {
		t.Fatal("a cover for a track that doesn't exist: no error")
	}
	equal(t, "after a failed one", queryStrings(t, db, `SELECT track_id || ' ' || release_id FROM track_covers`), []string{"1 4"})
	if g := generation(t, s); g != before {
		t.Fatalf("a failed replacement: generation %d, want %d", g, before)
	}
}

// With the statistics of 1M listens, SQLite would read a track's listens through an index without their release: 1.8 s
// instead of 0.5 s (ADR-0013). The query names the one that has every column.
func TestTrackCoversReadACoveringIndex(t *testing.T) {
	db := migrated(t)
	exec(t, db,
		`ANALYZE`,
		`DELETE FROM sqlite_stat1`,
		`INSERT INTO sqlite_stat1 (tbl, idx, stat) VALUES
		   ('listens', 'listens_track', '1000000 1000000 27 21 1 1 1'),
		   ('listens', 'listens_credit', '1000000 1000000 117 1 1 1'),
		   ('listens', 'listens_release', '1000000 1000000 89 1 1 1'),
		   ('listens', 'listens_stats', '1000000 1000000 1 1 1 1 1 1'),
		   ('listens', 'sqlite_autoindex_listens_1', '1000000 1000000 1 1')`,
		`ANALYZE sqlite_schema`, // loads them
	)
	steps := planSteps(t, db, sqlite.CoverRows(persistence.KindTrack), 1)
	if !slices.Contains(steps, "SEARCH listens USING COVERING INDEX listens_stats (account_id=?)") {
		t.Errorf("the plan reads the listens another way: %q", steps)
	}
}
