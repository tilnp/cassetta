package api_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
)

// ADR-0025 (the owner's decision on M4 question 22): a client that hangs up while its request waits, here a login
// waiting for a verification slot, is no server error. Its request line is info with aborted=true and the status
// actually sent (0), nothing is logged at warn or error level, and net/http drops the connection.
func TestAClientHangUpIsLoggedAsAborted(t *testing.T) {
	var buf bytes.Buffer
	f := &fakeAuth{entered: make(chan struct{}, 1)}
	srv := httptest.NewServer(api.NewHandler(api.Options{Auth: f, Logger: testLogger(&buf)}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/api/session",
		strings.NewReader(`{"password":"hangup"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Cassetta-CSRF", "1")
	done := make(chan error, 1)
	go func() {
		resp, err := srv.Client().Do(req)
		if err == nil {
			_ = resp.Body.Close()
			err = errors.New("got a response: " + resp.Status)
		}
		done <- err
	}()
	select {
	case <-f.entered:
	case err := <-done:
		t.Fatalf("the login never waited: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the login never reached the service")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("the client got %v, want its own cancellation", err)
	}
	srv.Close() // waits for the handler to finish

	var request map[string]any
	for _, l := range logLines(t, &buf) {
		if l["level"] == "ERROR" || l["level"] == "WARN" {
			t.Errorf("logged at %v: %v", l["level"], l)
		}
		if l["msg"] == "request" {
			request = l
		}
	}
	if request == nil || request["level"] != "INFO" || request["aborted"] != true || request["status"] != float64(0) ||
		request["route"] != "POST /api/session" {
		t.Fatalf("request line = %v, want info, aborted, status 0, route POST /api/session", request)
	}
}

// A cancellation that isn't the client's (the request's context is still live) is a server error like any other:
// the generic 500 and an error-level line.
func TestAServerSideCancellationIsStillA500(t *testing.T) {
	var buf bytes.Buffer
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Logger: testLogger(&buf)})
	r := loginReq(t, `{"password":"canceled inside"}`)
	rec := serve(t, h, r)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d %s, want 500", rec.Code, rec.Body)
	}
	validateResponse(t, r, rec)
	failed := false
	for _, l := range logLines(t, &buf) {
		if l["msg"] == "request failed" && l["level"] == "ERROR" && l["status"] == float64(500) {
			failed = true
		}
		if l["msg"] == "request" && l["aborted"] != nil {
			t.Fatalf("the request line says aborted: %v", l)
		}
	}
	if !failed {
		t.Fatalf("no error-level request failed line: %s", buf.String())
	}
}
