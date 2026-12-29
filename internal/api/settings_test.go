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
	if code, body := getSettings(t, h, req()); code != 200 || !sameJSON(t, body, `{"guestAccess":{"heatmap":true,"rewind":`+defaultRewind+`,"showMore":false,"timeframes":["last-30-days","last-365-days","all-time"]},"lbUsername":null,"timezone":"Europe/Ljubljana","syncSchedule":{"enabled":true,"intervalHours":6},"coverArt":{"enabled":true},"timezoneRebuild":{"state":"idle","zone":null},"rewindCards":`+defaultRewindCards+`}`) {
		t.Fatalf("a fresh database: %d %s", code, body)
	}
	if _, err := store.CreateAccount(t.Context(), "rob", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if code, body := getSettings(t, h, req()); code != 200 || !sameJSON(t, body, `{"guestAccess":{"heatmap":true,"rewind":`+defaultRewind+`,"showMore":false,"timeframes":["last-30-days","last-365-days","all-time"]},"lbUsername":"rob","timezone":"Europe/Ljubljana","syncSchedule":{"enabled":true,"intervalHours":6},"coverArt":{"enabled":true},"timezoneRebuild":{"state":"idle","zone":null},"rewindCards":`+defaultRewindCards+`}`) {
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
	if !sameJSON(t, body, `{"guestAccess":{"heatmap":true,"rewind":`+defaultRewind+`,"showMore":false,"timeframes":["last-30-days","last-365-days","all-time"]},"lbUsername":null,"timezone":"America/New_York","syncSchedule":{"enabled":true,"intervalHours":6},"coverArt":{"enabled":true},"timezoneRebuild":{"state":"ok","zone":"America/New_York"},"rewindCards":`+defaultRewindCards+`}`) {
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

// What guests may see of Rewind as the API writes it: the default, and another one.
const (
	defaultRewind = `{"allTime":false,"listeningHabits":false,"month":{"enabled":true,"lookback":12,"unlimited":false},"singleDays":false,` +
		`"week":{"enabled":false,"lookback":4,"unlimited":false},"year":{"enabled":true,"lookback":5,"unlimited":false}}`
	otherRewind = `{"allTime":true,"listeningHabits":true,"month":{"enabled":false,"lookback":0,"unlimited":false},"singleDays":true,` +
		`"week":{"enabled":true,"lookback":999,"unlimited":true},"year":{"enabled":true,"lookback":1,"unlimited":false}}`
)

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
	code, body := putGuestAccess(t, h, `{"timeframes":["all-time","last-24-hours","last-7-days"],"heatmap":true,"showMore":true,"rewind":`+otherRewind+`}`)
	if code != 200 || body != `{"heatmap":true,"rewind":`+otherRewind+`,"showMore":true,"timeframes":["last-24-hours","last-7-days","all-time"]}` {
		t.Fatalf("PUT = %d %s", code, body)
	}
	_, body = getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)))
	if !strings.Contains(body, `"guestAccess":{"heatmap":true,"rewind":`+otherRewind+`,"showMore":true,"timeframes":["last-24-hours","last-7-days","all-time"]},`) {
		t.Fatalf("settings: %s", body)
	}
	if code, body := putGuestAccess(t, h, `{"timeframes":[],"heatmap":false,"showMore":false,"rewind":`+defaultRewind+`}`); code != 200 ||
		body != `{"heatmap":false,"rewind":`+defaultRewind+`,"showMore":false,"timeframes":[]}` {
		t.Fatalf("an empty list: %d %s", code, body)
	}
}

// Only the admin changes it, and only with the CSRF header (ADR-0015).
func TestSetGuestAccessRefusals(t *testing.T) {
	h, _ := settingsHandler(t)
	body := `{"timeframes":[],"heatmap":false,"showMore":false,"rewind":` + otherRewind + `}`
	for name, c := range map[string]struct {
		admin, csrf bool
		code        int
	}{"a guest": {false, true, http.StatusUnauthorized}, "no CSRF header": {true, false, http.StatusForbidden}} {
		r := newReq(t, http.MethodPut, "/api/settings/guest-access", strings.NewReader(body))
		if c.admin {
			r = asAdminReq(r)
		}
		r.Header.Set("Content-Type", "application/json")
		if c.csrf {
			r.Header.Set(api.CSRFHeader, "1")
		}
		rec := serve(t, h, r)
		validateResponse(t, r, rec)
		if rec.Code != c.code {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.code)
		}
	}
	if _, got := getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil))); !strings.Contains(got, `"rewind":`+defaultRewind) {
		t.Errorf("a refused change was stored: %s", got)
	}
}

