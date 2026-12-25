//go:build bench

package bench

import (
	"runtime"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// Rewind's budgets at 1M listens (ADR-0033), p95.
const historyBudget = 2500 * time.Millisecond

// benchRewind times the scans that Rewind is computed from.
func benchRewind(t *testing.T, store *sqlite.Store, account int64, enforce bool) {
	t.Helper()
	read := func() (h *rewind.History, err error) {
		err = store.RewindSnapshot(t.Context(), func(tx persistence.RewindTx) error {
			cat, err := tx.Catalog(t.Context())
			if err != nil {
				return err
			}
			scan := rewind.NewHistoryScan(cat)
			if err := tx.EachPlay(t.Context(), persistence.StatsRange{AccountID: account, Start: 0, End: 1 << 40}, func(p rewind.Play) error {
				scan.Add(p)
				return nil
			}); err != nil {
				return err
			}
			h = scan.Result()
			return nil
		})
		return h, err
	}
	report(t, "rewind: history", measure(t, func() error { _, err := read(); return err }), historyBudget, enforce)
	before := liveHeap()
	h, err := read()
	if err != nil {
		t.Fatal(err)
	}
	kept := liveHeap() - before
	t.Logf("rewind: a history of %d listens keeps %.1f MiB: %d artists, %d days with something new, %d gaps, %d + %d + %d milestones",
		h.Plays, float64(kept)/(1<<20), len(h.Artists), len(h.NewDays), len(h.Gaps), len(h.ArtistMarks), len(h.ReleaseMarks), len(h.TrackMarks))
	if enforce && kept > stats.DefaultCacheBytes {
		t.Errorf("rewind: the history keeps %d bytes, more than the cache's %d", kept, stats.DefaultCacheBytes)
	}
	runtime.KeepAlive(h)
}

// liveHeap is what is reachable now.
func liveHeap() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) //nolint:gosec // far below 2^63
}
