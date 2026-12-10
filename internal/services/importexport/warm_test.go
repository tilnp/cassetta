package importexport

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
)

// warmer counts the warm-ups; err fails them.
type warmer struct {
	calls atomic.Int64
	err   error
}

func (w *warmer) WarmTotals(context.Context) error {
	w.calls.Add(1)
	return w.err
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
