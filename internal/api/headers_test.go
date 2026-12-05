package api_test

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

const wantCSP = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// routeCase is one request every route-wide test (headers, request id) runs through NewHandler. Later slices add
// their routes here.
type routeCase struct {
	name, method, path string
}

var allRoutes = []routeCase{
	{"unknown path", http.MethodGet, "/no/such/page"},
	{"unknown api path", http.MethodGet, "/api/nope"},
	{"unknown api path, POST", http.MethodPost, "/api/nope"},
}

func assertSecurityHeaders(t *testing.T, h http.Header, secure bool) {
	t.Helper()
	want := map[string]string{
		"Content-Security-Policy":    wantCSP,
		"X-Content-Type-Options":     "nosniff",
		"Referrer-Policy":            "same-origin",
		"Cross-Origin-Opener-Policy": "same-origin",
	}
	if secure {
		want["Strict-Transport-Security"] = "max-age=31536000"
	}
	for k, v := range want {
		if got := h.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if !secure && h.Get("Strict-Transport-Security") != "" {
		t.Errorf("HSTS sent with secure cookies off")
	}
}

func TestSecurityHeadersOnEveryRoute(t *testing.T) {
	for _, secure := range []bool{true, false} {
		h := api.NewHandler(api.Options{SecureCookies: secure, SPA: spaFS()})
		for _, rc := range allRoutes {
			t.Run(rc.name, func(t *testing.T) {
				rec := serve(t, h, newReq(t, rc.method, rc.path, nil))
				assertSecurityHeaders(t, rec.Header(), secure)
				if rec.Header().Get("X-Request-Id") == "" {
					t.Error("no X-Request-Id")
				}
			})
		}
	}
}

func TestSecurityHeadersOnErrorsAndPanics(t *testing.T) {
	var buf bytes.Buffer
	ew := api.NewErrorWriter(testLogger(&buf))
	for name, inner := range map[string]http.Handler{
		"panic": http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") }),
		"error": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ew.WriteStatus(w, r, 503) }),
	} {
		t.Run(name, func(t *testing.T) {
			h := api.SecurityHeaders(true)(api.Recover(ew)(inner))
			assertSecurityHeaders(t, serve(t, h, newReq(t, http.MethodGet, "/", nil)).Header(), true)
		})
	}
}
