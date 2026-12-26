package sqlite_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

func eachPlay(t *testing.T, s *sqlite.Store, r persistence.StatsRange) (out []rewind.Play) {
	t.Helper()
	if err := s.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
		return tx.EachPlay(t.Context(), r, func(p rewind.Play) error { out = append(out, p); return nil })
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// The order is the one they were heard in, whatever the row ids: local_ts, then listened_at (the hour a clock change
// repeats), then recording_msid. Another account's and excluded listens aren't there, nor any outside the range.
func TestEachPlay(t *testing.T) {
	db := catalogFixture(t) // account 1 has a listen at 100, "m"
	exec(t, db,
		`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (2, 1, 'T2', 0), (3, 2, 'T3', 0)`,
		`INSERT INTO listens (id, account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts, track_id,
		   release_id, credit_id, duration_ms, excluded) VALUES
		   (10, 1, 101, 'z', 'A', 'T', 'api', 100, 2, NULL, 1, 7, 0),
		   (11, 1, 101, 'a', 'A', 'T', 'api', 100, 3, 1, 1, NULL, 0),
		   (12, 1, 90, 'z', 'A', 'T', 'api', 100, 1, 1, 1, 1, 0),
		   (13, 1, 50, 'z', 'A', 'T', 'api', 50, 2, 1, 1, 2, 0),
		   (14, 1, 60, 'z', 'A', 'T', 'api', 60, 2, 1, 1, 2, 1),
		   (15, 1, 200, 'z', 'A', 'T', 'api', 200, 2, 1, 1, 3, 0)`)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	all := []rewind.Play{
		{At: 50, Track: 2, Release: 1, Credit: 1, DurationMS: 2},
		{At: 100, Track: 1, Release: 1, Credit: 1, DurationMS: 1},
		{At: 100, Track: 1, Release: 1, Credit: 1},
		{At: 100, Track: 3, Release: 1, Credit: 1},
		{At: 100, Track: 2, Credit: 1, DurationMS: 7},
		{At: 200, Track: 2, Release: 1, Credit: 1, DurationMS: 3},
	}
	if got := eachPlay(t, s, allOfAccount1); !slices.Equal(got, all) {
		t.Errorf("all: %v, want %v", got, all)
	}
	if got := eachPlay(t, s, persistence.StatsRange{AccountID: 1, Start: 100, End: 200}); !slices.Equal(got, all[1:5]) {
		t.Errorf("[100, 200): %v, want %v", got, all[1:5])
	}
	if got := eachPlay(t, s, persistence.StatsRange{AccountID: 3, End: 1 << 40}); got != nil {
		t.Errorf("an account without listens: %v", got)
	}
}

func TestRewindCatalog(t *testing.T) {
	db := catalogFixture(t) // credit 1: artists 1 and 2
	exec(t, db,
		`INSERT INTO artists (id, name, visibility, created_at) VALUES (3, 'H', 1, 0), (4, 'X', 2, 0)`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'H, A', 3, 'H, A')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 3, 'H'), (2, 1, 1, 'A')`,
		`INSERT INTO tracks (id, artist_id, title, visibility, created_at) VALUES (2, 3, 'T', 0, 0), (3, 1, 'U', 1, 0)`,
		`INSERT INTO releases (id, artist_id, title, visibility, created_at) VALUES (2, 1, 'S', 1, 0), (3, 3, 'V', 0, 0)`)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	set := func(ids ...int64) map[int64]struct{} {
		m := map[int64]struct{}{}
		for _, id := range ids {
			m[id] = struct{}{}
		}
		return m
	}
	want := rewind.Catalog{
		Credits:       map[int64][]int64{1: {1, 2}, 2: {3, 1}},
		HiddenArtists: set(3, 4), HiddenReleases: set(2, 3), HiddenTracks: set(2, 3), // also those filed under a hidden artist
	}
	if err := s.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
		got, err := tx.Catalog(t.Context(), rewind.MaxBytes)
		if err != nil {
			return err
		}
		want.Bytes = got.Bytes
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%+v, want %+v", got, want)
		}
		// Bytes is what it counted against the bound.
		if _, err := tx.Catalog(t.Context(), got.Bytes); err != nil {
			t.Errorf("with its own size: %v", err)
		}
		if _, err := tx.Catalog(t.Context(), got.Bytes-1); !errors.Is(err, rewind.ErrTooLarge) {
			t.Errorf("with a byte less: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// An import can credit a thousand artists per listen: the catalog is read row by row, and only until it is too large.
func TestRewindCatalogIsBounded(t *testing.T) {
	db := catalogFixture(t)
	exec(t, db,
		`WITH RECURSIVE n(i) AS (SELECT 10 UNION ALL SELECT i+1 FROM n WHERE i < 1009) INSERT INTO artists (id, name, visibility, created_at) SELECT i, 'x'||i, 1, 0 FROM n`,
		`WITH RECURSIVE n(i) AS (SELECT 10 UNION ALL SELECT i+1 FROM n WHERE i < 209) INSERT INTO credits (id, raw_name, primary_artist_id, display_name) SELECT i, 'x'||i, 10, 'x' FROM n`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) SELECT c.id, a.id, a.id, 'x' FROM credits c, artists a WHERE c.id >= 10 AND a.id >= 10`)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	const rows = 200 * 1000 * 8 // bytes that the artists of the credits take at least
	read := func(maxBytes int) (alloc uint64, err error) {
		err = s.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := tx.Catalog(t.Context(), maxBytes)
			runtime.ReadMemStats(&after)
			alloc = after.TotalAlloc - before.TotalAlloc
			return err
		})
		return alloc, err
	}
	if _, err := read(2 * rows); err != nil {
		t.Errorf("within the bound: %v", err)
	}
	for _, maxBytes := range []int{rows / 100, rows + 15_000} { // among the credits, and among the hidden artists
		if _, err := read(maxBytes); !errors.Is(err, rewind.ErrTooLarge) || !errors.Is(err, errs.ErrUnavailable) {
			t.Errorf("%d bytes: %v", maxBytes, err)
		}
	}
	full, _ := read(2 * rows)
	early, _ := read(rows / 100)
	if early > full/20 {
		t.Errorf("a catalog that is too large took %d bytes, a whole one %d", early, full)
	}
}

