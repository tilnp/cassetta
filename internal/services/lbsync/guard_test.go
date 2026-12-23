package lbsync

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// ADR-0017: the swap is refused when more listens would vanish than max(10, 1 % of the range's stored listens).
func TestGuardThreshold(t *testing.T) {
	for _, c := range []struct {
		vanished, stored int64
		refused          bool
	}{
		{0, 0, false},
		{10, 10, false},
		{11, 11, true},
		{10, 999, false},
		{11, 1000, true},
		{12, 1200, false},
		{13, 1200, true},
		{100, 10_000, false},
		{101, 10_000, true},
		{10_000, 1_000_000, false},
		{10_001, 1_000_000, true},
	} {
		if got := guardRefuses(c.vanished, c.stored); got != c.refused {
			t.Errorf("%d of %d vanished: refused %v, want %v", c.vanished, c.stored, got, c.refused)
		}
	}
}

// listensAgo are n listens a day apart, msids v0…, starting a day ago.
func listensAgo(n int) []listen.Raw {
	out := make([]listen.Raw, n)
	for i := range out {
		out[i] = raw(day*time.Duration(i+1), fmt.Sprintf("v%d", i), "A", "T")
	}
	return out
}

// Above the threshold the swap is refused: every table as it was, the staging cleared, the run failed as
// vanished_guard with the count that would have vanished.
func TestGuardRefusesTheSwap(t *testing.T) {
	f := newFixture(t)
	f.importListens(t, listensAgo(11)...)
	f.onLB(raw(100*day, "new", "B", "U"))
	before := dump(t, f.db)
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncFailed || run.Error != ClassVanishedGuard || run.Vanished != 11 {
		t.Fatalf("run %+v", run)
	}
	if run.Inserted+run.Updated != 0 {
		t.Fatalf("run %+v: nothing was written", run)
	}
	if after := dump(t, f.db); !slices.Equal(before, after) {
		t.Fatalf("live data changed:\nbefore %q\nafter  %q", before, after)
	}
	if kinds := f.store.Kinds(); len(kinds) != 0 {
		t.Fatalf("AfterBulkWrite %v", kinds)
	}
}

// The guard bounds the stored listens lost to undecodable LB copies (ADR-0017) like any others: above the threshold
// nothing is removed.
func TestGuardRefusesUndecodableCopies(t *testing.T) {
	f := newFixture(t)
	stored := listensAgo(11)
	f.importListens(t, stored...)
	for i, l := range stored {
		f.fake.Add("rob", undecodable(day*time.Duration(i+1), l.RecordingMSID, "A")["lone surrogate"])
	}
	before := dump(t, f.db)
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncFailed || run.Error != ClassVanishedGuard || run.Vanished != 11 ||
		run.Rejected[listen.ReasonMalformed] != 11 {
		t.Fatalf("run %+v", run)
	}
	if after := dump(t, f.db); !slices.Equal(before, after) {
		t.Fatalf("live data changed:\nbefore %q\nafter  %q", before, after)
	}
}

// At the threshold the swap goes ahead.
func TestGuardAllowsTheThreshold(t *testing.T) {
	f := newFixture(t)
	f.importListens(t, listensAgo(10)...)
	run := f.sync(t, Request{Mode: persistence.SyncFull})
	if run.Status != persistence.SyncOK || run.Vanished != 10 {
		t.Fatalf("run %+v", run)
	}
	if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM listens"); n[0] != "0" {
		t.Fatalf("%s listens left", n[0])
	}
	noViolations(t, f)
}
