package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/lbsync"
	"github.com/tilnp/cassetta/internal/version"
)

// lbServer is the fake LB the in-process serve syncs with: no test ever reaches ListenBrainz, whatever the
// scheduler does. Without useFakeLB it knows no user, so a sync fails as user_not_found.
var (
	lbMu     sync.Mutex
	lbServer *httptest.Server

	// caaServer is the same for the Cover Art Archive. Without useFakeCAA it has no covers.
	caaServer *httptest.Server
)

func TestMain(m *testing.M) {
	if cmd := os.Getenv(commandEnv); cmd != "" { // a test's child process (commandProcess)
		os.Exit(run([]string{cmd}, os.Stdout, os.Stderr))
	}
	lbServer = httptest.NewServer(lbfake.New())
	newLB = func(userAgent string, logger *slog.Logger) lbsync.LB {
		lbMu.Lock()
		srv := lbServer
		lbMu.Unlock()
		c, err := lbclient.New(lbclient.Options{
			HTTP: srv.Client(), BaseURL: srv.URL, Logger: logger, UserAgent: userAgent,
			Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
		})
		if err != nil {
			panic(err)
		}
		return c
	}
	caaServer = httptest.NewServer(caafake.New())
	newArchive = func(userAgent string) art.Archive {
		lbMu.Lock()
		srv := caaServer
		lbMu.Unlock()
		c, err := caaclient.New(caaclient.Options{HTTP: srv.Client(), BaseURL: srv.URL, UserAgent: userAgent})
		if err != nil {
			panic(err)
		}
		return c
	}
	code := m.Run()
	lbServer.Close()
	caaServer.Close()
	os.Exit(code)
}

// useFakeLB points the next serve's syncs at a new fake LB.
func useFakeLB(t *testing.T) *lbfake.Server {
	t.Helper()
	fake := lbfake.New()
	srv := httptest.NewServer(fake)
	lbMu.Lock()
	prev := lbServer
	lbServer = srv
	lbMu.Unlock()
	t.Cleanup(func() {
		lbMu.Lock()
		lbServer = prev
		lbMu.Unlock()
		srv.Close()
	})
	return fake
}

// waitForLogWhere waits until a JSON log line with msg satisfies ok, and returns it.
func waitForLogWhere(t *testing.T, buf *syncBuffer, msg string, ok func(map[string]any) bool) map[string]any {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for line := range strings.SplitSeq(buf.String(), "\n") {
			var m map[string]any
			if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == msg && ok(m) {
				return m
			}
		}
	}
	t.Fatalf("no matching %q log line; stderr:\n%s", msg, buf.String())
	return nil
}

type syncRun struct {
	Status         string          `json:"status"`
	Error          *string         `json:"error"`
	Fetched        int64           `json:"fetched"`
	Inserted       int64           `json:"inserted"`
	Reconciliation *map[string]any `json:"reconciliation"`
}

func pollSync(t *testing.T, url, cookie string) syncRun {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		r := call(t, http.MethodGet, url, cookie, "")
		var run syncRun
		if r.status != 200 || json.Unmarshal([]byte(r.body), &run) != nil {
			t.Fatalf("GET %s: %d %s", url, r.status, r.body)
		}
		if run.Status != "running" || time.Now().After(deadline) {
			return run
		}
	}
}

