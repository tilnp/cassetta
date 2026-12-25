package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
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
	if code, body := getSettings(t, h, req()); code != 200 || !sameJSON(t, body, `{"guestAccess":{"heatmap":true,"showMore":false,"timeframes":["last-30-days","last-365-days","month","year","all-time"]},"lbUsername":null,"timezone":"Europe/Ljubljana","syncSchedule":{"enabled":true,"intervalHours":6},"coverArt":{"enabled":true},"timezoneRebuild":{"state":"idle","zone":null}}`) {
		t.Fatalf("a fresh database: %d %s", code, body)
	}
	if _, err := store.CreateAccount(t.Context(), "rob", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if code, body := getSettings(t, h, req()); code != 200 || !sameJSON(t, body, `{"guestAccess":{"heatmap":true,"showMore":false,"timeframes":["last-30-days","last-365-days","month","year","all-time"]},"lbUsername":"rob","timezone":"Europe/Ljubljana","syncSchedule":{"enabled":true,"intervalHours":6},"coverArt":{"enabled":true},"timezoneRebuild":{"state":"idle","zone":null}}`) {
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
	if !sameJSON(t, body, `{"guestAccess":{"heatmap":true,"showMore":false,"timeframes":["last-30-days","last-365-days","month","year","all-time"]},"lbUsername":null,"timezone":"America/New_York","syncSchedule":{"enabled":true,"intervalHours":6},"coverArt":{"enabled":true},"timezoneRebuild":{"state":"ok","zone":"America/New_York"}}`) {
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
	if code, body := putTimezone(t, h, `{"timezone":"America/New_York"}`); code != http.StatusConflict || !strings.Contains(body, problemURI("job-running")) {
		t.Fatalf("another job holds the lock: %d %s, want 409 job-running", code, body)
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

// Once shutdown has begun no change starts: the generic 503, which the spec declares.
func TestSetTimezoneWhileShuttingDownIs503(t *testing.T) {
	h, _, tz, _ := settingsFixture(t)
	tz.Close()
	r := asAdminReq(newReq(t, http.MethodPut, "/api/settings/timezone", strings.NewReader(`{"timezone":"Asia/Tokyo"}`)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	rec := serve(t, h, r)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d %s, want 503", rec.Code, rec.Body)
	}
	validateResponse(t, r, rec)
}

func TestSetTimezoneWithoutAServiceIs503(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	if code, _ := putTimezone(t, h, `{"timezone":"America/New_York"}`); code != 503 {
		t.Fatalf("got %d, want 503", code)
	}
}

func putGuestAccess(t *testing.T, h http.Handler, body string) (int, string) {
	t.Helper()
	r := asAdminReq(newReq(t, http.MethodPut, "/api/settings/guest-access", strings.NewReader(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	rec := serve(t, h, r)
	validateResponse(t, r, rec)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestSetGuestAccessThroughTheAPI(t *testing.T) {
	h, _ := settingsHandler(t)
	code, body := putGuestAccess(t, h, `{"timeframes":["all-time","day","last-7-days"],"heatmap":true,"showMore":true}`)
	if code != 200 || body != `{"heatmap":true,"showMore":true,"timeframes":["last-7-days","day","all-time"]}` {
		t.Fatalf("PUT = %d %s", code, body)
	}
	_, body = getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)))
	if !strings.Contains(body, `"guestAccess":{"heatmap":true,"showMore":true,"timeframes":["last-7-days","day","all-time"]},`) {
		t.Fatalf("settings: %s", body)
	}
	if code, body := putGuestAccess(t, h, `{"timeframes":[],"heatmap":false,"showMore":false}`); code != 200 ||
		body != `{"heatmap":false,"showMore":false,"timeframes":[]}` {
		t.Fatalf("an empty list: %d %s", code, body)
	}
}

func TestSetGuestAccessValidatesThroughTheAPI(t *testing.T) {
	h, _ := settingsHandler(t)
	for body, path := range map[string]string{
		`{"timeframes":["year","decade"],"heatmap":true,"showMore":true}`:  "/timeframes/1",
		`{"timeframes":["year","year"],"heatmap":true,"showMore":true}`:    "/timeframes",
		`{"timeframes":null,"heatmap":true,"showMore":true}`:               "/timeframes",
		`{"heatmap":true,"showMore":true}`:                                 "/timeframes",
		`{"timeframes":"all-time","heatmap":true,"showMore":true}`:         "/timeframes",
		`{"timeframes":["year"],"showMore":true}`:                          "/heatmap",
		`{"timeframes":["year"],"heatmap":"decade","showMore":true}`:       "/heatmap",
		`{"timeframes":["year"],"heatmap":null,"showMore":true}`:           "/heatmap",
		`{"timeframes":["year"],"heatmap":true}`:                           "/showMore",
		`{"timeframes":["year"],"heatmap":true,"showMore":"decade"}`:       "/showMore",
		`{"timeframes":["year"],"heatmap":true,"showMore":null}`:           "/showMore",
		`{"timeframes":["year"],"heatmap":true,"showMore":true,"other":1}`: "",
	} {
		code, resp := putGuestAccess(t, h, body)
		if code != http.StatusBadRequest || !strings.Contains(resp, `"path":"`+path+`"`) || strings.Contains(resp, "decade") {
			t.Errorf("%s: %d %s, want 400 naming %q without the value", body, code, resp, path)
		}
	}
	_, body := getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)))
	if !strings.Contains(body, `"guestAccess":{"heatmap":true,"showMore":false,"timeframes":["last-30-days","last-365-days","month","year","all-time"]},`) {
		t.Fatalf("an invalid change was stored: %s", body)
	}
}

// The spec's TimeframeKind is domain/timeframe's list, in order.
func TestSpecTimeframeKindsAreTheDomains(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range spec.Components.Schemas["TimeframeKind"].Value.Enum {
		got = append(got, fmt.Sprint(v))
	}
	var want []string
	for _, k := range timeframe.Kinds() {
		want = append(want, string(k))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("spec kinds %v, domain kinds %v", got, want)
	}
}

func putSyncSchedule(t *testing.T, h http.Handler, body string) (int, string) {
	t.Helper()
	r := asAdminReq(newReq(t, http.MethodPut, "/api/settings/sync-schedule", strings.NewReader(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(api.CSRFHeader, "1")
	rec := serve(t, h, r)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestSetSyncScheduleThroughTheAPI(t *testing.T) {
	h, _ := settingsHandler(t)
	for _, body := range []string{`{"enabled":false,"intervalHours":12}`, `{"enabled":true,"intervalHours":1}`} {
		if code, resp := putSyncSchedule(t, h, body); code != 200 || resp != body {
			t.Fatalf("PUT %s = %d %s", body, code, resp)
		}
		_, settings := getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)))
		if !strings.Contains(settings, `"syncSchedule":`+body) {
			t.Fatalf("settings after %s: %s", body, settings)
		}
	}
}

func TestSetSyncScheduleValidatesThroughTheAPI(t *testing.T) {
	h, _ := settingsHandler(t)
	for body, path := range map[string]string{
		`{"enabled":true,"intervalHours":5}`:   "/intervalHours",
		`{"enabled":true,"intervalHours":48}`:  "/intervalHours",
		`{"enabled":true,"intervalHours":"6"}`: "/intervalHours",
		`{"enabled":true}`:                     "/intervalHours",
		`{"enabled":"yes","intervalHours":6}`:  "/enabled",
		`{"intervalHours":6}`:                  "/enabled",
	} {
		code, resp := putSyncSchedule(t, h, body)
		if code != http.StatusBadRequest || !strings.Contains(resp, `"path":"`+path+`"`) {
			t.Errorf("%s: %d %s, want 400 naming %s", body, code, resp, path)
		}
	}
}

// sameJSON reports whether two JSON documents are equal, whatever their key order.
func sameJSON(t *testing.T, got, want string) bool {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("%s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("%s: %v", want, err)
	}
	return reflect.DeepEqual(g, w)
}

// 6.0 for an integer passes the validator (kin-openapi) and fails the generated decoder: still a 400 naming the
// field and the rule, and the debug log says why without the value (M1 code-review finding).
func TestABodyTheDecoderRejectsNamesTheField(t *testing.T) {
	var logBuf bytes.Buffer
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Settings: settings.NewService(store), Logger: testLogger(&logBuf)})
	// An integral value in a float literal; its text (with an exponent) can't occur in a log line's timestamp.
	code, body := putSyncSchedule(t, h, `{"enabled":true,"intervalHours":600e-2}`)
	var p struct {
		Errors []struct{ Path, Rule string } `json:"errors"`
	}
	if code != http.StatusBadRequest || json.Unmarshal([]byte(body), &p) != nil || len(p.Errors) != 1 ||
		p.Errors[0].Path != "/intervalHours" || p.Errors[0].Rule != "type" {
		t.Fatalf("got %d %s, want 400 /intervalHours type", code, body)
	}
	log := logBuf.String()
	if !strings.Contains(log, "/intervalHours type") || !strings.Contains(log, "body decoding") {
		t.Fatalf("the log doesn't say why: %s", log)
	}
	if strings.Contains(log, "600e-2") || strings.Contains(body, "600e-2") {
		t.Fatalf("the value leaked: %s %s", log, body)
	}
}

// rebuildEnds is a settings service and a timezone changer: a change to Asia/Tokyo commits and ends right after Read has
// read the old zone.
type rebuildEnds struct {
	*settings.Service
	done bool
}

func (r *rebuildEnds) Read(ctx context.Context) (settings.Settings, error) {
	st, err := r.Service.Read(ctx)
	r.done = true
	return st, err
}

func (r *rebuildEnds) Start(context.Context, string) error { return nil }

func (r *rebuildEnds) Status() timezone.Status {
	if r.done {
		return timezone.Status{State: timezone.StateOK, Zone: "Asia/Tokyo"}
	}
	return timezone.Status{State: timezone.StateRunning, Zone: "Asia/Tokyo"}
}

// An answer never says that a timezone change is done and still names the old zone: the web client asks again only while
// the change runs, so it would keep the old zone.
func TestSettingsWhileARebuildEnds(t *testing.T) {
	_, store := settingsHandler(t)
	svc := &rebuildEnds{Service: settings.NewService(store)}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Settings: svc, Timezone: svc})
	code, body := getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)))
	if code != http.StatusOK || !strings.Contains(body, `"timezone":"Europe/Ljubljana"`) ||
		!strings.Contains(body, `"timezoneRebuild":{"state":"running","zone":"Asia/Tokyo"}`) {
		t.Fatalf("got %d %s, want the old zone with the change still running", code, body)
	}
}

