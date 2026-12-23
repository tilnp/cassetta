package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/lbsync"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// syncFixture is the API over the real sync service: a migrated database with the account "rob", the real ingest
// path, the job lock and the fake LB (no request waits).
type syncFixture struct {
	h    http.Handler
	svc  *lbsync.Service
	lock *joblock.Lock
	fake *lbfake.Server
}

func newSyncFixture(t *testing.T, opts lbsync.Options) syncFixture {
	t.Helper()
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	tz, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, tz); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateAccount(t.Context(), "rob", true, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	fake := lbfake.New()
	fake.AddUser("rob")
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	lb, err := lbclient.New(lbclient.Options{
		HTTP: srv.Client(), BaseURL: srv.URL, Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
	})
	if err != nil {
		t.Fatal(err)
	}
	lock := joblock.New(dir)
	svc := lbsync.NewService(store, ingest.NewService(store, nil), lb, lock, opts)
	t.Cleanup(svc.Close)
	return syncFixture{h: api.NewHandler(api.Options{Auth: &fakeAuth{}, Syncs: svc}), svc: svc, lock: lock, fake: fake}
}

func (f syncFixture) post(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	return serve(t, f.h, asAdminReq(jsonPost(t, "/api/syncs", body)))
}

func (f syncFixture) get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	rec := serve(t, f.h, asAdminReq(newReq(t, http.MethodGet, path, nil)))
	var out map[string]any
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, out
}

// The manual trigger: 202 with the run and its Location, the run read there until it is done, and the list.
func TestStartSyncThroughTheAPI(t *testing.T) {
	f := newSyncFixture(t, lbsync.Options{})
	f.fake.Add("rob", lbfake.Listen(1_700_000_000, "a", "A", "T"), lbfake.Listen(1_700_000_100, "b", "B", "U"))
	rec := f.post(t, `{"mode": "full"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST: %d %s", rec.Code, rec.Body)
	}
	var started map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	if started["status"] != "running" || started["mode"] != "full" || started["error"] != nil {
		t.Fatalf("POST body %s", rec.Body)
	}
	location := rec.Header().Get("Location")
	if location != "/api/syncs/1" {
		t.Fatalf("Location %q", location)
	}
	f.svc.Wait()
	code, run := f.get(t, location)
	if code != http.StatusOK || run["status"] != "ok" || run["fetched"] != 2.0 || run["inserted"] != 2.0 ||
		run["finishedAt"] == nil {
		t.Fatalf("GET %s: %d %v", location, code, run)
	}
	rec2, ok := run["reconciliation"].(map[string]any)
	if !ok || rec2["lbCount"] != 2.0 || rec2["localCount"] != 2.0 || rec2["mismatch"] != false {
		t.Fatalf("reconciliation %v", run["reconciliation"])
	}
	code, list := f.get(t, "/api/syncs")
	if syncs, _ := list["syncs"].([]any); code != http.StatusOK || len(syncs) != 1 {
		t.Fatalf("GET /api/syncs: %d %v", code, list)
	}
	if code, _ := f.get(t, "/api/syncs?limit=0"); code != http.StatusBadRequest {
		t.Fatalf("limit 0: %d", code)
	}
}

// Before setup there is no account to sync: a conflict of its own problem type (ADR-0025).
func TestSyncBeforeSetup(t *testing.T) {
	_, store, _, lock := settingsFixture(t)
	svc := lbsync.NewService(store, ingest.NewService(store, nil), nil, lock, lbsync.Options{})
	t.Cleanup(svc.Close)
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Syncs: svc})
	rec := serve(t, h, asAdminReq(jsonPost(t, "/api/syncs", `{"mode": "full"}`)))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), problemURI("setup-required")) {
		t.Fatalf("got %d %s, want 409 setup-required", rec.Code, rec.Body)
	}
}

// The refusals: 400 for a bad request (the schema's, then the service's rules), 401 for a guest, 409 while another
// job holds the lock, 429 with Retry-After past the rate limit, 404 for an unknown run.
func TestStartSyncRefusals(t *testing.T) {
	f := newSyncFixture(t, lbsync.Options{RateBurst: 1})
	for body, want := range map[string]string{
		`{"mode": "sometimes"}`:                            `"/mode"`,
		`{"mode": "range"}`:                                `"/from"`,
		`{"mode": "full", "from": "2026-01-01T00:00:00Z"}`: `"rangeOnly"`,
		`{"mode": "range", "from": "2026-01-02T00:00:00Z", "to": "2026-01-01T00:00:00Z"}`: `"afterFrom"`,
		// The zero instant is a value sent, not an absent one.
		`{"mode": "full", "from": "0001-01-01T00:00:00Z"}`:                                `"rangeOnly"`,
		`{"mode": "range", "from": "0001-01-01T00:00:00Z", "to": "2026-01-01T00:00:00Z"}`: `"minimum"`,
		`{"mode": "range", "from": "2026-01-01T00:00:00Z", "to": "0001-01-01T00:00:00Z"}`: `"afterFrom"`,
	} {
		if rec := f.post(t, body); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %d %s, want 400 naming %s", body, rec.Code, rec.Body, want)
		}
	}
	if rec := serve(t, f.h, jsonPost(t, "/api/syncs", `{"mode": "full"}`)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("a guest: %d", rec.Code)
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	if rec := f.post(t, `{"mode": "full"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), problemURI("job-running")) {
		t.Fatalf("while locked: %d %s, want 409 job-running", rec.Code, rec.Body)
	}
	_ = release()
	if rec := f.post(t, `{"mode": "incremental"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("the token was given back, then used: %d %s", rec.Code, rec.Body)
	}
	f.svc.Wait()
	rec := f.post(t, `{"mode": "incremental"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("past the rate limit: %d %v", rec.Code, rec.Header())
	}
	if code, _ := f.get(t, "/api/syncs/99"); code != http.StatusNotFound {
		t.Fatalf("an unknown run: %d", code)
	}
}

func TestSyncsWithoutAServiceAre503(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	for _, r := range []*http.Request{
		asAdminReq(jsonPost(t, "/api/syncs", `{"mode": "full"}`)),
		asAdminReq(newReq(t, http.MethodGet, "/api/syncs", nil)),
		asAdminReq(newReq(t, http.MethodGet, "/api/syncs/1", nil)),
	} {
		if rec := serve(t, h, r); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: %d", r.Method, r.URL, rec.Code)
		}
	}
}

