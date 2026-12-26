package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// serve answers a guest's statistics before setup: empty, not an error, the heatmap included: a new installation
// shows it to guests (guest_heatmap on, ADR-0014 amendment 2026-12-14).
func TestServeAnswersStatsBeforeSetup(t *testing.T) {
	setServeEnv(t)
	addr, stderr, _ := startServe(t)
	waitForReady(t, addr, stderr)
	if r := call(t, http.MethodGet, "http://"+addr+"/api/stats/heatmap?timeframe=all-time", "", ""); r.status != 200 {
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

// serve answers Rewind before setup: no listens, and the default guest access (ADR-0034).
func TestServeAnswersRewindBeforeSetup(t *testing.T) {
	setServeEnv(t)
	addr, stderr, _ := startServe(t)
	waitForReady(t, addr, stderr)
	year := time.Now().UTC().AddDate(-1, 0, 0).Format("2006")
	if r := call(t, http.MethodGet, "http://"+addr+"/api/rewind/"+year, "", ""); r.status != 200 || !strings.Contains(r.body, `"plays":0`) {
		t.Errorf("a guest, last year: %d %s", r.status, r.body)
	}
	if r := call(t, http.MethodGet, "http://"+addr+"/api/rewind/all", "", ""); r.status != 403 {
		t.Errorf("a guest, all time: %d %s", r.status, r.body)
	}
}

// serve tells a guest what it may use: a new installation's guest access (ADR-0014 amendment 2026-12-14, ADR-0034), and today
// in the configured zone (UTC by default; the date before or after the call, should midnight pass during it).
func TestServeAnswersTheViewer(t *testing.T) {
	setServeEnv(t)
	addr, stderr, _ := startServe(t)
	waitForReady(t, addr, stderr)
	before := time.Now().UTC()
	r := call(t, http.MethodGet, "http://"+addr+"/api/viewer", "", "")
	after := time.Now().UTC()
	// Rewind's defaults (ADR-0034): the years from 5 before the newest available one, the months from 12 before it.
	want := func(now time.Time) string {
		year := now.Year() - 1
		if now.Month() == time.December && now.Day() >= 25 { // this one's preview
			year++
		}
		month := time.Date(now.Year()-1, now.Month()-1, 1, 0, 0, 0, 0, time.UTC)
		return fmt.Sprintf(`{"customRangeWholeMonths":true,"heatmap":true,`+
			`"rewind":[{"from":"%04d","kind":"year"},{"from":"%04d-%02d","kind":"month"}],`+
			`"timeframes":["last-30-days","last-365-days","month","year","all-time"],"today":"%s","topListLimit":10}`,
			year-5, month.Year(), month.Month(), now.Format(time.DateOnly))
	}
	body := strings.TrimSpace(r.body)
	if r.status != 200 || (body != want(before) && body != want(after)) {
		t.Fatalf("GET /api/viewer: %d %s, want %s", r.status, r.body, want(before))
	}
}
