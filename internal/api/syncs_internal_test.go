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