// The credits share arrays of 1,024 artists; what is left over of one, when the next credit doesn't fit, counts too.
func TestRewindCatalogCountsWhatItDoesntUse(t *testing.T) {
	db := catalogFixture(t)
	exec(t, db,
		`WITH RECURSIVE n(i) AS (SELECT 10 UNION ALL SELECT i+1 FROM n WHERE i < 522) INSERT INTO artists (id, name, created_at) SELECT i, 'x'||i, 0 FROM n`,
		`WITH RECURSIVE n(i) AS (SELECT 10 UNION ALL SELECT i+1 FROM n WHERE i < 109) INSERT INTO credits (id, raw_name, primary_artist_id, display_name) SELECT i, 'x'||i, 10, 'x' FROM n`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) SELECT c.id, a.id, a.id, 'x' FROM credits c, artists a WHERE c.id >= 10 AND a.id >= 10`)
	err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
		_, err := tx.Catalog(t.Context(), 100*700*8) // the 100 credits of 513 artists, but not their arrays
		return err
	})
	if !errors.Is(err, rewind.ErrTooLarge) {
		t.Errorf("%v", err)
	}
}

// What Describe says of an entity is what a top list says of it, hidden ones included.
func TestDescribe(t *testing.T) {
	db := catalogFixture(t) // listen 1 of account 1: track 1 "T" and release 1 "R", both by A, credited to A and B
	exec(t, db,
		`UPDATE tracks SET visibility = 1`, `UPDATE artists SET visibility = 1 WHERE id = 2`, `UPDATE releases SET is_compilation = 1`,
		`INSERT INTO release_covers (release_id, mbid) VALUES (1, 'cover')`,
		`INSERT INTO track_covers (track_id, release_id) VALUES (1, 1)`,
		`INSERT INTO artist_covers (artist_id, release_id) VALUES (1, 1)`)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	if err := s.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
		for kind, want := range map[persistence.Kind]map[int64]persistence.ChartEntry{
			persistence.KindArtist:  {1: {ID: 1, Name: "A", CoverMBID: "cover"}, 2: {ID: 2, Name: "B"}},
			persistence.KindRelease: {1: {ID: 1, Name: "R", ArtistID: 1, ArtistName: "A", Compilation: true, CoverMBID: "cover"}},
			persistence.KindTrack: {1: {
				ID: 1, Name: "T", ArtistID: 1, ArtistName: "A", CoverMBID: "cover",
				Credit: []persistence.CreditedArtist{{ID: 1, Name: "A"}, {ID: 2, Name: "B", Hidden: true}},
			}},
		} {
			got, err := tx.Describe(t.Context(), kind, allOfAccount1, slices.Collect(maps.Keys(want)))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %+v, %v; want %+v", kind, got, err, want)
			}
			if got, err := tx.Describe(t.Context(), kind, allOfAccount1, nil); err != nil || len(got) != 0 {
				t.Errorf("%s, none asked: %+v, %v", kind, got, err)
			}
			if _, err := tx.Describe(t.Context(), kind, allOfAccount1, []int64{1, 99}); err == nil {
				t.Errorf("%s: no error for an id that isn't there", kind)
			}
			canceled, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := tx.Describe(canceled, kind, allOfAccount1, []int64{1}); !errors.Is(err, context.Canceled) {
				t.Errorf("%s, canceled: %v", kind, err)
			}
		}
		if _, err := tx.Describe(t.Context(), "genre", allOfAccount1, []int64{1}); err == nil {
			t.Error("no error for an unknown kind")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// More entities than a statement may have variables (32,766): only an import that is made for it has so many equals.
func TestDescribeOfMany(t *testing.T) {
	const n = 40_000
	db := catalogFixture(t)
	exec(t, db, fmt.Sprintf(`WITH RECURSIVE ids(id) AS (SELECT 1000 UNION ALL SELECT id + 1 FROM ids WHERE id < %d)
		INSERT INTO artists (id, name, created_at) SELECT id, 'N' || id, 0 FROM ids`, 1000+n-1))
	var ids []int64
	for id := range int64(n) {
		ids = append(ids, 1000+id)
	}
	if err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
		got, err := tx.Describe(t.Context(), persistence.KindArtist, allOfAccount1, ids)
		if err != nil || len(got) != n || got[1000].Name != "N1000" || got[1000+n-1].Name != fmt.Sprintf("N%d", 1000+n-1) {
			t.Errorf("%d entities, %v", len(got), err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// A listen written while a snapshot is read, and its generation, show only in the next one.
func TestRewindSnapshotIsOne(t *testing.T) {
	db := catalogFixture(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	count := func(tx persistence.RewindTx) (n int) {
		if err := tx.EachPlay(t.Context(), allOfAccount1, func(rewind.Play) error { n++; return nil }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for i, want := range []int{1, 2} {
		_ = s.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
			first := count(tx)
			if err := s.Write(t.Context(), func(w persistence.Tx) error { w.StatsChanged(); return nil }); err != nil {
				t.Error(err)
			}
			if gen, err := tx.DBGeneration(t.Context()); err != nil || gen != int64(i) {
				t.Errorf("snapshot %d: generation %d, %v", i, gen, err)
			}
			exec(t, db, `INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
				track_id, credit_id) SELECT 1, 300 + COUNT(*), 'm', 'A', 'T', 'api', 300, 1, 1 FROM listens`)
			if second := count(tx); first != want || second != want {
				t.Errorf("snapshot %d: %d, then %d listens, want %d", i, first, second, want)
			}
			return nil
		})
	}
}

func TestRewindErrors(t *testing.T) {
	s := sqlite.NewStore(catalogFixture(t), sqlite.EmbeddedMigrations())
	stop := errors.New("stop")
	if err := s.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
		return tx.EachPlay(t.Context(), allOfAccount1, func(rewind.Play) error { return stop })
	}); !errors.Is(err, stop) {
		t.Errorf("the callback's error: %v", err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.RewindSnapshot(canceled, func(persistence.RewindTx) error { return nil }); !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), "sqlite: rewind: ") {
		t.Errorf("a canceled snapshot: %v", err)
	}
	if err := s.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
		if _, err := tx.DBGeneration(canceled); !errors.Is(err, context.Canceled) {
			t.Errorf("a canceled generation: %v", err)
		}
		if _, err := tx.Catalog(canceled, rewind.MaxBytes); !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), "sqlite: rewind: ") {
			t.Errorf("a canceled catalog: %v", err)
		}
		if err := tx.EachPlay(canceled, allOfAccount1, func(rewind.Play) error { return nil }); !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), "sqlite: rewind: ") {
			t.Errorf("a canceled scan: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
