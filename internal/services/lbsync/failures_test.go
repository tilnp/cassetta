package lbsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
		{"bad body", func(f fixture) {
			f.fake.Enqueue(times(lbclient.MaxTotalAttempts, lbfake.Response{Status: http.StatusOK, Body: secret})...)
		}, ClassUpstream},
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

// logLine is the log's only line with msg, decoded.
func logLine(t *testing.T, f fixture, msg string) map[string]any {
	t.Helper()
	var found map[string]any
	for line := range strings.Lines(f.log.String()) {
		var l map[string]any
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		if l["msg"] != msg {
			continue
		}
		if found != nil {
			t.Fatalf("%q is logged twice: %s", msg, f.log)
		}
		found = l
	}
	if found == nil {
		t.Fatalf("no line %q: %s", msg, f.log)
	}
	return found
}

// ADR-0017, amendment of 2026-12-30: "sync failed" says why it is upstream, in our own words; the other classes say it
// themselves.
func TestAFailedSyncLogsItsReason(t *testing.T) {
	for _, c := range []struct {
		name    string
		answers []lbfake.Response
		class   string
		reason  any
	}{
		{"html", times(lbclient.MaxTotalAttempts, lbfake.HTMLPage(secret)), ClassUpstream, "html instead of json"},
		{"403", times(lbclient.MaxAttempts, lbfake.Response{Status: http.StatusForbidden, Body: secret}), ClassUpstream, "status 403"},
		{"404", times(1, lbfake.Response{Status: http.StatusNotFound, Body: secret}), ClassUserNotFound, nil},
	} {
		for _, mode := range []persistence.SyncMode{persistence.SyncIncremental, persistence.SyncFull} {
			t.Run(c.name+", "+string(mode), func(t *testing.T) {
				f := newFixture(t)
				f.onLB(raw(day, "a", "A", "T"))
				f.fake.Enqueue(c.answers...)
				run := f.sync(t, Request{Mode: mode})
				if run.Status != persistence.SyncFailed || run.Error != c.class || run.Fetched != 0 {
					t.Fatalf("run %+v, want %s", run, c.class)
				}
				line := logLine(t, f, "sync failed")
				if line["class"] != c.class || line["reason"] != c.reason || line["level"] != "WARN" {
					t.Fatalf("line %v, want the class %s and the reason %v", line, c.class, c.reason)
				}
				if log := f.log.String(); strings.Contains(log, secret) || strings.Contains(log, "rob") || strings.Contains(log, "Verifying") {
					t.Fatalf("the answer or the username is logged: %s", log)
				}
			})
		}
	}
}

// unreachableAtShutdown is an LB whose request fails just as a shutdown ends the sync, with a transport error that quotes the
// server.
type unreachableAtShutdown struct {
	LB
	entered chan struct{}
}

func (l unreachableAtShutdown) Walk(ctx context.Context, _ string, _ lbclient.Window, _ func([]lbclient.Listen) error) error {
	close(l.entered)
	<-ctx.Done()
	return fmt.Errorf("lbclient: listens: %w: %w", lbclient.ErrUnreachable, errors.New(secret))
}

// An interrupted sync logs its error, but never a transport error's text, which can quote what the server sent (ADR-0020).
func TestAnInterruptedSyncLogsNoUpstreamText(t *testing.T) {
	f := newFixture(t)
	lb := unreachableAtShutdown{f.svc.lb, make(chan struct{})}
	f.svc.lb = lb
	if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental}); err != nil {
		t.Fatal(err)
	}
	<-lb.entered
	f.svc.Close() // returns once the job has ended
	line := logLine(t, f, "sync failed")
	if line["class"] != ClassInterrupted || line["err"] != "unreachable" || strings.Contains(f.log.String(), secret) {
		t.Fatalf("line %v, want interrupted and unreachable, without the server's text", line)
	}
}

// HTML pages in the middle of a sync, before several of its pages and the listen-count, change nothing: every listen is
// stored, none counted twice.
func TestHTMLPagesInTheMiddleOfASync(t *testing.T) {
	for _, mode := range []persistence.SyncMode{persistence.SyncIncremental, persistence.SyncFull} {
		t.Run(string(mode), func(t *testing.T) {
			f := newFixture(t)
			for i := range 7 { // several pages; two listens share a second across a page boundary
				f.onLB(raw(time.Duration(i/2+1)*day, fmt.Sprintf("m%d", i), "A", fmt.Sprintf("T%d", i)))
			}
			f.flaky.html.Store(3) // three HTML pages before every good answer
			run := f.sync(t, Request{Mode: mode})
			if run.Status != persistence.SyncOK || run.Error != "" || run.Fetched != 7 || run.Inserted != 7 || run.Updated != 0 || run.Vanished != 0 {
				t.Fatalf("run %+v, want ok with 7 fetched and new", run)
			}
			if mode == persistence.SyncFull && (!run.Reconciled || run.Mismatch || run.LBCount != 7 || run.LocalCount != 7) {
				t.Fatalf("run %+v, want 7 of 7 reconciled", run)
			}
			got := sqlStrings(t, f.db, "SELECT recording_msid FROM listens ORDER BY recording_msid")
			if !slices.Equal(got, []string{"m0", "m1", "m2", "m3", "m4", "m5", "m6"}) {
				t.Fatalf("stored %v", got)
			}
			if good, all := len(f.fake.Requests()), int(f.flaky.n.Load()); good < 4 || all != 4*good {
				t.Fatalf("%d requests for %d good answers, want 4 each and several pages", all, good)
			}
			noViolations(t, f)
		})
	}
}