// PUT /api/settings/cover-art stores the setting and answers it; a guest is a 401, a request without the CSRF header a 403,
// a missing or wrong field a 400 that names it.
func TestSetCoverArtThroughTheAPI(t *testing.T) {
	h, _ := settingsHandler(t)
	put := func(body string, admin, csrf bool) (int, string) {
		t.Helper()
		r := newReq(t, http.MethodPut, "/api/settings/cover-art", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if admin {
			r = asAdminReq(r)
		}
		if csrf {
			r.Header.Set(api.CSRFHeader, "1")
		}
		rec := serve(t, h, r)
		validateResponse(t, r, rec)
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	stored := func() bool {
		t.Helper()
		_, body := getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)))
		return strings.Contains(body, `"coverArt":{"enabled":true}`)
	}
	if code, _ := put(`{"enabled":false}`, false, true); code != 401 || !stored() {
		t.Errorf("a guest: %d, stored on: %v; want 401 and no change", code, stored())
	}
	if code, _ := put(`{"enabled":false}`, true, false); code != 403 || !stored() {
		t.Errorf("without the CSRF header: %d, stored on: %v; want 403 and no change", code, stored())
	}
	for body, field := range map[string]string{
		`{}`: `{"path":"/enabled","rule":"required"}`, `{"enabled":"no"}`: `{"path":"/enabled","rule":"type"}`,
		`{"enabled":null}`: `"path":"/enabled"`,
	} {
		if code, resp := put(body, true, true); code != 400 || !strings.Contains(resp, field) || !stored() {
			t.Errorf("%s: %d %s, want 400 with %s and no change", body, code, resp, field)
		}
	}
	for _, on := range []bool{false, true} {
		body := fmt.Sprintf(`{"enabled":%v}`, on)
		if code, resp := put(body, true, true); code != 200 || resp != body || stored() != on {
			t.Errorf("%s: %d %s, stored on: %v", body, code, resp, stored())
		}
	}
}
