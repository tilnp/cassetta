package api_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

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

// GET /api/viewer answers a guest the guest access and the admin everything, over the real period service; it is
// served to both, so a guest is no 401 (ADR-0015 amendment 2026-12-13).
func TestViewerThroughTheAPI(t *testing.T) {
	_, store := statsHandlerStore(t)
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Viewer: period.NewService(store)})
	if code, body := getViewer(t, h, false); code != 200 ||
		body != `{"customRangeWholeMonths":true,"heatmap":false,"timeframes":["month","year","all-time"]}` {
		t.Fatalf("a guest: %d %s", code, body)
	}
	all := `["last-7-days","last-30-days","last-365-days","day","week","month","year","custom","all-time"]`
	if code, body := getViewer(t, h, true); code != 200 ||
		body != `{"customRangeWholeMonths":false,"heatmap":true,"timeframes":`+all+`}` {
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
