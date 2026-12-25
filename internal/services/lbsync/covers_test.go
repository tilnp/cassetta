package lbsync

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

// A sync computes the covers once its listens are stored and its names recounted, before its outcome is stored, in every
// mode, also when it failed after it stored pages (ADR-0022).
func TestSyncComputesTheCoversBeforeTheOutcome(t *testing.T) {
	from, to := testNow.Add(-10*day), testNow
	for name, c := range map[string]struct {
		req      Request
		failFrom int64
		listens  string
	}{
		"incremental":        {Request{Mode: persistence.SyncIncremental}, 0, "3"},
		"full":               {Request{Mode: persistence.SyncFull}, 0, "3"},
		"range":              {Request{Mode: persistence.SyncRange, From: &from, To: &to}, 0, "3"},
		"failed incremental": {Request{Mode: persistence.SyncIncremental}, 2, "3"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			staleTrack(t, f)
			f.onLB(raw(day, "a", "A", "T"), raw(2*day, "b", "B", "U"), raw(4*day, "stale", "Z", "Right"))
			f.flaky.failFrom.Store(c.failFrom)
			calls := 0
			f.svc.opts.Covers = covers(func(context.Context) error {
				calls++
				if n := sqlStrings(t, f.db, "SELECT count(*) || '' FROM listens"); n[0] != c.listens {
					t.Errorf("%s listens when the covers were computed, want %s", n[0], c.listens)
				}
				if n := sqlStrings(t, f.db, "SELECT count(*) || '' FROM stale_entities"); n[0] != "0" {
					t.Errorf("%s names still to recount when the covers were computed", n[0])
				}
				return nil
			})
			f.svc.store = atFinish{f.svc.store, func() {
				if calls != 1 {
					t.Errorf("the covers were computed %d times before the outcome, want once", calls)
				}
			}}
			f.sync(t, c.req)
			if calls != 1 {
				t.Fatalf("%d computations", calls)
			}
		})
	}
}

// The covers have no deadline of their own, a shutdown cancels them at once, and neither that nor their failure changes
// the sync's outcome: the next job or start computes them.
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
			f.onLB(raw(day, "a", "A", "T"))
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
			j, err := f.svc.newJob(ctx, f.account, Request{Mode: persistence.SyncIncremental})
			if err != nil {
				t.Fatal(err)
			}
			f.svc.run(ctx, j)
			run, err := f.store.SyncRun(t.Context(), j.id)
			if err != nil || run.Status != persistence.SyncOK || run.Inserted != 1 || run.FinishedAt.IsZero() {
				t.Fatalf("run %+v, %v; want ok, 1 inserted", run, err)
			}
			if want := `"level":"` + c.level + `","msg":"computing the covers after the sync failed"`; !strings.Contains(f.log.String(), want) {
				t.Fatalf("no %s: %s", want, f.log)
			}
		})
	}
}
