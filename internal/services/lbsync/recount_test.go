package lbsync

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// staleTrack stores a track with a wrong title, queued for a recount.
func staleTrack(t *testing.T, f fixture) {
	t.Helper()
	f.importListens(t, raw(4*day, "stale", "Z", "Right"))
	for _, q := range []string{"UPDATE tracks SET title = 'wrong'", "INSERT INTO stale_entities (what, entity_id) SELECT 'track_title', id FROM tracks"} {
		if _, err := f.db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
}

// atFinish tells what the database held when the outcome was stored.
type atFinish struct {
	Store
	check func()
}

func (s atFinish) FinishSyncRun(ctx context.Context, id int64, status persistence.SyncStatus, class string,
	c persistence.SyncCounts, rec *persistence.Reconciliation, at time.Time,
) error {
	s.check()
	return s.Store.FinishSyncRun(ctx, id, status, class, c, rec, at)
}

// A sync recounts the queued names before its outcome is stored, in every mode, also when it failed: an incremental
// sync's pages are stored by then.
func TestSyncRecountsNamesBeforeTheOutcome(t *testing.T) {
	from, to := testNow.Add(-10*day), testNow
	for name, c := range map[string]struct {
		req      Request
		failFrom int64 // the request from which LB answers 400; 0: never
		want     persistence.SyncStatus
	}{
		"incremental":        {Request{Mode: persistence.SyncIncremental}, 0, persistence.SyncOK},
		"full":               {Request{Mode: persistence.SyncFull}, 0, persistence.SyncOK},
		"range":              {Request{Mode: persistence.SyncRange, From: &from, To: &to}, 0, persistence.SyncOK},
		"failed incremental": {Request{Mode: persistence.SyncIncremental}, 2, persistence.SyncFailed},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			staleTrack(t, f)
			f.onLB(raw(day, "a", "A", "T"), raw(2*day, "b", "B", "U"), raw(3*day, "c", "C", "V"), raw(4*day, "stale", "Z", "Right"))
			f.flaky.failFrom.Store(c.failFrom)
			checked := false
			f.svc.store = atFinish{f.svc.store, func() {
				checked = true
				if got := sqlStrings(t, f.db, "SELECT title FROM tracks WHERE title IN ('wrong', 'Right')"); !slices.Equal(got, []string{"Right"}) {
					t.Errorf("titles %q when the outcome was stored", got)
				}
				if n := sqlStrings(t, f.db, "SELECT count(*) || '' FROM stale_entities"); n[0] != "0" {
					t.Errorf("%s values still queued when the outcome was stored", n[0])
				}
			}}
			if run := f.sync(t, c.req); !checked || run.Status != c.want {
				t.Fatalf("run %+v, want %s", run, c.want)
			}
		})
	}
}

// stuckRecount replaces the ingest service's recount.
type stuckRecount struct {
	*ingest.Service
	recount func(ctx context.Context) error
}

func (s stuckRecount) Recount(ctx context.Context) error { return s.recount(ctx) }

// The recount has no deadline, a shutdown cancels it at once, and neither that nor its failure changes the outcome.
func TestTheRecountDoesNotChangeTheOutcome(t *testing.T) {
	for name, c := range map[string]struct {
		shutdown bool
		level    string
	}{
		"fails":    {false, "WARN"},
		"shutdown": {true, "INFO"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			staleTrack(t, f)
			f.onLB(raw(day, "a", "A", "T"))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f.svc.ingester = stuckRecount{f.ingest, func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); ok {
					t.Error("the recount has a deadline")
				}
				if c.shutdown {
					cancel()
					<-ctx.Done()
				}
				return errors.New("interrupted (9)")
			}}
			j, err := f.svc.newJob(ctx, f.account, Request{Mode: persistence.SyncIncremental})
			if err != nil {
				t.Fatal(err)
			}
			f.svc.run(ctx, j)
			run, err := f.store.SyncRun(t.Context(), j.id)
			if err != nil || run.Status != persistence.SyncOK || run.Inserted != 1 || run.FinishedAt.IsZero() {
				t.Fatalf("run %+v, %v; want ok, 1 inserted", run, err)
			}
			if n := sqlStrings(t, f.db, "SELECT count(*) || '' FROM stale_entities"); n[0] != "1" {
				t.Fatalf("%s values queued, want 1", n[0])
			}
			if want := `"level":"` + c.level + `","msg":"recounting names after the sync failed"`; !strings.Contains(f.log.String(), want) {
				t.Fatalf("no %s: %s", want, f.log)
			}
		})
	}
}
