package sqlite_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.SyncStore = (*sqlite.Store)(nil)

func TestSyncRunLifecycle(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	a, err := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	started := time.Unix(1_700_000_000, 0)
	id, err := s.CreateSyncRun(ctx, a.ID, persistence.SyncFull, persistence.SyncRunning, started)
	if err != nil {
		t.Fatal(err)
	}
	want := persistence.SyncRun{ID: id, AccountID: a.ID, Mode: persistence.SyncFull, Status: persistence.SyncRunning, StartedAt: started}
	if got, err := s.SyncRun(ctx, id); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("SyncRun = %+v, %v; want %+v", got, err, want)
	}

	progress := persistence.SyncCounts{Fetched: 1000, Inserted: 10, Updated: 2, Rejected: map[listen.Reason]int64{listen.ReasonMalformed: 1}}
	if err := s.UpdateSyncProgress(ctx, id, progress); err != nil {
		t.Fatal(err)
	}
	want.SyncCounts = progress
	if got, err := s.SyncRun(ctx, id); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("running: %+v, %v; want %+v", got, err, want)
	}

	finished := started.Add(time.Minute)
	final := persistence.SyncCounts{Fetched: 65_900, Inserted: 52, Updated: 7, Vanished: 3, Rejected: map[listen.Reason]int64{listen.ReasonMissingMSID: 1}}
	rec := &persistence.Reconciliation{LBCount: 65_901, LocalCount: 65_900}
	if err := s.FinishSyncRun(ctx, id, persistence.SyncOK, "", final, rec, finished); err != nil {
		t.Fatal(err)
	}
	want.Status, want.SyncCounts, want.Reconciliation, want.FinishedAt = persistence.SyncOK, final, rec, finished
	if got, err := s.SyncRun(ctx, id); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("finished: %+v, %v; want %+v", got, err, want)
	}
	if err := s.FinishSyncRun(ctx, id, persistence.SyncFailed, "internal", final, nil, finished); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("finishing a finished run: %v, want ErrNotFound", err)
	}
	if err := s.UpdateSyncProgress(ctx, id, persistence.SyncCounts{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SyncRun(ctx, id); !reflect.DeepEqual(got, want) {
		t.Fatalf("progress changed a finished run: %+v", got)
	}
	if _, err := s.SyncRun(ctx, id+100); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("an unknown run: %v, want ErrNotFound", err)
	}
}

// A failed run keeps its class; one without a reconciliation reads nil.
func TestSyncRunFailed(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	a, _ := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	id, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncIncremental, persistence.SyncRunning, time.Unix(10, 0))
	if err := s.FinishSyncRun(ctx, id, persistence.SyncFailed, "unreachable", persistence.SyncCounts{Fetched: 5}, nil, time.Unix(20, 0)); err != nil {
		t.Fatal(err)
	}
	got, err := s.SyncRun(ctx, id)
	if err != nil || got.Status != persistence.SyncFailed || got.Error != "unreachable" || got.Reconciliation != nil || got.Fetched != 5 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// A skipped run is finished at once; the list is newest first and bounded; LastSync ignores skipped and running
// runs.
func TestSyncRunsListAndLastSync(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	if _, found, err := s.LastSync(ctx); err != nil || found {
		t.Fatalf("LastSync before any run: found %v, %v", found, err)
	}
	a, _ := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	ok, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncIncremental, persistence.SyncRunning, time.Unix(100, 0))
	if err := s.FinishSyncRun(ctx, ok, persistence.SyncOK, "", persistence.SyncCounts{}, nil, time.Unix(110, 0)); err != nil {
		t.Fatal(err)
	}
	failed, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncIncremental, persistence.SyncRunning, time.Unix(200, 0))
	if err := s.FinishSyncRun(ctx, failed, persistence.SyncFailed, "upstream", persistence.SyncCounts{}, nil, time.Unix(210, 0)); err != nil {
		t.Fatal(err)
	}
	skipped, err := s.CreateSyncRun(ctx, a.ID, persistence.SyncIncremental, persistence.SyncSkipped, time.Unix(300, 0))
	if err != nil {
		t.Fatal(err)
	}
	running, _ := s.CreateSyncRun(ctx, a.ID, persistence.SyncIncremental, persistence.SyncRunning, time.Unix(400, 0))

	sk, _ := s.SyncRun(ctx, skipped)
	if sk.Status != persistence.SyncSkipped || !sk.FinishedAt.Equal(time.Unix(300, 0)) {
		t.Fatalf("skipped run %+v", sk)
	}
	last, found, err := s.LastSync(ctx)
	if err != nil || !found || last.ID != failed {
		t.Fatalf("LastSync = %+v, %v, %v; want the failed run", last, found, err)
	}
	list, err := s.SyncRuns(ctx, a.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, r := range list {
		ids = append(ids, r.ID)
	}
	if !reflect.DeepEqual(ids, []int64{running, skipped, failed}) {
		t.Fatalf("SyncRuns = %v, want %v", ids, []int64{running, skipped, failed})
	}
	other, _ := s.CreateAccount(ctx, "ann", false, time.Unix(1, 0))
	if list, _ := s.SyncRuns(ctx, other.ID, 10); len(list) != 0 {
		t.Fatalf("another account's runs: %+v", list)
	}

	n, err := s.FailInterruptedSyncs(ctx, "interrupted", time.Unix(500, 0))
	if err != nil || n != 1 {
		t.Fatalf("FailInterruptedSyncs = %d, %v; want 1", n, err)
	}
	if r, _ := s.SyncRun(ctx, running); r.Status != persistence.SyncFailed || r.Error != "interrupted" || !r.FinishedAt.Equal(time.Unix(500, 0)) {
		t.Fatalf("interrupted run %+v", r)
	}
	if last, _, _ := s.LastSync(ctx); last.ID != running {
		t.Fatalf("LastSync after the interruption = %d, want %d", last.ID, running)
	}
}

