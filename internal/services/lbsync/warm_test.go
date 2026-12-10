package lbsync

import (
	"strings"
	"testing"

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
