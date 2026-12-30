package lbsync

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/persistence"
)

// ADR-0017 (question 27): LB's listen-count is cached and can lag, so the check is one-sided. A mismatch is
// local + rejected below lb by more than max(5, 0.1 % of lb); local + rejected above lb is LB behind by the
// difference, never a mismatch.
func TestMismatchThreshold(t *testing.T) {
	for _, c := range []struct {
		lb, local, rejected int64
		mismatch            bool
		behind              int64
	}{
		{0, 0, 0, false, 0},
		{10, 4, 1, false, 0},
		{10, 4, 0, true, 0},
		{10, 15, 0, false, 5},
		{10, 16, 0, false, 6}, // more here than LB counts: behind, not a mismatch
		{10, 15, 1, false, 6}, // the rejected listens count on LB's side
		{6000, 5994, 0, false, 0},
		{6000, 5993, 0, true, 0},
		{100_000, 99_900, 0, false, 0},
		{100_000, 99_899, 0, true, 0},
		{100_000, 100_100, 0, false, 100},
		{100_000, 100_101, 0, false, 101},
		{49_950, 50_240, 0, false, 290}, // as in the real sync of 2026-12-09: LB's count was days old
		{100_000, 99_000, 1000, false, 0},
		{1e16, 0, 0, true, 0}, // an absurd count from LB: d × 1000 would overflow
		{math.MaxInt64, 0, 0, true, 0},
		{math.MaxInt64, math.MaxInt64 - 5, 0, false, 0},
		{0, math.MaxInt64, 0, false, math.MaxInt64},
		{1e16 + 1, 1e16 + 1 - 1e13, 0, false, 0}, // 0.1 % below, within
	} {
		if got := mismatch(c.lb, c.local, c.rejected); got != c.mismatch {
			t.Errorf("lb %d local %d rejected %d: mismatch %v, want %v", c.lb, c.local, c.rejected, got, c.mismatch)
		}
		if got := lbBehind(c.lb, c.local, c.rejected); got != c.behind {
			t.Errorf("lb %d local %d rejected %d: behind %d, want %d", c.lb, c.local, c.rejected, got, c.behind)
		}
	}
}

// After a full sync LB's listen-count is read and compared with the account's listens and the rejected ones.
func TestFullSyncReconciles(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"), raw(2*day, "b", "B", "U"), raw(3*day, "", "C", "V"))
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || !run.Reconciled || run.LBCount != 3 || run.LocalCount != 2 || run.Mismatch ||
		run.LBBehind != 0 {
		t.Fatalf("run %+v, want 3 on LB, 2 here, 1 rejected: no mismatch", run)
	}
	if log := f.log.String(); strings.Contains(log, "mismatch") || strings.Contains(log, "behind") {
		t.Fatalf("a mismatch or LB behind logged: %s", log)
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

// A low LB count (cached, days old) is reported as LB behind, at info: no mismatch, no warning.
func TestFullSyncReportsLBBehind(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"), raw(2*day, "b", "B", "U"), raw(3*day, "c", "C", "V"), raw(4*day, "", "D", "W"))
	f.fake.SetCount("rob", 1)
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || !run.Reconciled || run.LocalCount != 3 || run.Mismatch || run.LBBehind != 3 {
		t.Fatalf("run %+v, want LB 3 behind (3 here + 1 rejected against 1) and no mismatch", run)
	}
	log := f.log.String()
	if !strings.Contains(log, `"level":"INFO","msg":"sync reconciliation: LB's listen-count is behind"`) ||
		!strings.Contains(log, `"lbBehind":3`) {
		t.Fatalf("log %s", log)
	}
	if strings.Contains(log, "mismatch") || strings.Contains(log, "rob") {
		t.Fatalf("log %s", log)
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

// HTML pages instead of the count, every time: the run is ok and unreconciled, and the warning says why.
func TestFullSyncHTMLInsteadOfTheCount(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"))
	f.flaky.htmlCount.Store(true)
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || run.Error != "" || run.Reconciled || run.Inserted != 1 {
		t.Fatalf("run %+v", run)
	}
	line := logLine(t, f, "the sync is unreconciled: LB's listen-count failed")
	if line["class"] != ClassUpstream || line["reason"] != "html instead of json" {
		t.Fatalf("line %v", line)
	}
	if log := f.log.String(); strings.Contains(log, secret) || strings.Contains(log, "rob") {
		t.Fatalf("the answer or the username is logged: %s", log)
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

// slowCount answers the listen-count after wait: LB's, or err.
type slowCount struct {
	LB
	wait time.Duration
	err  error
}

func (l slowCount) ListenCount(ctx context.Context, user string) (int64, error) {
	select {
	case <-time.After(l.wait):
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	if l.err != nil {
		return 0, l.err
	}
	return l.LB.ListenCount(ctx, user)
}

// The listen-count's retries can take longer than storing the outcome may: the run still ends as ok with its counts,
// reconciled if LB answered in the end.
func TestFullSyncSlowCountStillStoresTheOutcome(t *testing.T) {
	for name, c := range map[string]struct {
		err        error
		reconciled bool
	}{
		"failing late":   {lbclient.ErrUpstream, false},
		"answering late": {nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.onLB(raw(day, "a", "A", "T"))
			f.svc.finishTimeout = time.Second
			f.svc.lb = slowCount{LB: f.svc.lb, wait: 1200 * time.Millisecond, err: c.err}
			run := f.sync(t, Request{Mode: persistence.SyncFull})
			if run.Status != persistence.SyncOK || run.Error != "" || run.Reconciled != c.reconciled || run.Mismatch ||
				run.Fetched != 1 || run.Inserted != 1 || run.FinishedAt.IsZero() {
				t.Fatalf("run %+v, want ok with its counts, reconciled %v", run, c.reconciled)
			}
		})
	}
}