// Close interrupts a running sync: a full sync stopped while it fetches fails as interrupted, the listens as they were
// and its staging cleared at the next start.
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
	if err := f.svc.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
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

// stuckStore holds up a sync's follow-up work, AfterBulkWrite and ClearStaging, until its context ends, then fails as
// the database does when a statement is interrupted: with an error of its own. entered is signaled at each.
type stuckStore struct {
	*bulkStore
	entered chan struct{}
}

func (s stuckStore) stuck(ctx context.Context) error {
	s.entered <- struct{}{}
	<-ctx.Done()
	return errors.New("interrupted (9)")
}

func (s stuckStore) AfterBulkWrite(ctx context.Context, _ persistence.BulkKind) error {
	return s.stuck(ctx)
}

func (s stuckStore) ClearStaging(ctx context.Context, _ int64) error { return s.stuck(ctx) }

// followUps are syncs that end with each follow-up step, and how the run ends.
var followUps = map[string]struct {
	mode     persistence.SyncMode
	failFrom int64 // the request from which LB answers 400; 0: never
	status   persistence.SyncStatus
	class    string
	inserted int64
	log      string // the step's log line when it fails
}{
	"statistics after an incremental sync": {
		persistence.SyncIncremental, 0, persistence.SyncOK, "", 3, "statistics refresh after the sync failed",
	},
	"statistics after a full sync": {
		persistence.SyncFull, 0, persistence.SyncOK, "", 3, "statistics refresh after the sync failed",
	},
	"staging after a failed full sync": { // the first page is staged, the second request fails
		persistence.SyncFull, 2, persistence.SyncFailed, ClassUpstream, 0, "clearing the sync's staging failed",
	},
}

// A follow-up step that uses up its deadline doesn't take the outcome's: the run ends with its status and counts.
func TestSlowFollowUpStillStoresTheOutcome(t *testing.T) {
	for name, c := range followUps {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.onLB(raw(day, "a", "A", "T"), raw(2*day, "b", "B", "U"), raw(3*day, "c", "C", "V"))
			f.flaky.failFrom.Store(c.failFrom)
			f.svc.finishTimeout = time.Second
			f.svc.store = stuckStore{f.store, make(chan struct{}, 1)}
			run := f.sync(t, Request{Mode: c.mode})
			if run.Status != c.status || run.Error != c.class || run.Inserted != c.inserted || run.Fetched == 0 ||
				run.FinishedAt.IsZero() {
				t.Fatalf("run %+v, want %s %q with %d inserted", run, c.status, c.class, c.inserted)
			}
			if !strings.Contains(f.log.String(), `"level":"WARN","msg":"`+c.log+`"`) {
				t.Fatalf("no warning: %s", f.log)
			}
		})
	}
}

// A shutdown during a follow-up step cancels it at once and the outcome is still stored, well within Docker's default
// 10 s stop grace period: a run that had failed keeps its class. Staging left behind is cleared at the next start.
func TestShutdownDuringAFollowUpStoresTheOutcome(t *testing.T) {
	for name, c := range followUps {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.onLB(raw(day, "a", "A", "T"), raw(2*day, "b", "B", "U"), raw(3*day, "c", "C", "V"))
			f.flaky.failFrom.Store(c.failFrom)
			stuck := stuckStore{f.store, make(chan struct{}, 1)}
			f.svc.store = stuck
			started, err := f.svc.Start(adminCtx(t), Request{Mode: c.mode})
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-stuck.entered:
			case <-time.After(10 * time.Second):
				t.Fatal("the sync never reached the follow-up step")
			}
			begin := time.Now()
			f.svc.Close() // returns once the job has ended
			if took := time.Since(begin); took > 5*time.Second {
				t.Errorf("the shutdown took %v", took)
			}
			run, err := f.store.SyncRun(t.Context(), started.ID)
			if err != nil || run.Status != c.status || run.Error != c.class || run.Inserted != c.inserted ||
				run.FinishedAt.IsZero() {
				t.Fatalf("run %+v, %v, want %s %q with %d inserted", run, err, c.status, c.class, c.inserted)
			}
			if log := f.log.String(); !strings.Contains(log, `"level":"INFO","msg":"`+c.log+`"`) {
				t.Fatalf("a shutdown is no warning: %s", log)
			}
			if err := f.svc.CleanUp(t.Context()); err != nil {
				t.Fatal(err)
			}
			if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM staging_listens"); n[0] != "0" {
				t.Fatalf("%s staged listens left after the next start's cleanup", n[0])
			}
		})
	}
}