// The real server syncs with (a fake) ListenBrainz: the runs a crash left running fail as interrupted at startup, a
// manual full sync stores the listens and is reconciled. Every request to LB carries the
// User-Agent with CASSETTA_CONTACT, which is never logged.
func TestServeSyncs(t *testing.T) {
	setServeEnv(t)
	const contact = "ops-contact@example.org"
	t.Setenv("CASSETTA_CONTACT", contact)
	dataDir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dataDir)
	db, err := openDB(t.Context(), dataDir, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	acct, err := store.CreateAccount(t.Context(), "rob", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	stale, err := store.CreateSyncRun(t.Context(), acct.ID, persistence.SyncFull, persistence.SyncRunning, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.StageListens(t.Context(), stale, []persistence.StagedListen{
		{ListenedAt: 1, RecordingMSID: "m", ArtistName: "A", TrackName: "T"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	fake := useFakeLB(t)
	fake.AddUser("rob")
	fake.Add("rob", lbfake.Listen(1_700_000_000, "a", "Artist A", "Song 1"), lbfake.Listen(1_700_000_300, "b", "Artist B", "Song 2"))

	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	cookie := login(t, base)
	if run := pollSync(t, fmt.Sprintf("%s/api/syncs/%d", base, stale), cookie); run.Status != "failed" ||
		run.Error == nil || *run.Error != "interrupted" {
		t.Fatalf("the sync a crash interrupted: %+v", run)
	}

	r := call(t, http.MethodPost, base+"/api/syncs", cookie, `{"mode":"full"}`)
	location := r.header.Get("Location")
	if r.status != 202 || !strings.HasPrefix(location, "/api/syncs/") {
		t.Fatalf("POST /api/syncs: %d %q %s", r.status, location, r.body)
	}
	run := pollSync(t, base+location, cookie)
	if run.Status != "ok" || run.Fetched != 2 || run.Inserted != 2 || run.Reconciliation == nil ||
		(*run.Reconciliation)["mismatch"] != false {
		t.Fatalf("the sync: %+v", run)
	}
	// The stats service is wired: a guest's all-time totals count the synced listens (warmed by the sync).
	if r := call(t, http.MethodGet, base+"/api/stats/totals?timeframe=all-time", "", ""); r.status != 200 ||
		!strings.Contains(r.body, `"plays":2`) || !strings.Contains(r.body, `"artists":2`) {
		t.Fatalf("GET /api/stats/totals: %d %s", r.status, r.body)
	}
	if strings.Contains(stderr.String(), "rob") {
		t.Fatalf("the username is logged:\n%s", stderr)
	}
	if strings.Contains(stderr.String(), contact) {
		t.Fatalf("the contact is logged:\n%s", stderr)
	}
	reqs := fake.Requests()
	if len(reqs) == 0 {
		t.Fatal("no request reached LB")
	}
	for _, req := range reqs {
		if want := "cassetta/" + version.String() + " (" + contact + ")"; req.UserAgent != want {
			t.Fatalf("User-Agent %q, want %q", req.UserAgent, want)
		}
	}
}

// The User-Agent names the application and its version, and the operator's contact when one is set (question 26).
func TestUserAgent(t *testing.T) {
	v := version.String()
	if got := userAgent(""); got != "cassetta/"+v {
		t.Errorf("no contact: %q", got)
	}
	if got := userAgent("https://example.org/me"); got != "cassetta/"+v+" (https://example.org/me)" {
		t.Errorf("a contact: %q", got)
	}
}

// A schedule change and a zone change wake the scheduler at once: no restart.
func TestServeWakesTheScheduler(t *testing.T) {
	setServeEnv(t)
	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	waitForLog(t, stderr, "next scheduled sync") // on by default
	cookie := login(t, base)

	if r := call(t, http.MethodPut, base+"/api/settings/sync-schedule", cookie, `{"enabled":false,"intervalHours":1}`); r.status != 200 {
		t.Fatalf("PUT sync-schedule: %d %s", r.status, r.body)
	}
	waitForLog(t, stderr, "scheduled syncs are off")
	if r := call(t, http.MethodPut, base+"/api/settings/sync-schedule", cookie, `{"enabled":true,"intervalHours":1}`); r.status != 200 {
		t.Fatalf("PUT sync-schedule: %d %s", r.status, r.body)
	}
	if r := call(t, http.MethodPut, base+"/api/settings/timezone", cookie, `{"timezone":"Asia/Kolkata"}`); r.status != 202 {
		t.Fatalf("PUT timezone: %d %s", r.status, r.body)
	}
	waitForLogWhere(t, stderr, "next scheduled sync", func(m map[string]any) bool {
		at, _ := m["at"].(string)
		return strings.HasSuffix(at, ":00:00+05:30") // hourly, in the new zone
	})
}
