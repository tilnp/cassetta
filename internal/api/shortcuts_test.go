package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

// GET and PUT /api/settings/keyboard-shortcuts are the admin's: a guest is a 401, a save without the CSRF header a 403, and neither says or changes
// anything (ADR-0036). The refused bodies are in rules_test.go.
func TestShortcutsThroughTheAPI(t *testing.T) {
	h, _ := settingsHandler(t)
	send := func(method, body string, admin, csrf bool) (int, string) {
		t.Helper()
		r := newReq(t, method, "/api/settings/keyboard-shortcuts", strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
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
	const on, off = `{"enabled":true}`, `{"enabled":false}`
	is := func(want string) {
		t.Helper()
		if code, body := send(http.MethodGet, "", true, false); code != 200 || body != want {
			t.Errorf("read %d %s, want %s", code, body, want)
		}
	}
	is(on)
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		body := ""
		if method == http.MethodPut {
			body = off
		}
		if code, answer := send(method, body, false, true); code != 401 || strings.Contains(answer, "enabled") {
			t.Errorf("a guest's %s: %d %s, want 401", method, code, answer)
		}
	}
	if code, _ := send(http.MethodPut, off, true, false); code != 403 {
		t.Errorf("without the CSRF header: %d, want 403", code)
	}
	if code, _ := send(http.MethodPut, `{"enabled":0}`, true, true); code != 400 {
		t.Errorf("a number: %d, want 400", code)
	}
	is(on)
	for _, want := range []string{off, on} {
		if code, body := send(http.MethodPut, want, true, true); code != 200 || body != want {
			t.Errorf("save %s: %d %s", want, code, body)
		}
		is(want)
	}
}

func TestShortcutsWithoutAServiceAre503(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	for method, body := range map[string]string{http.MethodGet: "", http.MethodPut: `{"enabled":true}`} {
		r := asAdminReq(newReq(t, method, "/api/settings/keyboard-shortcuts", strings.NewReader(body)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set(api.CSRFHeader, "1")
		if rec := serve(t, h, r); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: %d, want 503", method, rec.Code)
		}
	}
}
