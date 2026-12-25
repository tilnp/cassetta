package importexport

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
)

// covers stands in for the cover service (services/art).
type covers func(ctx context.Context) error

func (c covers) Recompute(ctx context.Context) error { return c(ctx) }

// An import computes the covers once its listens are stored and its names recounted, before its outcome is stored, also
// when it fails after it stored batches (ADR-0022).
func TestRunComputesTheCoversBeforeTheOutcome(t *testing.T) {
	for name, fail := range map[string]bool{"ok": false, "failed after a batch": true} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			staleTrack(t, f)
			if fail {
				f.svc.ingester = &failSecond{Ingester: f.svc.ingester}
			}
			calls := 0
			f.svc.opts.Covers = covers(func(context.Context) error {
				calls++
				if n := f.count(t, "SELECT count(*) FROM listens"); n < 2 {
					t.Errorf("%d listens when the covers were computed", n)
				}
				if n := f.count(t, "SELECT count(*) FROM stale_entities"); n != 0 {
					t.Errorf("%d names still to recount when the covers were computed", n)
				}
				return nil
			})
			f.svc.store = finishes{f.svc.store, func() {
				if calls != 1 {
					t.Errorf("the covers were computed %d times before the outcome, want once", calls)
				}
			}}
			f.svc.run(t.Context(), f.openJob(t, sample(t)))
			if calls != 1 {
				t.Fatalf("%d computations", calls)
			}
		})
	}
}

// The covers have no deadline of their own, a shutdown cancels them at once, and neither that nor their failure changes
// the import's outcome: the next job or start computes them.
func TestTheCoversDoNotChangeTheOutcome(t *testing.T) {
	for name, c := range map[string]struct {
		shutdown bool
		level    string
	}{
		"fails":    {false, "WARN"},
		"shutdown": {true, "INFO"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f.svc.opts.Covers = covers(func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); ok {
					t.Error("the covers have a deadline")
				}
				if c.shutdown {
					cancel()
					<-ctx.Done()
				}
				return errors.New("interrupted (9)")
			})
			j := f.openJob(t, sample(t))
			f.svc.run(ctx, j)
			if got := f.job(t, j.id); got.Status != persistence.ImportOK || got.Inserted != 4 || got.FinishedAt.IsZero() || !f.lockFree(t) {
				t.Fatalf("job = %+v, want ok with its counts and the lock free", got)
			}
			if want := `"level":"` + c.level + `","msg":"computing the covers after the import failed"`; !strings.Contains(f.log.String(), want) {
				t.Fatalf("no %s: %s", want, f.log)
			}
		})
	}
}
