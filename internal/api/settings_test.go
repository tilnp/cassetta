package api_test

import (
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/timezone"
)

// settingsHandler is the handler with the settings and timezone services on a fresh, seeded database
// (Europe/Ljubljana).
func settingsHandler(t *testing.T) (http.Handler, *sqlite.Store) {
	t.Helper()
	h, store, _, _ := settingsFixture(t)
	return h, store
}

func settingsFixture(t *testing.T) (http.Handler, *sqlite.Store, *timezone.Service, *joblock.Lock) {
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
	loc, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, loc); err != nil {
		t.Fatal(err)
	}
	lock := joblock.New(dir)
	tz := timezone.NewService(store, lock, slog.New(slog.DiscardHandler))
	t.Cleanup(tz.Wait)
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Settings: settings.NewService(store), Timezone: tz})
	return h, store, tz, lock
}

func getSettings(t *testing.T, h http.Handler, r *http.Request) (int, string) {
	t.Helper()
	rec := serve(t, h, r)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestGetSettings(t *testing.T) {
	h, store := settingsHandler(t)
	req := func() *http.Request { return asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)) }
	if code, body := getSettings(t, h, req()); code != 200 || body != `{"lbUsername":null,"timezone":"Europe/Ljubljana","timezoneRebuild":{"state":"idle","zone":null}}` {
		t.Fatalf("a fresh database: %d %s", code, body)
	}
	if _, err := store.CreateAccount(t.Context(), "rob", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if code, body := getSettings(t, h, req()); code != 200 || body != `{"lbUsername":"rob","timezone":"Europe/Ljubljana","timezoneRebuild":{"state":"idle","zone":null}}` {
		t.Fatalf("after setup: %d %s", code, body)
	}
	if code, _ := getSettings(t, h, newReq(t, http.MethodGet, "/api/settings", nil)); code != 401 {
		t.Fatalf("a guest: %d, want 401", code)
	}
}

func TestGetSettingsWithoutAServiceIs503(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	if code, _ := getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil))); code != 503 {
		t.Fatalf("got %d, want 503", code)
	}
}

func putTimezone(t *testing.T, h http.Handler, body string) (int, string) {
	t.Helper()
	r := asAdminReq(newReq(t, http.MethodPut, "/api/settings/timezone", strings.NewReader(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	rec := serve(t, h, r)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestSetTimezoneThroughTheAPI(t *testing.T) {
	h, _, tz, _ := settingsFixture(t)
	code, body := putTimezone(t, h, `{"timezone":"America/New_York"}`)
	if code != http.StatusAccepted || body != `{"state":"running","zone":"America/New_York"}` {
		t.Fatalf("PUT = %d %s, want 202 running", code, body)
	}
	tz.Wait()
	_, body = getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)))
	if body != `{"lbUsername":null,"timezone":"America/New_York","timezoneRebuild":{"state":"ok","zone":"America/New_York"}}` {
		t.Fatalf("settings after the change: %s", body)
	}
}

func TestSetTimezoneRefusals(t *testing.T) {
	h, _, tz, lock := settingsFixture(t)
	for _, body := range []string{`{"timezone":"Not/AZone"}`, `{"timezone":"Local"}`, `{"timezone":""}`} {
		code, resp := putTimezone(t, h, body)
		if code != http.StatusBadRequest || !strings.Contains(resp, `"path":"/timezone"`) || strings.Contains(resp, "AZone") {
			t.Fatalf("%s: %d %s, want 400 naming /timezone without the value", body, code, resp)
		}
	}
	release, err := lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := putTimezone(t, h, `{"timezone":"America/New_York"}`); code != http.StatusConflict {
		t.Fatalf("another job holds the lock: %d, want 409", code)
	}
	_ = release()
	r := newReq(t, http.MethodPut, "/api/settings/timezone", strings.NewReader(`{"timezone":"America/New_York"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	if rec := serve(t, h, r); rec.Code != http.StatusUnauthorized {
		t.Fatalf("a guest: %d, want 401", rec.Code)
	}
	if st := tz.Status(); st.State != timezone.StateIdle {
		t.Fatalf("a refused change started: %+v", st)
	}
}

func TestSetTimezoneWithoutAServiceIs503(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	if code, _ := putTimezone(t, h, `{"timezone":"America/New_York"}`); code != 503 {
		t.Fatalf("got %d, want 503", code)
	}
}
