package importexport

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// warmer counts the warm-ups; err fails them; at runs at each.
type warmer struct {
	calls atomic.Int64
	err   error
	at    func()
}

func (w *warmer) WarmTotals(context.Context) error {
	w.calls.Add(1)
	if w.at != nil {
		w.at()
	}
	return w.err
}

// cancelsAfterStoring stores every batch, then cancels the import's context: a shutdown after listens were stored.
type cancelsAfterStoring struct{ cancel context.CancelFunc }

func (c cancelsAfterStoring) IngestBatch(_ context.Context, _ int64, _ listen.Origin, b []listen.Raw) (ingest.Result, error) {
	c.cancel()
	return ingest.Result{Inserted: len(b)}, nil
}

// An import that stored listens warms the all-time totals once; one that stored nothing doesn't (ADR-0013).
func TestImportWarmsTheTotals(t *testing.T) {
	w := &warmer{}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	f.svc.run(t.Context(), f.openJob(t, sample(t)))
	if n := w.calls.Load(); n != 1 {
		t.Fatalf("%d warm-ups after an import, want 1", n)
	}
	f.svc.run(t.Context(), f.openJob(t, sample(t))) // a re-import stores nothing
	if n := w.calls.Load(); n != 1 {
		t.Fatalf("%d warm-ups after a re-import, want still 1", n)
	}
}

// A warm-up that fails is logged at warn; the import stays ok.
func TestImportWarmFailureKeepsTheJobOK(t *testing.T) {
	w := &warmer{err: errors.New("boom")}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	j := f.openJob(t, sample(t))
	f.svc.run(t.Context(), j)
	if got := f.job(t, j.id); got.Status != persistence.ImportOK {
		t.Fatalf("job %+v", got)
	}
	if !strings.Contains(f.log.String(), `"level":"WARN","msg":"warming the all-time totals after the import failed"`) {
		t.Fatalf("no warn line: %s", f.log.String())
	}
}

// The warm-up runs once the job's outcome is stored and the job lock is free: a cold totals query holds up neither
// the job's status nor the next job.
func TestImportWarmsAfterTheOutcome(t *testing.T) {
	w := &warmer{}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	j := f.openJob(t, sample(t))
	var status persistence.ImportStatus
	var free bool
	w.at = func() { status, free = f.job(t, j.id).Status, f.lockFree(t) }
	f.svc.run(t.Context(), j)
	if w.calls.Load() != 1 || status != persistence.ImportOK || !free {
		t.Fatalf("%d warm-ups; at the warm-up: status %q, lock free %v; want 1, ok and free", w.calls.Load(), status,
			free)
	}
}

// An import that a shutdown stops after listens were stored doesn't warm: the cache ends with the process.
func TestImportInterruptedDoesNotWarm(t *testing.T) {
	w := &warmer{}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.svc.ingester = cancelsAfterStoring{cancel: cancel}
	j := f.openJob(t, sample(t))
	f.svc.run(ctx, j)
	if got := f.job(t, j.id); got.Error != ClassInterrupted || got.Inserted == 0 {
		t.Fatalf("job %+v; want interrupted after storing listens", got)
	}
	if n := w.calls.Load(); n != 0 {
		t.Fatalf("%d warm-ups after an interrupted import, want 0", n)
	}
}
