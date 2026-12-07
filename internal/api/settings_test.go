package api_test

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// settingsHandler is the handler with the settings service on a fresh, seeded database (Europe/Ljubljana).
func settingsHandler(t *testing.T) (http.Handler, *sqlite.Store) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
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
	return api.NewHandler(api.Options{Auth: &fakeAuth{}, Settings: settings.NewService(store)}), store
}

func getSettings(t *testing.T, h http.Handler, r *http.Request) (int, string) {
	t.Helper()
	rec := serve(t, h, r)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestGetSettings(t *testing.T) {
	h, store := settingsHandler(t)
	req := func() *http.Request { return asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)) }
	if code, body := getSettings(t, h, req()); code != 200 || body != `{"lbUsername":null,"timezone":"Europe/Ljubljana"}` {
		t.Fatalf("a fresh database: %d %s", code, body)
	}
	if _, err := store.CreateAccount(t.Context(), "rob", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if code, body := getSettings(t, h, req()); code != 200 || body != `{"lbUsername":"rob","timezone":"Europe/Ljubljana"}` {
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
