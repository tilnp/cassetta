package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// serve answers a guest's statistics before setup: empty, not an error. The heatmap is refused: a new installation
// doesn't show it to guests (guest_heatmap off, ADR-0014 amendment 2026-12-13).
func TestServeAnswersStatsBeforeSetup(t *testing.T) {
	setServeEnv(t)
	addr, stderr, _ := startServe(t)
	waitForReady(t, addr, stderr)
	if r := call(t, http.MethodGet, "http://"+addr+"/api/stats/heatmap?timeframe=all-time", "", ""); r.status != 403 {
		t.Fatalf("a guest's heatmap on a new installation: %d %s", r.status, r.body)
	}
	for _, op := range []string{"totals", "top-artists", "streaks"} {
		r := call(t, http.MethodGet, "http://"+addr+"/api/stats/"+op+"?timeframe=all-time", "", "")
		if r.status != 200 {
			t.Fatalf("GET /api/stats/%s: %d %s", op, r.status, r.body)
		}
		if op == "totals" && !strings.Contains(r.body, `"plays":0`) {
			t.Fatalf("totals before setup: %s", r.body)
		}
	}
}

// serve tells a guest what it may use: a new installation's guest access (ADR-0014 amendment 2026-12-13), and today
// in the configured zone (UTC by default; the date before or after the call, should midnight pass during it).
func TestServeAnswersTheViewer(t *testing.T) {
	setServeEnv(t)
	addr, stderr, _ := startServe(t)
	waitForReady(t, addr, stderr)
	before := time.Now().UTC().Format(time.DateOnly)
	r := call(t, http.MethodGet, "http://"+addr+"/api/viewer", "", "")
	after := time.Now().UTC().Format(time.DateOnly)
	want := `{"customRangeWholeMonths":true,"heatmap":false,"timeframes":["month","year","all-time"],"today":"%s"}`
	body := strings.TrimSpace(r.body)
	if r.status != 200 || (body != fmt.Sprintf(want, before) && body != fmt.Sprintf(want, after)) {
		t.Fatalf("GET /api/viewer: %d %s, want %s", r.status, r.body, fmt.Sprintf(want, before))
	}
}
