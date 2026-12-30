package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// someColors are the colors of a theme that reads well.
const someColors = `{"accent":"#80c0ff","background":"#101010","border":"#303030","mutedText":"#b0b0b0","surface":"#202020","text":"#f0f0f0"}`

// themes sends one request of the admin to a themes operation, as the frontend does.
func themes(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := asAdminReq(newReq(t, method, path, strings.NewReader(body)))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		r.Header.Set(api.CSRFHeader, "1")
	}
	rec := serve(t, h, r)
	validateResponse(t, r, rec)
	return rec
}

// themesAnswer is a themes answer: the chosen one, "null" for none, and the ids of the admin's own.
func themesAnswer(t *testing.T, rec *httptest.ResponseRecorder, code int) (active string, own []string) {
	t.Helper()
	var a struct {
		Active *string
		Own    []struct{ ID string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || rec.Code != code || a.Own == nil {
		t.Fatalf("%d %s (%v), want %d and the themes", rec.Code, rec.Body, err, code)
	}
	for _, o := range a.Own {
		own = append(own, o.ID)
	}
	if a.Active == nil {
		return "null", own
	}
	return *a.Active, own
}

func TestThemesThroughTheAPI(t *testing.T) {
	h, _ := settingsHandler(t)
	const all, one = "/api/settings/themes", "/api/settings/theme"
	if rec := themes(t, h, http.MethodGet, all, ""); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"active":null,"own":[]}` {
		t.Fatalf("a new installation: %d %s", rec.Code, rec.Body)
	}
	if active, own := themesAnswer(t, themes(t, h, http.MethodPut, one, `{"theme":"moss"}`), 200); active != "moss" || own != nil {
		t.Errorf("a built-in theme: %s %v", active, own)
	}
	_, first := themesAnswer(t, themes(t, h, http.MethodPost, all, `{"name":"Sunset","colors":`+someColors+`}`), 201)
	active, own := themesAnswer(t, themes(t, h, http.MethodPost, all, `{"name":"Sunset","colors":`+someColors+`}`), 201)
	if len(first) != 1 || len(own) != 2 || own[0] != first[0] || active != own[1] {
		t.Fatalf("two of the same name: %s, %v after %v; want the new one last and chosen", active, own, first)
	}
	rec := themes(t, h, http.MethodPut, all+"/"+own[0], `{"name":"Dusk","colors":`+strings.Replace(someColors, "#80c0ff", "#ff9050", 1)+`}`)
	if active, _ := themesAnswer(t, rec, 200); active != own[0] ||
		!strings.Contains(rec.Body.String(), `{"colors":`+strings.Replace(someColors, "#80c0ff", "#ff9050", 1)+`,"id":"`+own[0]+`","name":"Dusk"}`) {
		t.Errorf("a changed theme: %s", rec.Body)
	}
	if active, left := themesAnswer(t, themes(t, h, http.MethodDelete, all+"/"+own[0], ""), 200); active != "automatic" || !slices.Equal(left, own[1:]) {
		t.Errorf("deleted the chosen one: %s, %v", active, left)
	}
	if active, left := themesAnswer(t, themes(t, h, http.MethodGet, all, ""), 200); active != "automatic" || !slices.Equal(left, own[1:]) {
		t.Errorf("read again: %s, %v", active, left)
	}
}

// A refused theme is a 400 that names the field and the rule, and an unknown id a 404. Neither the answer nor any log line, debug included, says what was
// sent: a name is the admin's own text.
func TestThemesRefusedThroughTheAPI(t *testing.T) {
	_, store := settingsHandler(t)
	var log bytes.Buffer
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Settings: settings.NewService(store), Logger: testLogger(&log)})
	const all, one = "/api/settings/themes", "/api/settings/theme"
	theme := func(name, from, to string) string {
		return `{"name":"` + name + `","colors":` + strings.Replace(someColors, from, to, 1) + `}`
	}
	for name, c := range map[string]struct {
		method, path, body string
		want               []string // nil: a 404
	}{
		"no name":              {http.MethodPost, all, theme("", "", ""), []string{"/name:minLength"}},
		"a long name":          {http.MethodPost, all, theme(strings.Repeat("Zebra", 9), "", ""), []string{"/name:maxLength"}},
		"a hidden character":   {http.MethodPost, all, theme(`Zebra\u200b`, "", ""), []string{"/name:pattern"}},
		"CSS for a color":      {http.MethodPost, all, theme("Zebra", "#80c0ff", "url(//zebra)"), []string{"/colors/accent:pattern"}},
		"upper case":           {http.MethodPost, all, theme("Zebra", "#80c0ff", "#80C0FF"), []string{"/colors/accent:pattern"}},
		"a line after a color": {http.MethodPost, all, theme("Zebra", "#80c0ff", `#80c0ff\n`), []string{"/colors/accent:pattern"}},
		"unreadable":           {http.MethodPost, all, theme("Zebra", "#f0f0f0", "#111111"), []string{"/colors/text:contrast"}},
		"a color too many":     {http.MethodPost, all, theme("Zebra", `"accent"`, `"zebra":"#000000","accent"`), []string{"/colors:additionalProperties"}},
		"a color too few":      {http.MethodPost, all, theme("Zebra", `"accent":"#80c0ff",`, ""), []string{"/colors/accent:required"}},
		"an id of its own":     {http.MethodPost, all, `{"id":"zebra",` + theme("Zebra", "", "")[1:], []string{":additionalProperties"}},
		"changed, unreadable":  {http.MethodPut, all + "/zebra", theme("Zebra", "#b0b0b0", "#222222"), []string{"/colors/mutedText:contrast"}},
		"changed, unknown":     {http.MethodPut, all + "/zebra", theme("Zebra", "", ""), nil},
		"deleted, unknown":     {http.MethodDelete, all + "/zebra", "", nil},
		"a built-in deleted":   {http.MethodDelete, all + "/moss", "", nil},
		"chosen, unknown":      {http.MethodPut, one, `{"theme":"zebra"}`, []string{"/theme:enum"}},
	} {
		rec := themes(t, h, c.method, c.path, c.body)
		if c.want == nil {
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s: %d %s, want a 404", name, rec.Code, rec.Body)
			}
		} else if rec.Code != http.StatusBadRequest || !slices.Equal(problemFields(t, rec), c.want) {
			t.Errorf("%s: %d %s, want %v", name, rec.Code, rec.Body, c.want)
		}
		if body := strings.ToValidUTF8(rec.Body.String(), ""); strings.Contains(body, "ebra") || strings.Contains(body, "#") {
			t.Errorf("%s: the answer says what was sent: %s", name, body)
		}
	}
	if active, own := themesAnswer(t, themes(t, h, http.MethodGet, all, ""), 200); active != "null" || own != nil {
		t.Errorf("a refused change was stored: %s %v", active, own)
	}
	themesAnswer(t, themes(t, h, http.MethodPost, all, theme("Zebra", "", "")), 201)
	if got := log.String(); got == "" || strings.Contains(got, "ebra") || strings.Contains(got, "#") || strings.Contains(got, "80c0ff") {
		t.Errorf("the log says what was sent: %s", got)
	}
}

// Without the service (no database yet) every operation is a 503.
func TestThemesWithoutAServiceAre503(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	for _, r := range [][3]string{
		{http.MethodGet, "/api/settings/themes", ""},
		{http.MethodPost, "/api/settings/themes", `{"name":"A","colors":` + someColors + `}`},
		{http.MethodPut, "/api/settings/themes/a", `{"name":"A","colors":` + someColors + `}`},
		{http.MethodDelete, "/api/settings/themes/a", ""},
		{http.MethodPut, "/api/settings/theme", `{"theme":"moss"}`},
	} {
		if rec := themes(t, h, r[0], r[1], r[2]); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: %d", r[0], r[1], rec.Code)
		}
	}
}
