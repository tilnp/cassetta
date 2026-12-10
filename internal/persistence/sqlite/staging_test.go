package sqlite_test

import (
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.StagingStore = (*sqlite.Store)(nil)

func staged(ts int64, msid, artist string) persistence.StagedListen {
	return persistence.StagedListen{ListenedAt: ts, RecordingMSID: msid, ArtistName: artist, TrackName: "T"}
}

// readStaged reads a run's staged listens in chunks of 2 inside a transaction.
func readStaged(t *testing.T, s *sqlite.Store, run int64) []persistence.StagedListen {
	t.Helper()
	var out []persistence.StagedListen
	inTx(t, s, func(tx persistence.Tx) {
		afterTS, afterMSID := int64(math.MinInt64), ""
		for {
			chunk, err := tx.StagedListens(t.Context(), run, afterTS, afterMSID, 2)
			if err != nil {
				t.Fatal(err)
			}
			if len(chunk) == 0 {
				return
			}
			out = append(out, chunk...)
			last := chunk[len(chunk)-1]
			afterTS, afterMSID = last.ListenedAt, last.RecordingMSID
		}
	})
	return out
}

// A staged listen keeps every column as given; staged again, it takes the later copy's columns. Reading goes in
// (listened_at, msid) order, chunk by chunk, and only the run's own.
func TestStageAndReadListens(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	a, _ := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	run, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncFull, persistence.SyncRunning, time.Unix(10, 0))
	other, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncFull, persistence.SyncRunning, time.Unix(10, 0))
	full := persistence.StagedListen{
		ListenedAt: 300, RecordingMSID: "c", InsertedAt: 301, ArtistName: "A", TrackName: "T", ReleaseName: "R",
		ReleaseArtistName: "RA", ArtistNames: `["A"]`, ReleaseGroupMBID: "rg", DurationMS: 1000,
		Mapping: persistence.MappingColumns{
			RecordingMBID: "rec", ReleaseMBID: "rel", CAAReleaseMBID: "caa",
			ArtistMBIDs: `["a"]`, MBArtists: `[{}]`,
		},
	}
	if err := s.StageListens(ctx, run, []persistence.StagedListen{full, staged(200, "b", "B"), staged(100, "a", "A"), staged(100, "0", "A")}); err != nil {
		t.Fatal(err)
	}
	if err := s.StageListens(ctx, other, []persistence.StagedListen{staged(100, "a", "X")}); err != nil {
		t.Fatal(err)
	}
	remapped := staged(200, "b", "B")
	remapped.Mapping.RecordingMBID = "new"
	if err := s.StageListens(ctx, run, []persistence.StagedListen{remapped}); err != nil {
		t.Fatal(err)
	}
	got := readStaged(t, s, run)
	want := []persistence.StagedListen{staged(100, "0", "A"), staged(100, "a", "A"), remapped, full}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("staged\n got %+v\nwant %+v", got, want)
	}
}

