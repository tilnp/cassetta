package lbsync

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
)

// A sync that changed listens warms the all-time totals once (ADR-0013), incremental or full; one that changed
// nothing doesn't.
func TestSyncWarmsTheTotals(t *testing.T) {
	f := newFixture(t)
	stored := raw(day, "a", "A", "T")
	f.importListens(t, stored)
	f.onLB(stored)
	if run := f.incremental(t); run.Status != persistence.SyncOK || f.warmer.calls.Load() != 0 {
		t.Fatalf("nothing new: run %+v, %d warm-ups", run, f.warmer.calls.Load())
	}
	f.onLB(stored, raw(2*day, "b", "A", "U"))
	if run := f.incremental(t); run.Inserted != 1 || f.warmer.calls.Load() != 1 {
		t.Fatalf("incremental: run %+v, %d warm-ups, want 1", run, f.warmer.calls.Load())
	}
	f.onLB(stored, raw(3*day, "c", "A", "V"), raw(2*day, "b", "A", "U"))
	if run := f.sync(t, Request{Mode: persistence.SyncFull}); run.Inserted != 1 || f.warmer.calls.Load() != 2 {
		t.Fatalf("full: run %+v, %d warm-ups, want 2", run, f.warmer.calls.Load())
	}
}

// A warm-up that fails is logged at warn; the sync stays ok.
func TestSyncWarmFailureKeepsTheRunOK(t *testing.T) {
	f := newFixture(t)
	f.warmer.fail.Store(true)
	f.onLB(raw(day, "a", "A", "T"))
	if run := f.incremental(t); run.Status != persistence.SyncOK || run.Inserted != 1 {
		t.Fatalf("run %+v", run)
	}
	if !strings.Contains(f.log.String(), `"level":"WARN","msg":"warming the all-time totals after the sync failed"`) {
		t.Fatalf("no warn line: %s", f.log.String())
	}
}

// The warm-up runs once the run's outcome is stored and the job lock is free: a cold totals query holds up neither
// the run's status nor the next job.
func TestSyncWarmsAfterTheOutcome(t *testing.T) {
	f := newFixture(t)
	var status persistence.SyncStatus
	var free bool
	f.warmer.at = func() {
		runs, err := f.store.SyncRuns(t.Context(), f.account.ID, 1)
		if err != nil || len(runs) != 1 {
			t.Errorf("runs %+v, %v", runs, err)
			return
		}
		status, free = runs[0].Status, f.lockFree(t)
	}
	f.onLB(raw(day, "a", "A", "T"))
	if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental}); err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	if n := f.warmer.calls.Load(); n != 1 {
		t.Fatalf("%d warm-ups, want 1", n)
	}
	if status != persistence.SyncOK || !free {
		t.Fatalf("at the warm-up: status %q, lock free %v; want ok and free", status, free)
	}
}

// An incremental sync that a shutdown stops after a page was stored doesn't warm: the cache ends with the process.
func TestSyncInterruptedDoesNotWarm(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "b", "B", "U"), raw(2*day, "c", "C", "V"), raw(3*day, "d", "D", "W"), raw(4*day, "e", "E", "X"))
	f.flaky.blockFrom.Store(2) // the first page is stored, the second request hangs
	run, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-f.flaky.blocked:
	case <-time.After(10 * time.Second):
		t.Fatal("the sync never reached the second page")
	}
	f.svc.Close()
	stored, err := f.store.SyncRun(t.Context(), run.ID)
	if err != nil || stored.Error != ClassInterrupted || stored.Inserted == 0 {
		t.Fatalf("run %+v, %v; want interrupted after a stored page", stored, err)
	}
	if n := f.warmer.calls.Load(); n != 0 {
		t.Fatalf("%d warm-ups after an interrupted sync, want 0", n)
	}
}

// blockingWarmer's warm-up waits until its context ends.
type blockingWarmer struct{ entered chan struct{} }

func (w blockingWarmer) WarmTotals(ctx context.Context) error {
	close(w.entered)
	<-ctx.Done()
	return ctx.Err()
}

// Close interrupts a running warm-up and waits for it; that is not a failure, so nothing is logged at warn.
func TestCloseInterruptsTheSyncWarmUp(t *testing.T) {
	f := newFixture(t)
	w := blockingWarmer{entered: make(chan struct{})}
	f.svc.opts.Warmer = w
	f.onLB(raw(day, "a", "A", "T"))
	if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("no warm-up")
	}
	closed := make(chan struct{})
	go func() { f.svc.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("Close didn't interrupt the warm-up")
	}
	if strings.Contains(f.log.String(), "warming the all-time totals") {
		t.Fatalf("a warn line: %s", f.log.String())
	}
}
