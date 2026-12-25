package api_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/services/period"
)

func getViewer(t *testing.T, h http.Handler, asAdmin bool) (int, string) {
	t.Helper()
	r := newReq(t, http.MethodGet, "/api/viewer", nil)
	if asAdmin {
		r = asAdminReq(r)
	}
	rec := serve(t, h, r)
	validateResponse(t, r, rec)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

// GET /api/viewer answers a guest the guest access and the admin everything, both today in the configured zone, over
// the real period service; it is served to both, so a guest is no 401 (ADR-0015 amendment 2026-12-13).
func TestViewerThroughTheAPI(t *testing.T) {
	_, store := statsHandlerStore(t)
	now := time.Date(2025, 3, 14, 23, 30, 0, 0, time.UTC) // already the 15th in Ljubljana, the configured zone
	svc := period.NewService(store, period.Options{Now: func() time.Time { return now }})
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Viewer: svc})
	if code, body := getViewer(t, h, false); code != 200 ||
		body != `{"customRangeWholeMonths":true,"heatmap":true,"rewind":[{"from":"2020","kind":"year"},{"from":"2024-03","kind":"month"}],"timeframes":["last-30-days","last-365-days","month","year","all-time"],"today":"2025-03-15","topListLimit":10}` {
		t.Fatalf("a guest: %d %s", code, body)
	}
	all := `["last-24-hours","last-7-days","last-30-days","last-365-days","day","week","month","year","custom","all-time"]`
	if code, body := getViewer(t, h, true); code != 200 ||
		body != `{"customRangeWholeMonths":false,"heatmap":true,"rewind":[{"from":null,"kind":"all-time"},{"from":null,"kind":"year"},`+
			`{"from":null,"kind":"month"},{"from":null,"kind":"week"}],"timeframes":`+all+`,"today":"2025-03-15","topListLimit":500}` {
		t.Fatalf("the admin: %d %s", code, body)
	}
}

type failingViewer struct{}

func (failingViewer) Viewer(context.Context) (period.Viewer, error) {
	return period.Viewer{}, errors.New("period: read guest_timeframes: database is locked at /data/cassetta.db")
}

// A failure is the generic 500, the path kept out; no service is 503.
func TestViewerFailures(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Viewer: failingViewer{}})
	if code, body := getViewer(t, h, false); code != 500 || strings.Contains(body, "/data") {
		t.Fatalf("a failure: %d %s", code, body)
	}
	h = api.NewHandler(api.Options{Auth: &fakeAuth{}})
	if code, _ := getViewer(t, h, false); code != 503 {
		t.Fatalf("no service: %d, want 503", code)
	}
}
