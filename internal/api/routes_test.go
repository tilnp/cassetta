package api_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/services/health"
)

type stubHealth struct{ report health.Report }

func (s stubHealth) Ready(context.Context) health.Report { return s.report }

func init() {
	allRoutes = append(allRoutes,
		routeCase{"livez", http.MethodGet, "/livez"},
		routeCase{"readyz", http.MethodGet, "/readyz"},
		routeCase{"livez, wrong method", http.MethodPost, "/livez"},
		routeCase{"unknown path, DELETE", http.MethodDelete, "/somewhere"},
	)
}

// getHealth reads a health endpoint, whose body anyone can read: exactly a status and a version (ADR-0021).
func getHealth(t *testing.T, h http.Handler, path string) (code int, status, version string) {
	t.Helper()
	rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("%s Content-Type = %q, want application/json (not problem+json)", path, ct)
	}
	var b map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("%s body %q: %v", path, rec.Body, err)
	}
	if keys := slices.Sorted(maps.Keys(b)); !slices.Equal(keys, []string{"status", "version"}) {
		t.Fatalf("%s has the keys %v, want only status and version", path, keys)
	}
	return rec.Code, b["status"], b["version"]
}

func TestLivezThroughGeneratedServer(t *testing.T) {
	h := api.NewHandler(api.Options{Version: "v1.2.3"})
	if code, status, version := getHealth(t, h, "/livez"); code != 200 || status != "ok" || version != "v1.2.3" {
		t.Fatalf("livez = %d %s %s", code, status, version)
	}
}

func TestReadyzThroughGeneratedServer(t *testing.T) {
	cases := []struct {
		name   string
		report health.Report
		code   int
		status string
	}{
		{"ready", health.Report{Ready: true}, 200, "ok"},
		{"not ready", health.Report{Ready: false}, 503, "unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := api.NewHandler(api.Options{Version: "dev", Health: stubHealth{tc.report}})
			if code, status, version := getHealth(t, h, "/readyz"); code != tc.code || status != tc.status || version != "dev" {
				t.Fatalf("readyz = %d %s %s, want %d %s", code, status, version, tc.code, tc.status)
			}
		})
	}
}

func TestReadyzWithoutHealthServiceIsUnavailable(t *testing.T) {
	code, status, _ := getHealth(t, api.NewHandler(api.Options{}), "/readyz")
	if code != 503 || status != "unavailable" {
		t.Fatalf("readyz = %d %s, want 503 unavailable", code, status)
	}
}

func TestWrongMethodIs405ProblemWithAllow(t *testing.T) {
	h := api.NewHandler(api.Options{})
	cases := []struct{ method, path, allow string }{
		{http.MethodPost, "/livez", "GET, HEAD"},
		{http.MethodDelete, "/readyz", "GET, HEAD"},
		{http.MethodPost, "/", "GET, HEAD"},
		{http.MethodPut, "/some/page", "GET, HEAD"},
	}
	for _, tc := range cases {
		rec := serve(t, h, newReq(t, tc.method, tc.path, nil))
		if rec.Code != 405 {
			t.Errorf("%s %s = %d, want 405", tc.method, tc.path, rec.Code)
			continue
		}
		if got := rec.Header().Get("Allow"); got != tc.allow {
			t.Errorf("%s %s Allow = %q, want %q", tc.method, tc.path, got, tc.allow)
		}
		decodeProblem(t, rec.Header(), rec.Body.Bytes())
	}
}

func TestHeadLivez(t *testing.T) {
	rec := serve(t, api.NewHandler(api.Options{}), newReq(t, http.MethodHead, "/livez", nil))
	if rec.Code != 200 {
		t.Fatalf("HEAD /livez = %d, want 200", rec.Code)
	}
}

func readyReport(ready bool) health.Report { return health.Report{Ready: ready} }

func TestHealthResponsesAreNotCached(t *testing.T) {
	for _, ready := range []bool{true, false} {
		h := api.NewHandler(api.Options{Health: stubHealth{readyReport(ready)}})
		for _, path := range []string{"/livez", "/readyz"} {
			rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("%s (ready %v) Cache-Control = %q, want no-store", path, ready, got)
			}
		}
	}
}