// The latest run is the one that ran last, not the one with the latest time: a run that finished while the host clock was
// ahead doesn't hide those after the clock was corrected.
func TestLastSyncAfterTheClockWasSetBack(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	a, err := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var want int64
	for _, r := range []struct {
		at     int64
		status persistence.SyncStatus
	}{{9000, persistence.SyncOK}, {100, persistence.SyncFailed}} {
		if want, err = s.CreateSyncRun(ctx, a.ID, persistence.SyncIncremental, persistence.SyncRunning, time.Unix(r.at, 0)); err != nil {
			t.Fatal(err)
		}
		if err := s.FinishSyncRun(ctx, want, r.status, "", persistence.SyncCounts{}, nil, time.Unix(r.at+10, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if last, found, err := s.LastSync(ctx); err != nil || !found || last.ID != want {
		t.Fatalf("LastSync = %+v, %v, %v; want run %d, the failed one", last, found, err, want)
	}
}

var _ persistence.ListenReader = (*sqlite.Store)(nil)

// The incremental sync's lower bound (ADR-0017) is the newest listen a sync is known to have covered: one listened
// at or before the start of the account's latest ok incremental or full sync; before any, the newest exported one.
// A failed run's pages, a range sync and another account don't move it.
func TestNewestCoveredListenedAt(t *testing.T) {
	db := catalogFixture(t) // accounts 1 (an exported listen at 100) and 2 (a synced one at 100); run 1 of 1 running
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	now := int64(10_000)
	newest := func(account, want int64) {
		t.Helper()
		ts, found, err := s.NewestCoveredListenedAt(t.Context(), account, now)
		if err != nil || found != (want >= 0) || found && ts != want {
			t.Fatalf("NewestCoveredListenedAt(%d) = %d, %v, %v; want %d", account, ts, found, err, want)
		}
	}
	exec(t, db, `INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		track_id, credit_id) VALUES (1, 900, 'n', 'A', 'T', 'api', 900, 1, 1), (1, 400, 'o', 'A', 'T', 'api', 400, 1, 1)`)
	newest(1, 100) // no ok sync yet: the export's newest
	newest(2, -1)  // no ok sync, nothing exported
	newest(3, -1)  // no listen
	exec(t, db, `INSERT INTO sync_runs (account_id, mode, status, started_at) VALUES
		(1, 'incremental', 'ok', 500), (1, 'incremental', 'failed', 1000), (1, 'range', 'ok', 2000),
		(1, 'incremental', 'skipped', 3000), (2, 'full', 'ok', 5000)`)
	newest(1, 400) // the latest ok incremental started at 500
	newest(2, 100)
	exec(t, db, `INSERT INTO sync_runs (account_id, mode, status, started_at) VALUES (1, 'full', 'ok', 1000)`)
	newest(1, 900)
	// A listen dated after now counts for neither branch, and an ok sync that started after now (a clock ahead)
	// covers nothing: a failed run's page at 5000 stays uncovered.
	exec(t, db, `INSERT INTO sync_runs (account_id, mode, status, started_at) VALUES (1, 'full', 'ok', 50000)`,
		`INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		track_id, credit_id) VALUES (1, 20000, 'f', 'A', 'T', 'api', 20000, 1, 1), (2, 20000, 'f', 'A', 'T', 'export', 20000, 1, 1),
		(1, 5000, 'p', 'A', 'T', 'api', 5000, 1, 1)`)
	newest(1, 900)
	now = 60000
	newest(1, 20000)
	// A listen dated after its own submission (a client's clock ahead) is never covered.
	exec(t, db, `UPDATE listens SET inserted_at = 19000 WHERE account_id = 1 AND listened_at = 20000`)
	newest(1, 5000)
}

// The reconciliation's local count is per account.
func TestCountListens(t *testing.T) {
	db := catalogFixture(t) // accounts 1 and 2 with a listen at 100 each
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db, `INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		track_id, credit_id) VALUES (1, 900, 'n', 'A', 'T', 'api', 900, 1, 1), (1, 50, 'o', 'A', 'T', 'api', 50, 1, 1)`)
	if n, err := s.CountListens(t.Context(), 1); err != nil || n != 3 {
		t.Fatalf("CountListens(1) = %d, %v; want 3", n, err)
	}
	if n, err := s.CountListens(t.Context(), 2); err != nil || n != 1 {
		t.Fatalf("CountListens(2) = %d, %v; want 1", n, err)
	}
	if n, err := s.CountListens(t.Context(), 3); err != nil || n != 0 {
		t.Fatalf("CountListens(3) = %d, %v", n, err)
	}
}
