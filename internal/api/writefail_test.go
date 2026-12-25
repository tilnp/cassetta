package api_test

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

// brokenConn is a ResponseWriter whose body writes fail, as when the client has gone away.
type brokenConn struct {
	header  http.Header
	headers []int
}

func (b *brokenConn) Header() http.Header       { return b.header }
func (b *brokenConn) WriteHeader(code int)      { b.headers = append(b.headers, code) }
func (b *brokenConn) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestFailedWriteOfAStartedResponseIsNotA500(t *testing.T) {
	var buf bytes.Buffer
	h := api.NewHandler(api.Options{Logger: testLogger(&buf), Health: stubHealth{readyReport(true)}})
	for _, path := range []string{"/livez", "/readyz"} {
		buf.Reset()
		w := &brokenConn{header: http.Header{}}
		func() {
			defer func() { _ = recover() }() // http.ErrAbortHandler, for net/http
			h.ServeHTTP(w, newReq(t, http.MethodGet, path, nil))
		}()
		logged := buf.String()
		if len(w.headers) != 1 || w.headers[0] != 200 {
			t.Errorf("%s: WriteHeader calls %v, want exactly [200]", path, w.headers)
		}
		if strings.Contains(logged, `"level":"ERROR"`) || strings.Contains(logged, `"status":500`) {
			t.Errorf("%s: a dropped client was logged as a server error: %s", path, logged)
		}
		// The client didn't get the answer: the request is aborted, never a completed 200.
		var request map[string]any
		for _, l := range logLines(t, &buf) {
			if l["msg"] == "request" {
				request = l
			}
		}
		if request["aborted"] != true || request["status"] != 200.0 || request["level"] != "INFO" {
			t.Errorf("%s: request line %v, want info, aborted, status 200", path, request)
		}
		if !strings.Contains(logged, "response write failed") {
			t.Errorf("%s: the failed write was not logged: %s", path, logged)
		}
	}
}

// TestNoAddressInAFailedWrite: Go's text of a network error names the client's address, which is no reason.
func TestNoAddressInAFailedWrite(t *testing.T) {
	peer := &net.TCPAddr{IP: net.IPv4(203, 0, 113, 9), Port: 4711}
	failed := fmt.Errorf("copy: %w", &net.OpError{Op: "write", Net: "tcp", Source: peer, Addr: peer, Err: os.ErrDeadlineExceeded})
	for name, handler := range map[string]func(*api.ErrorWriter, http.ResponseWriter, *http.Request){
		"response write failed": func(ew *api.ErrorWriter, w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			ew.Write(w, r, failed)
		},
		"request failed": func(ew *api.ErrorWriter, w http.ResponseWriter, r *http.Request) { ew.Write(w, r, failed) },
	} {
		var buf bytes.Buffer
		ew := api.NewErrorWriter(testLogger(&buf))
		func() {
			defer func() { _ = recover() }()
			api.AccessLog(testLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler(ew, w, r) })).
				ServeHTTP(httptest.NewRecorder(), newReq(t, http.MethodGet, "/", nil))
		}()
		if log := buf.String(); !strings.Contains(log, name) || !strings.Contains(log, "copy: write tcp: i/o timeout") || strings.Contains(log, "203.0.113.9") {
			t.Errorf("%s: %s", name, log)
		}
	}
}

// So is a page or file of the web app whose write fails: http.ServeContent keeps that error to itself.
func TestFailedWriteOfAFileIsAborted(t *testing.T) {
	for _, path := range []string{"/", "/assets/index-abc123.js"} {
		var buf bytes.Buffer
		h := api.NewHandler(api.Options{Logger: testLogger(&buf), SPA: spaFS()})
		h.ServeHTTP(&brokenConn{header: http.Header{}}, newReq(t, http.MethodGet, path, nil))
		lines := logLines(t, &buf)
		if len(lines) != 1 || lines[0]["msg"] != "request" || lines[0]["aborted"] != true || lines[0]["status"] != 200.0 {
			t.Errorf("%s: log lines %v, want one request line, aborted, status 200", path, lines)
		}
	}
}