func TestSetGuestAccessValidatesThroughTheAPI(t *testing.T) {
	h, _ := settingsHandler(t)
	for body, path := range map[string]string{
		`{"timeframes":["custom","decade"],"heatmap":true,"showMore":true,"rewind":` + defaultRewind + `}`:  "/timeframes/1",
		`{"timeframes":["all-time","year"],"heatmap":true,"showMore":true,"rewind":` + defaultRewind + `}`:  "/timeframes/1", // not for guests (ADR-0014)
		`{"timeframes":["custom","custom"],"heatmap":true,"showMore":true,"rewind":` + defaultRewind + `}`:  "/timeframes",
		`{"timeframes":null,"heatmap":true,"showMore":true,"rewind":` + defaultRewind + `}`:                 "/timeframes",
		`{"heatmap":true,"showMore":true,"rewind":` + defaultRewind + `}`:                                   "/timeframes",
		`{"timeframes":"all-time","heatmap":true,"showMore":true,"rewind":` + defaultRewind + `}`:           "/timeframes",
		`{"timeframes":["custom"],"showMore":true,"rewind":` + defaultRewind + `}`:                          "/heatmap",
		`{"timeframes":["custom"],"heatmap":"decade","showMore":true,"rewind":` + defaultRewind + `}`:       "/heatmap",
		`{"timeframes":["custom"],"heatmap":null,"showMore":true,"rewind":` + defaultRewind + `}`:           "/heatmap",
		`{"timeframes":["custom"],"heatmap":true,"rewind":` + defaultRewind + `}`:                           "/showMore",
		`{"timeframes":["custom"],"heatmap":true,"showMore":"decade","rewind":` + defaultRewind + `}`:       "/showMore",
		`{"timeframes":["custom"],"heatmap":true,"showMore":null,"rewind":` + defaultRewind + `}`:           "/showMore",
		`{"timeframes":["custom"],"heatmap":true,"showMore":true,"other":1,"rewind":` + defaultRewind + `}`: "",
		`{"timeframes":["custom"],"heatmap":true,"showMore":true}`:                                          "/rewind",
	} {
		code, resp := putGuestAccess(t, h, body)
		if code != http.StatusBadRequest || !strings.Contains(resp, `"path":"`+path+`"`) || strings.Contains(resp, "decade") {
			t.Errorf("%s: %d %s, want 400 naming %q without the value", body, code, resp, path)
		}
	}
	for change, path := range map[string]string{ // of the default, one at a time
		`"allTime":false` + "\n" + `"allTime":null`:                     "/allTime",
		`"allTime":false,` + "\n":                                       "/allTime",
		`"singleDays":false,` + "\n":                                    "/singleDays",
		`"listeningHabits":false` + "\n" + `"listeningHabits":"decade"`: "/listeningHabits",
		`"year":` + "\n" + `"years":`:                                   "",
		`"lookback":12` + "\n" + `"lookback":1000`:                      "/month/lookback",
		`"lookback":12` + "\n" + `"lookback":-1`:                        "/month/lookback",
		`"lookback":12` + "\n" + `"lookback":1.5`:                       "/month/lookback",
		`"lookback":12` + "\n" + `"lookback":"decade"`:                  "/month/lookback",
		`"lookback":12` + "\n" + `"lookback":null`:                      "/month/lookback",
		`,"lookback":12` + "\n":                                         "/month/lookback",
		`"unlimited":false}` + "\n" + `"unlimited":false,"decade":1}`:   "/month",
	} {
		old, replacement, _ := strings.Cut(change, "\n")
		body := `{"timeframes":[],"heatmap":true,"showMore":true,"rewind":` + strings.Replace(defaultRewind, old, replacement, 1) + `}`
		code, resp := putGuestAccess(t, h, body)
		if code != http.StatusBadRequest || !strings.Contains(resp, `"path":"/rewind`+path+`"`) || strings.Contains(resp, `decade"`) && path != "/month" {
			t.Errorf("%s: %d %s, want 400 naming /rewind%s without the value", body, code, resp, path)
		}
	}
	_, body := getSettings(t, h, asAdminReq(newReq(t, http.MethodGet, "/api/settings", nil)))
	if !strings.Contains(body, `"guestAccess":{"heatmap":true,"rewind":`+defaultRewind+`,"showMore":false,"timeframes":["last-30-days","last-365-days","all-time"]},`) {
		t.Fatalf("an invalid change was stored: %s", body)
	}
}

// The spec's TimeframeKind and GuestTimeframeKind are domain/timeframe's lists, in order.
func TestSpecTimeframeKindsAreTheDomains(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	for schema, kinds := range map[string][]timeframe.Kind{"TimeframeKind": timeframe.Kinds(), "GuestTimeframeKind": timeframe.GuestKinds()} {
		var got, want []string
		for _, v := range spec.Components.Schemas[schema].Value.Enum {
			got = append(got, fmt.Sprint(v))
		}
		for _, k := range kinds {
			want = append(want, string(k))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: spec %v, domain %v", schema, got, want)
		}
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
