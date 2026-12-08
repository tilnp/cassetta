package sqlite_test

import (
	"math"
	"reflect"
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
