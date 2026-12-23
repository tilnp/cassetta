package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

// logLines decodes every JSON log line in buf.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		out = append(out, m)
	}
	return out
}

func testLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func TestAccessLogOneLinePerRequest(t *testing.T) {
	var buf bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("GET /things/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	h := api.RequestID(api.AccessLog(testLogger(&buf))(api.Routed(mux)))

	rec := serve(t, h, newReq(t, http.MethodGet, "/things/42?token=abc", nil))
	lines := logLines(t, &buf)
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1", len(lines))
	}
	l := lines[0]
	if l["msg"] != "request" || l["method"] != "GET" || l["route"] != "GET /things/{id}" ||
		l["status"] != float64(http.StatusTeapot) || l["requestId"] != rec.Header().Get("X-Request-Id") {
		t.Fatalf("log line = %v", l)
	}
	if _, ok := l["durationMs"].(float64); !ok {
		t.Fatalf("log line has no durationMs: %v", l)
	}
}

func TestAccessLogDefaultsToStatus200AndUnmatchedRoute(t *testing.T) {
	var buf bytes.Buffer
	h := api.AccessLog(testLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	serve(t, h, newReq(t, http.MethodGet, "/", nil))
	l := logLines(t, &buf)[0]
	if l["status"] != float64(200) || l["route"] != "" {
		t.Fatalf("log line = %v, want status 200 and an empty route", l)
	}
}

func TestAccessLogNeverLogsQueryBodyCookiesOrUsername(t *testing.T) {
	var buf bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusUnauthorized)
	})
	h := api.RequestID(api.AccessLog(testLogger(&buf))(api.Routed(mux)))

	r := newReq(t, http.MethodPost, "/login?next=qsecret", strings.NewReader(`{"username":"usecret","password":"psecret"}`))
	r.Header.Set("Cookie", "cassetta_session=csecret")
	r.SetBasicAuth("usecret", "psecret")
	serve(t, h, r)

	out := buf.String()
	for _, secret := range []string{"qsecret", "usecret", "psecret", "csecret", "next="} {
		if strings.Contains(out, secret) {
			t.Errorf("log contains %q: %s", secret, out)
		}
	}
}

func TestHandlerLogsEveryRequest(t *testing.T) {
	var buf bytes.Buffer
	serve(t, api.NewHandler(api.Options{Logger: testLogger(&buf)}), newReq(t, http.MethodGet, "/nope", nil))
	if lines := logLines(t, &buf); len(lines) != 1 || lines[0]["msg"] != "request" {
		t.Fatalf("log lines = %v, want one request line", lines)
	}
}

// An aborted request (http.ErrAbortHandler, also what Recover sends for a panic after the response started) is
// logged as aborted with the status actually sent, never as a plain 200; the panic still reaches net/http.
func TestAccessLogMarksAbortedRequests(t *testing.T) {
	for _, tc := range []struct {
		name   string
		h      http.HandlerFunc
		status float64
	}{
		{"before the response", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, 0},
		{"mid-response", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "partial")
			panic("late")
		}, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := testLogger(&buf)
			h := api.RequestID(api.AccessLog(logger)(api.Recover(api.NewErrorWriter(logger))(tc.h)))
			func() {
				defer func() {
					if v := recover(); v != http.ErrAbortHandler { //nolint:errorlint // the sentinel itself
						t.Errorf("recovered %v, want http.ErrAbortHandler", v)
					}
				}()
				serve(t, h, newReq(t, http.MethodGet, "/", nil))
			}()
			var line map[string]any
			for _, l := range logLines(t, &buf) {
				if l["msg"] == "request" {
					line = l
				}
			}
			if line == nil || line["aborted"] != true || line["status"] != tc.status {
				t.Fatalf("access log line = %v, want aborted with status %v", line, tc.status)
			}
		})
	}
}

func TestAccessLogCompletedRequestIsNotAborted(t *testing.T) {
	var buf bytes.Buffer
	h := api.AccessLog(testLogger(&buf))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	serve(t, h, newReq(t, http.MethodGet, "/", nil))
	if l := logLines(t, &buf)[0]; l["aborted"] != nil {
		t.Fatalf("log line = %v, want no aborted field", l)
	}
}

// A method is any token of up to about 1 MiB, the client's to choose: every log line that names it has it only when it is a
// standard one, else "other" (ADR-0020).
func TestLogsNameOnlyKnownMethods(t *testing.T) {
	hangUp := func(r *http.Request) *http.Request {
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		return r.WithContext(ctx)
	}
	same := func(r *http.Request) *http.Request { return r }
	for name, c := range map[string]struct {
		msg     string
		request func(*http.Request) *http.Request
		h       func(*api.ErrorWriter) http.HandlerFunc
	}{
		"access log": {"request", same, func(*api.ErrorWriter) http.HandlerFunc {
			return func(http.ResponseWriter, *http.Request) {}
		}},
		"error": {"request failed", same, func(ew *api.ErrorWriter) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) { ew.Write(w, r, errors.New("boom")) }
		}},
		"hang-up": {"request canceled by the client", hangUp, func(ew *api.ErrorWriter) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) { ew.Write(w, r, context.Canceled) }
		}},
		"failed write": {"response write failed", same, func(ew *api.ErrorWriter) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				ew.Write(w, r, errors.New("broken pipe"))
			}
		}},
		"panic": {"panic", same, func(*api.ErrorWriter) http.HandlerFunc {
			return func(http.ResponseWriter, *http.Request) { panic("boom") }
		}},
	} {
		t.Run(name, func(t *testing.T) {
			for method, want := range map[string]string{
				strings.Repeat("SECRET", 1<<20/6): "other", "SECRET": "other", "get": "other",
				http.MethodGet: "GET", http.MethodPatch: "PATCH", http.MethodConnect: "CONNECT", http.MethodTrace: "TRACE",
			} {
				var buf bytes.Buffer
				logger := testLogger(&buf)
				ew := api.NewErrorWriter(logger)
				r := newReq(t, http.MethodGet, "/", nil)
				r.Method = method
				func() {
					defer func() { _ = recover() }() // an aborted request
					serve(t, api.AccessLog(logger)(api.Recover(ew)(c.h(ew))), c.request(r))
				}()
				if strings.Contains(buf.String(), "SECRET") || buf.Len() > 16<<10 {
					t.Fatalf("the method reached the log (%d bytes)", buf.Len())
				}
				named := false
				for _, l := range logLines(t, &buf) {
					if l["method"] != want {
						t.Errorf("%q line: method %v, want %s", l["msg"], l["method"], want)
					}
					named = named || l["msg"] == c.msg
				}
				if !named {
					t.Fatalf("no %q line: %s", c.msg, buf.String())
				}
			}
		})
	}
}
