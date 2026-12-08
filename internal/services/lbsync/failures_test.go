package lbsync

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// secret is upstream text: it must reach neither the stored run nor the log (ADR-0025).
const secret = "secret-upstream-text"

func times(n int, r lbfake.Response) []lbfake.Response {
	out := make([]lbfake.Response, n)
	for i := range out {
		out[i] = r
	}
	return out
}

// failingIngest fails every batch, as a broken database would.
type failingIngest struct{ *ingest.Service }

func (failingIngest) IngestBatch(context.Context, int64, listen.Origin, []listen.Raw) (ingest.Result, error) {
	return ingest.Result{}, errors.New("database exploded")
}

// Each failure is stored as its class, a fixed name: no upstream text in the run or the log.
func TestFailureClasses(t *testing.T) {
	rateLimited := lbfake.Response{Status: http.StatusTooManyRequests, Body: secret, Header: http.Header{
		"X-Ratelimit-Reset-In": {"1"},
	}}
	for _, c := range []struct {
		name  string
		setup func(f fixture)
		class string
	}{
		{"404", func(f fixture) { f.fake.Enqueue(lbfake.Response{Status: http.StatusNotFound, Body: secret}) }, ClassUserNotFound},
		{"429", func(f fixture) { f.fake.Enqueue(times(lbclient.MaxAttempts, rateLimited)...) }, ClassRateLimited},
		{"5xx", func(f fixture) {
			f.fake.Enqueue(times(lbclient.MaxAttempts, lbfake.Response{Status: http.StatusBadGateway, Body: secret})...)
		}, ClassUpstream},
		{"bad body", func(f fixture) { f.fake.Enqueue(lbfake.Response{Status: http.StatusOK, Body: secret}) }, ClassUpstream},
		{"hang-up", func(f fixture) { f.flaky.hangUp.Store(true) }, ClassUnreachable},
		{"database", func(f fixture) { f.svc.ingester = failingIngest{f.ingest} }, ClassInternal},
	} {
		for _, mode := range []persistence.SyncMode{persistence.SyncIncremental, persistence.SyncFull} {
			f := newFixture(t)
			f.onLB(raw(day, "a", "A", "T"))
			c.setup(f)
			if mode == persistence.SyncFull && c.class == ClassInternal {
				f.svc.ingester = failingRemove{f.ingest}
			}
			run := f.sync(t, Request{Mode: mode})
			if run.Status != persistence.SyncFailed || run.Error != c.class {
				t.Fatalf("%s, %s: run %+v, want %s", c.name, mode, run, c.class)
			}
			stored := strings.Join(sqlStrings(t, f.db, "SELECT ifnull(error, '') || ifnull(rejected, '') FROM sync_runs"), "")
			if strings.Contains(stored, secret) || strings.Contains(f.log.String(), secret) {
				t.Fatalf("%s, %s: upstream text stored or logged:\n%s\n%s", c.name, mode, stored, f.log)
			}
			if strings.Contains(f.log.String(), "rob") {
				t.Fatalf("%s, %s: the username is logged: %s", c.name, mode, f.log)
			}
		}
	}
}

// Close interrupts a running sync: a full sync stopped while it fetches fails as interrupted, its staging cleared
// and the listens as they were.
func TestCloseInterruptsARunningSync(t *testing.T) {
	f := newFixture(t)
	f.importListens(t, raw(5*day, "a", "A", "T"))
	f.onLB(raw(day, "b", "B", "U"), raw(2*day, "c", "C", "V"), raw(3*day, "d", "D", "W"), raw(4*day, "e", "E", "X"))
	before := dump(t, f.db)
	f.flaky.blockFrom.Store(2) // the first page is staged, the second request hangs
	run, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncFull})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-f.flaky.blocked:
	case <-time.After(10 * time.Second):
		t.Fatal("the sync never reached the second page")
	}
	f.svc.Close() // returns once the job has ended
	stored, err := f.store.SyncRun(t.Context(), run.ID)
	if err != nil || stored.Status != persistence.SyncFailed || stored.Error != ClassInterrupted {
		t.Fatalf("run %+v, %v", stored, err)
	}
	if after := dump(t, f.db); !slices.Equal(before, after) {
		t.Fatalf("live data changed:\nbefore %q\nafter  %q", before, after)
	}
	if !strings.Contains(f.log.String(), `"class":"interrupted"`) {
		t.Fatalf("log %s", f.log)
	}
}

// At startup, the runs a crash left running fail as interrupted and their staging is cleared.
func TestCleanUpAtStartup(t *testing.T) {
	f := newFixture(t)
	id, err := f.store.CreateSyncRun(t.Context(), f.account.ID, persistence.SyncFull, persistence.SyncRunning, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.StageListens(t.Context(), id, []persistence.StagedListen{
		{ListenedAt: 1, RecordingMSID: "m", ArtistName: "A", TrackName: "T"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	run, err := f.store.SyncRun(t.Context(), id)
	if err != nil || run.Status != persistence.SyncFailed || run.Error != ClassInterrupted || run.FinishedAt.IsZero() {
		t.Fatalf("run %+v, %v", run, err)
	}
	if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM staging_listens"); n[0] != "0" {
		t.Fatalf("%s staged listens left", n[0])
	}
}

// While another process holds the job lock, its sync may own those runs: CleanUp leaves them.
func TestCleanUpLeavesAnotherProcesssRuns(t *testing.T) {
	f := newFixture(t)
	id, err := f.store.CreateSyncRun(t.Context(), f.account.ID, persistence.SyncFull, persistence.SyncRunning, testNow)
	if err != nil {
		t.Fatal(err)
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	if err := f.svc.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if run, err := f.store.SyncRun(t.Context(), id); err != nil || run.Status != persistence.SyncRunning {
		t.Fatalf("run %+v, %v", run, err)
	}
}
