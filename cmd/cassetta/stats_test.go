package main

import (
	"net/http"
	"strings"
	"testing"
)

// serve answers a guest's statistics before setup: empty, not an error.
func TestServeAnswersStatsBeforeSetup(t *testing.T) {
	setServeEnv(t)
	addr, stderr, _ := startServe(t)
	waitForReady(t, addr, stderr)
	for _, op := range []string{"totals", "top-artists", "heatmap", "streaks"} {
		r := call(t, http.MethodGet, "http://"+addr+"/api/stats/"+op+"?timeframe=all-time", "", "")
		if r.status != 200 {
			t.Fatalf("GET /api/stats/%s: %d %s", op, r.status, r.body)
		}
		if op == "totals" && !strings.Contains(r.body, `"plays":0`) {
			t.Fatalf("totals before setup: %s", r.body)
		}
	}
}
