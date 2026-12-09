package lbsync

import (
	"math"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
)

// ADR-0017: a mismatch is |lb_count - local_count - rejected| > max(5, 0.1 % of lb_count), either way.
func TestMismatchThreshold(t *testing.T) {
	for _, c := range []struct {
		lb, local, rejected int64
		mismatch            bool
	}{
		{0, 0, 0, false},
		{10, 4, 1, false},
		{10, 4, 0, true},
		{10, 15, 0, false},
		{10, 16, 0, true},
		{6000, 5994, 0, false},
		{6000, 5993, 0, true},
		{100_000, 99_900, 0, false},
		{100_000, 99_899, 0, true},
		{100_000, 100_100, 0, false},
		{100_000, 100_101, 0, true},
		{100_000, 99_000, 1000, false},
		{1e16, 0, 0, true}, // an absurd count from LB: d × 1000 would overflow
		{math.MaxInt64, 0, 0, true},
		{math.MaxInt64, math.MaxInt64 - 5, 0, false},
		{1e16 + 1, 1e16 + 1 - 1e13, 0, false}, // 0.1 % below, within
	} {
		if got := mismatch(c.lb, c.local, c.rejected); got != c.mismatch {
			t.Errorf("lb %d local %d rejected %d: mismatch %v, want %v", c.lb, c.local, c.rejected, got, c.mismatch)
		}
	}
}

// After a full sync LB's listen-count is read and compared with the account's listens and the rejected ones.
func TestFullSyncReconciles(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"), raw(2*day, "b", "B", "U"), raw(3*day, "", "C", "V"))
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || !run.Reconciled || run.LBCount != 3 || run.LocalCount != 2 || run.Mismatch {
		t.Fatalf("run %+v, want 3 on LB, 2 here, 1 rejected: no mismatch", run)
	}
	if strings.Contains(f.log.String(), "mismatch") {
		t.Fatalf("a mismatch logged: %s", f.log)
	}
}

// A count off by more than the tolerance is flagged and logged, with the counts and nothing else.
func TestFullSyncFlagsAMismatch(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"))
	f.fake.SetCount("rob", 7)
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || !run.Reconciled || run.LBCount != 7 || run.LocalCount != 1 || !run.Mismatch {
		t.Fatalf("run %+v, want a mismatch", run)
	}
	log := f.log.String()
	if !strings.Contains(log, `"msg":"sync reconciliation mismatch"`) || !strings.Contains(log, `"lbCount":7`) {
		t.Fatalf("log %s", log)
	}
	if strings.Contains(log, "rob") {
		t.Fatalf("the username is logged: %s", log)
	}
	f.fake.SetCount("rob", 6)
	if run := f.sync(t, Request{Mode: persistence.SyncFull}); !run.Reconciled || run.Mismatch {
		t.Fatalf("off by 5: run %+v", run)
	}
}

// LB failing the count leaves the run ok, unreconciled.
func TestFullSyncCountFailureLeavesTheRunOK(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"))
	f.flaky.failCount.Store(true)
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || run.Error != "" || run.Reconciled || run.Mismatch || run.Inserted != 1 {
		t.Fatalf("run %+v", run)
	}
}

// Only a full sync reconciles: a range or incremental sync sees part of the listens.
func TestOnlyAFullSyncReconciles(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"))
	for _, req := range []Request{
		{Mode: persistence.SyncIncremental},
		{Mode: persistence.SyncRange, From: ptr(testNow.Add(-2 * day)), To: ptr(testNow)},
	} {
		if run := f.sync(t, req); run.Status != persistence.SyncOK || run.Reconciled {
			t.Fatalf("%s: run %+v", req.Mode, run)
		}
	}
	for _, r := range f.fake.Requests() {
		if strings.HasSuffix(r.Path, "/listen-count") {
			t.Fatal("listen-count was read")
		}
	}
}