// ClearStaging empties one run; ClearStaleStaging empties every run that isn't running.
func TestClearStaging(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	a, _ := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	running, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncFull, persistence.SyncRunning, time.Unix(10, 0))
	done, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncFull, persistence.SyncRunning, time.Unix(10, 0))
	cleared, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncRange, persistence.SyncRunning, time.Unix(10, 0))
	for _, r := range []int64{running, done, cleared} {
		if err := s.StageListens(ctx, r, []persistence.StagedListen{staged(1, "a", "A"), staged(2, "b", "B")}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ClearStaging(ctx, cleared); err != nil {
		t.Fatal(err)
	}
	if got := readStaged(t, s, cleared); len(got) != 0 {
		t.Fatalf("a cleared run keeps %d", len(got))
	}
	if err := s.FinishSyncRun(ctx, done, persistence.SyncFailed, "internal", persistence.SyncCounts{}, nil, time.Unix(20, 0)); err != nil {
		t.Fatal(err)
	}
	n, err := s.ClearStaleStaging(ctx)
	if err != nil || n != 2 {
		t.Fatalf("ClearStaleStaging = %d, %v; want 2", n, err)
	}
	if len(readStaged(t, s, running)) != 2 || len(readStaged(t, s, done)) != 0 {
		t.Fatal("the running run lost its staging, or the finished one kept it")
	}
	inTx(t, s, func(tx persistence.Tx) {
		if err := tx.ClearStaging(t.Context(), running); err != nil {
			t.Fatal(err)
		}
	})
	if len(readStaged(t, s, running)) != 0 {
		t.Fatal("ClearStaging in a transaction kept rows")
	}
}

// A run's vanished listens are the account's stored listens in [from, to) that it didn't stage: another account's,
// another run's staging and listens outside the range don't count (ADR-0017).
func TestVanishedListens(t *testing.T) {
	db := catalogFixture(t) // accounts 1 and 2 with a listen at 100 each; run 1 (account 1) stages (100, m)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`INSERT INTO listens (id, account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		   track_id, credit_id) VALUES
		   (10, 1, 100, 'x', 'A', 'T', 'api', 100, 1, 1),
		   (11, 1, 200, 'm', 'A', 'T', 'api', 200, 1, 1),
		   (12, 1, 300, 'm', 'A', 'T', 'api', 300, 1, 1),
		   (13, 1,  50, 'm', 'A', 'T', 'api',  50, 1, 1),
		   (14, 2, 200, 'n', 'A', 'T', 'api', 200, 1, 1)`,
		`INSERT INTO sync_runs (id, account_id, mode, status, started_at) VALUES (2, 1, 'range', 'running', 0)`,
		`INSERT INTO staging_listens (run_id, listened_at, recording_msid, artist_name, track_name)
		   VALUES (1, 200, 'm', 'A', 'T'), (2, 100, 'x', 'A', 'T')`,
	)
	type want struct {
		from, to        int64
		stored, missing int64
		ids             []int64
	}
	for _, c := range []want{
		{0, math.MaxInt64, 5, 3, []int64{10, 12, 13}}, // a full sync: every listen of account 1
		{100, 300, 3, 1, []int64{10}},                 // to is exclusive: 300 is outside
		{100, 301, 4, 2, []int64{10, 12}},
		{400, 500, 0, 0, nil},
	} {
		inTx(t, s, func(tx persistence.Tx) {
			stored, missing, err := tx.RangeCounts(t.Context(), 1, 1, c.from, c.to)
			if err != nil || stored != c.stored || missing != c.missing {
				t.Fatalf("[%d, %d): RangeCounts = %d, %d, %v; want %d, %d", c.from, c.to, stored, missing, err,
					c.stored, c.missing)
			}
			ids, err := tx.VanishedListens(t.Context(), 1, 1, c.from, c.to)
			if err != nil || !reflect.DeepEqual(ids, c.ids) {
				t.Fatalf("[%d, %d): VanishedListens = %v, %v; want %v", c.from, c.to, ids, err, c.ids)
			}
		})
	}
	inTx(t, s, func(tx persistence.Tx) {
		if stored, missing, err := tx.RangeCounts(t.Context(), 2, 1, 0, math.MaxInt64); err != nil || stored != 5 || missing != 4 {
			t.Fatalf("run 2: %d, %d, %v; want 5 stored, 4 missing", stored, missing, err)
		}
	})
}

// A second the walk skipped keeps its stored listens: StageStoredSecond stages the account's listens of that second
// as they are stored, leaving a copy the run staged (LB's) as it is, and no other second's or account's; it returns
// how many it staged.
func TestStageStoredSecond(t *testing.T) {
	db := catalogFixture(t) // accounts 1 and 2 with a listen at 100 each; run 1 (account 1) stages (100, m)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`INSERT INTO listens (id, account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		   track_id, credit_id, recording_mbid) VALUES
		   (10, 1, 100, 'x', 'A', 'X', 'api', 100, 1, 1, 'mbid'),
		   (11, 1, 200, 'y', 'A', 'Y', 'api', 200, 1, 1, NULL),
		   (12, 2, 100, 'z', 'A', 'Z', 'api', 100, 1, 1, NULL)`,
		`UPDATE staging_listens SET track_name = 'staged copy' WHERE run_id = 1`,
	)
	inTx(t, s, func(tx persistence.Tx) {
		if n, err := tx.StageStoredSecond(t.Context(), 1, 1, 100); err != nil || n != 1 {
			t.Fatalf("StageStoredSecond = %d, %v; want 1 staged (x; m was staged already)", n, err)
		}
		if stored, missing, err := tx.RangeCounts(t.Context(), 1, 1, 0, math.MaxInt64); err != nil || stored != 3 || missing != 1 {
			t.Fatalf("RangeCounts = %d, %d, %v; want 3 stored, only the listen at 200 missing", stored, missing, err)
		}
	})
	got := queryStrings(t, db, `SELECT listened_at || ' ' || recording_msid || ' ' || track_name || ' ' ||
		ifnull(recording_mbid, '-') FROM staging_listens WHERE run_id = 1 ORDER BY recording_msid`)
	if want := []string{"100 m staged copy -", "100 x X mbid"}; !slices.Equal(got, want) {
		t.Fatalf("staged %q, want %q", got, want)
	}
}

// StoredNotStaged tells a full sync that a malformed LB copy is of a listen the account has stored and the run
// didn't stage (question 28): by identity, for this account and run only.
func TestStoredNotStaged(t *testing.T) {
	db := catalogFixture(t) // accounts 1 and 2 with a listen (100, m) each; run 1 (account 1) stages (100, m)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`INSERT INTO listens (id, account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		   track_id, credit_id) VALUES (10, 1, 100, 'x', 'A', 'X', 'api', 100, 1, 1), (12, 2, 100, 'z', 'A', 'Z', 'api', 100, 1, 1)`,
		`INSERT INTO sync_runs (id, account_id, mode, status, started_at) VALUES (2, 1, 'full', 'running', 0)`,
	)
	for _, c := range []struct {
		run, account, ts int64
		msid             string
		want             bool
	}{
		{1, 1, 100, "x", true},  // stored, not staged
		{1, 1, 100, "m", false}, // staged by the run
		{2, 1, 100, "m", true},  // staged by another run only
		{1, 1, 101, "x", false}, // another second
		{1, 1, 100, "z", false}, // another account's
		{1, 1, 100, "n", false}, // not stored
	} {
		inTx(t, s, func(tx persistence.Tx) {
			if got, err := tx.StoredNotStaged(t.Context(), c.run, c.account, c.ts, c.msid); err != nil || got != c.want {
				t.Fatalf("%+v: StoredNotStaged = %v, %v", c, got, err)
			}
		})
	}
}
