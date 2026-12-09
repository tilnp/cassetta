package api

import (
	"testing"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/services/lbsync"
)

// Every error class of a failed sync has its own value in the API: only internal (and an unknown class) reads as
// internal.
func TestSyncErrorClassesMapToTheSpec(t *testing.T) {
	for class, want := range map[string]gen.SyncError{
		lbsync.ClassUnreachable:   gen.SyncErrorUnreachable,
		lbsync.ClassRateLimited:   gen.SyncErrorRateLimited,
		lbsync.ClassUpstream:      gen.SyncErrorUpstream,
		lbsync.ClassUserNotFound:  gen.SyncErrorUserNotFound,
		lbsync.ClassVanishedGuard: gen.SyncErrorVanishedGuard,
		lbsync.ClassCountMismatch: gen.SyncErrorCountMismatch,
		lbsync.ClassInterrupted:   gen.SyncErrorInterrupted,
		lbsync.ClassInternal:      gen.SyncErrorInternal,
		"something new":           gen.SyncErrorInternal,
	} {
		got := syncRun(lbsync.Run{Status: "failed", Error: class}).Error
		if got == nil || *got != want || !got.Valid() {
			t.Errorf("class %q: %v, want %s", class, got, want)
		}
	}
}

// A reconciled run carries LB's count being behind (question 27); an unreconciled one has no reconciliation.
func TestSyncRunReconciliation(t *testing.T) {
	got := syncRun(lbsync.Run{Status: "ok", Reconciled: true, LBCount: 65_782, LocalCount: 66_162, LBBehind: 380})
	want := gen.Reconciliation{LbCount: 65_782, LocalCount: 66_162, LbBehind: 380}
	if got.Reconciliation == nil || *got.Reconciliation != want {
		t.Fatalf("reconciliation %+v, want %+v", got.Reconciliation, want)
	}
	if got := syncRun(lbsync.Run{Status: "ok"}); got.Reconciliation != nil {
		t.Fatalf("unreconciled: %+v", got.Reconciliation)
	}
}
