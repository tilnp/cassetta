package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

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

type healthBody struct {
	Status   string `json:"status"`
	Version  string `json:"version"`
	LastSync *struct {
		At time.Time `json:"at"`
		OK bool      `json:"ok"`
	} `json:"lastSync"`
}

func getHealth(t *testing.T, h http.Handler, path string) (int, healthBody, map[string]json.RawMessage) {
	t.Helper()
	rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("%s Content-Type = %q, want application/json (not problem+json)", path, ct)
	}
	var b healthBody
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("%s body %q: %v", path, rec.Body, err)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	return rec.Code, b, raw
}

func TestLivezThroughGeneratedServer(t *testing.T) {
	h := api.NewHandler(api.Options{Version: "v1.2.3"})
	code, b, raw := getHealth(t, h, "/livez")
	if code != 200 || b.Status != "ok" || b.Version != "v1.2.3" {
		t.Fatalf("livez = %d %+v", code, b)
	}
	if _, ok := raw["lastSync"]; ok {
		t.Fatalf("livez has lastSync: %v", raw)
	}
}

func TestReadyzThroughGeneratedServer(t *testing.T) {
	at := time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		report health.Report
		code   int
		status string
	}{
		{"ready, no sync yet", health.Report{Ready: true}, 200, "ok"},
		{"ready, failed sync", health.Report{Ready: true, LastSync: &health.LastSync{At: at, OK: false}}, 200, "ok"},
		{"not ready", health.Report{Ready: false}, 503, "unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := api.NewHandler(api.Options{Version: "dev", Health: stubHealth{tc.report}})
			code, b, raw := getHealth(t, h, "/readyz")
			if code != tc.code || b.Status != tc.status || b.Version != "dev" {
				t.Fatalf("readyz = %d %+v, want %d %s", code, b, tc.code, tc.status)
			}
			if string(raw["lastSync"]) == "" {
				t.Fatal("lastSync missing; want null or an object")
			}
			if tc.report.LastSync == nil && string(raw["lastSync"]) != "null" {
				t.Fatalf("lastSync = %s, want null", raw["lastSync"])
			}
			if tc.report.LastSync != nil && (b.LastSync == nil || !b.LastSync.At.Equal(at) || b.LastSync.OK) {
				t.Fatalf("lastSync = %s", raw["lastSync"])
			}
		})
	}
}

func TestReadyzWithoutHealthServiceIsUnavailable(t *testing.T) {
	code, b, _ := getHealth(t, api.NewHandler(api.Options{}), "/readyz")
	if code != 503 || b.Status != "unavailable" {
		t.Fatalf("readyz = %d %+v, want 503 unavailable", code, b)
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
