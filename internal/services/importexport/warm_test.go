package importexport

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

// closesAfterStoring shuts the service down while it stores a batch, then reports the batch stored: a shutdown after
// listens were stored.
type closesAfterStoring struct{ svc *Service }

func (c closesAfterStoring) IngestBatch(ctx context.Context, _ int64, _ listen.Origin, b []listen.Raw) (ingest.Result, error) {
	go c.svc.Close()
	<-ctx.Done()
	return ingest.Result{Inserted: len(b)}, nil
}

func (closesAfterStoring) Recount(context.Context) error { return nil }

// importNow runs an import through Start and waits for it to end, warm-up included.
func (f fixture) importNow(t *testing.T, data []byte) Job {
	t.Helper()
	j, err := f.svc.Start(adminCtx(t), bytes.NewReader(data), false)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	return j
}

// An import that stored listens warms the all-time totals once; one that stored nothing doesn't (ADR-0013).
func TestImportWarmsTheTotals(t *testing.T) {
	w := &warmer{}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	f.importNow(t, sample(t))
	if n := w.calls.Load(); n != 1 {
		t.Fatalf("%d warm-ups after an import, want 1", n)
	}
	f.importNow(t, sample(t)) // a re-import stores nothing
	if n := w.calls.Load(); n != 1 {
		t.Fatalf("%d warm-ups after a re-import, want still 1", n)
	}
}

// A warm-up that fails is logged at warn; the import stays ok.
func TestImportWarmFailureKeepsTheJobOK(t *testing.T) {
	w := &warmer{err: errors.New("boom")}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	j := f.importNow(t, sample(t))
	if got := f.job(t, j.ID); got.Status != persistence.ImportOK {
		t.Fatalf("job %+v", got)
	}
	if !strings.Contains(f.log.String(), `"level":"WARN","msg":"warming the all-time totals after the import failed"`) {
		t.Fatalf("no warn line: %s", f.log.String())
	}
}

// The warm-up runs once the job's outcome is stored, the job lock is free and the next upload is let in: a cold
// totals query holds up neither the job's status nor the next job.
func TestImportWarmsAfterTheOutcome(t *testing.T) {
	w := &warmer{}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	var status persistence.ImportStatus
	var free bool
	var admitted error
	w.at = func() {
		status, free = f.job(t, int64(f.count(t, "SELECT MAX(id) FROM import_jobs"))).Status, f.lockFree(t)
		if admitted = f.svc.uploads.Begin(); admitted == nil {
			f.svc.uploads.End()
		}
	}
	f.importNow(t, sample(t))
	if w.calls.Load() != 1 || status != persistence.ImportOK || !free || admitted != nil {
		t.Fatalf("%d warm-ups; at the warm-up: status %q, lock free %v, next upload %v; want 1, ok, free, admitted",
			w.calls.Load(), status, free, admitted)
	}
}

// An import that a shutdown stops after listens were stored doesn't warm: the cache ends with the process.
func TestImportInterruptedDoesNotWarm(t *testing.T) {
	w := &warmer{}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	f.svc.ingester = closesAfterStoring{svc: f.svc}
	j := f.importNow(t, sample(t))
	if got := f.job(t, j.ID); got.Error != ClassInterrupted || got.Inserted == 0 {
		t.Fatalf("job %+v; want interrupted after storing listens", got)
	}
	if n := w.calls.Load(); n != 0 {
		t.Fatalf("%d warm-ups after an interrupted import, want 0", n)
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
func TestCloseInterruptsTheImportWarmUp(t *testing.T) {
	w := blockingWarmer{entered: make(chan struct{})}
	f := newFixture(t, func(o *Options) { o.Warmer = w })
	if _, err := f.svc.Start(adminCtx(t), bytes.NewReader(sample(t)), false); err != nil {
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
