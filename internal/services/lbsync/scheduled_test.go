package lbsync

import (
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// lastRun is the newest recorded run.
func (f fixture) lastRun(t *testing.T) Run {
	t.Helper()
	runs, err := f.store.SyncRuns(t.Context(), f.account.ID, 1)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs %+v, %v", runs, err)
	}
	return runOf(runs[0])
}

// A scheduled sync is incremental and returns once it has ended.
func TestScheduledRunIsIncremental(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"))
	if err := f.svc.RunScheduled(t.Context()); err != nil {
		t.Fatal(err)
	}
	run := f.lastRun(t)
	if run.Mode != persistence.SyncIncremental || run.Status != persistence.SyncOK || run.Inserted != 1 {
		t.Fatalf("run %+v", run)
	}
	if release, err := f.lock.TryAcquire(); err != nil {
		t.Fatalf("the lock is still held: %v", err)
	} else {
		_ = release()
	}
}

// ADR-0017: while another job holds the lock, a scheduled sync is recorded as skipped, finished as it starts, and
// asks LB nothing.
func TestScheduledRunSkippedWhileLocked(t *testing.T) {
	f := newFixture(t)
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	if err := f.svc.RunScheduled(t.Context()); err != nil {
		t.Fatal(err)
	}
	run := f.lastRun(t)
	if run.Mode != persistence.SyncIncremental || run.Status != persistence.SyncSkipped ||
		!run.FinishedAt.Equal(run.StartedAt) || run.Error != "" {
		t.Fatalf("run %+v", run)
	}
	if n := len(f.fake.Requests()); n != 0 {
		t.Fatalf("%d requests to LB", n)
	}
}

// Before setup there is nothing to sync: no run is recorded and LB is not asked.
func TestScheduledRunBeforeSetup(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.Write.ExecContext(t.Context(), "UPDATE accounts SET is_current = 0"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RunScheduled(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := runCount(t, f); n != "0" {
		t.Fatalf("%s runs", n)
	}
	if n := len(f.fake.Requests()); n != 0 {
		t.Fatalf("%d requests to LB", n)
	}
}

// After Close no scheduled sync runs.
func TestScheduledRunAfterClose(t *testing.T) {
	f := newFixture(t)
	f.svc.Close()
	if err := f.svc.RunScheduled(t.Context()); !errors.Is(err, errs.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if n := runCount(t, f); n != "0" {
		t.Fatalf("%s runs", n)
	}
}