// A leap second is a date-time to RFC 3339 but not to Go: it is refused by the validator, which names the field, not by
// the decoder, which can't.
func TestALeapSecondNamesItsField(t *testing.T) {
	f := newSyncFixture(t, lbsync.Options{})
	for body, want := range map[string]string{
		`{"mode":"range","from":"2026-12-31T23:59:60Z","to":"2027-01-02T00:00:00Z"}`:      "/from:format",
		`{"mode":"range","from":"2026-12-30T00:00:00Z","to":"2026-12-31T23:59:60Z"}`:      "/to:format",
		`{"mode":"range","from":"2027-01-01T00:59:60+01:00","to":"2027-01-02T00:00:00Z"}`: "/from:format",
		`{"mode":"range","from":"2026-02-30T00:00:00Z","to":"2027-01-02T00:00:00Z"}`:      "/from:format",
		`{"mode":"range","from":"2026-12-30t00:00:00z","to":"2027-01-02T00:00:00Z"}`:      "/from:format",
	} {
		rec := f.post(t, body)
		if got := problemFields(t, rec); rec.Code != http.StatusBadRequest || len(got) != 1 || got[0] != want {
			t.Errorf("%s: %d %v, want a 400 %s", body, rec.Code, got, want)
		}
		if strings.Contains(rec.Body.String(), "2026-") {
			t.Errorf("the answer quotes the value: %s", rec.Body)
		}
	}
	if rec := f.post(t, `{"mode":"range","from":"2026-12-30T00:00:00.5+01:00","to":"2026-12-31T23:59:59Z"}`); rec.Code != http.StatusAccepted {
		t.Errorf("a valid range: %d %s", rec.Code, rec.Body)
	}
	f.svc.Wait()
}
