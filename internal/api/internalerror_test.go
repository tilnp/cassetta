package api_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// TestForcedInternalErrorIsGeneric is ADR-0025's disclosure test: the log has the whole chain, the body nothing of it.
func TestForcedInternalErrorIsGeneric(t *testing.T) {
	var buf bytes.Buffer
	logger := testLogger(&buf)
	ew := api.NewErrorWriter(logger)
	cause := errors.New(`SQL logic error near "SELECT": /data/cassetta.db`)
	err := fmt.Errorf("stats for %q: %w", "alice", fmt.Errorf("query top artists: %w", cause))
	h := api.RequestID(api.AccessLog(logger)(api.Recover(ew)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ew.Write(w, r, err)
	}))))

	rec := serve(t, h, newReq(t, http.MethodGet, "/api/stats", nil))
	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
	for _, leak := range []string{"SQL", "SELECT", "/data", "cassetta.db", "alice", "query top artists", "stats for"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("body leaks %q: %s", leak, rec.Body)
		}
	}

	var failed map[string]any
	for _, l := range logLines(t, &buf) {
		if l["msg"] == "request failed" {
			failed = l
		}
	}
	if failed == nil {
		t.Fatalf("no 'request failed' log line: %s", buf.String())
	}
	if failed["err"] != err.Error() || failed["level"] != "ERROR" || failed["requestId"] != p.RequestID ||
		failed["status"] != float64(500) {
		t.Fatalf("log line = %v, want the full chain at ERROR with the request id", failed)
	}
}

func TestClientErrorIsLoggedAtDebugOnly(t *testing.T) {
	var buf bytes.Buffer
	ew := api.NewErrorWriter(testLogger(&buf))
	h := api.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ew.Write(w, r, fmt.Errorf("user %q: %w", "alice", errs.ErrNotFound))
	}))
	serve(t, h, newReq(t, http.MethodGet, "/", nil))
	lines := logLines(t, &buf)
	if len(lines) != 1 || lines[0]["level"] != "DEBUG" {
		t.Fatalf("log lines = %v, want one DEBUG line", lines)
	}
}
