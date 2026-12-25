package main

import (
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

const (
	stdLogMsg    = "a library wrote to Go's standard log, its text is left out"
	unaskedBytes = "upstream-secret"
)

// unasked is a server that answers every request with a 404 and then sends more on the idle connection.
func unasked(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = conn.Write([]byte("HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n" + unaskedBytes))
		t.Cleanup(func() { _ = conn.Close() })
	}))
	t.Cleanup(srv.Close)
	return srv
}

// serveWith points one of the next serve's upstreams (lbServer, caaServer) at srv.
func serveWith(t *testing.T, upstream **httptest.Server, srv *httptest.Server) {
	t.Helper()
	lbMu.Lock()
	prev := *upstream
	*upstream = srv
	lbMu.Unlock()
	t.Cleanup(func() {
		lbMu.Lock()
		*upstream = prev
		lbMu.Unlock()
	})
}

// Go's HTTP client writes what a server sends on an idle connection to the standard logger. No byte of it gets into the log, only that
// it happened (ADR-0020), whichever server it was.
func TestServeKeepsUpstreamBytesOutOfTheLog(t *testing.T) {
	for name, tc := range map[string]struct {
		upstream **httptest.Server
		ask      func(t *testing.T, base, cookie string)
	}{
		"ListenBrainz": {&lbServer, func(t *testing.T, base, cookie string) {
			t.Helper()
			if r := call(t, http.MethodPost, base+"/api/setup", cookie, `{"lbUsername":"rob"}`); r.status/100 != 2 {
				t.Fatalf("POST /api/setup: %d %s", r.status, r.body)
			}
			if r := call(t, http.MethodPost, base+"/api/syncs", cookie, `{"mode":"full"}`); r.status != 202 {
				t.Fatalf("POST /api/syncs: %d %s", r.status, r.body)
			}
		}},
		"the archive": {&caaServer, func(t *testing.T, base, cookie string) {
			t.Helper()
			importCover(t, base, cookie)
			if r := call(t, http.MethodGet, smallCover(t, base, "releases"), "", ""); r.status != 404 {
				t.Fatalf("the cover: %d %s", r.status, r.body)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			var std syncBuffer // what gets past Cassetta's log
			prev := log.Writer()
			log.SetOutput(&std)
			t.Cleanup(func() { log.SetOutput(prev) })
			setServeEnv(t)
			serveWith(t, tc.upstream, unasked(t))
			addr, stderr, stop := startServe(t)
			base := "http://" + addr
			waitForReady(t, addr, stderr)
			tc.ask(t, base, login(t, base))
			waitUntil(t, "a line about the bytes", func() bool {
				return std.String() != "" || strings.Contains(stderr.String(), stdLogMsg)
			})
			stop()
			if got := std.String() + stderr.String(); strings.Contains(got, unaskedBytes) {
				t.Errorf("what the server sent is in the log:\n%s", got)
			}
			if source, _ := waitForLog(t, stderr, stdLogMsg)["source"].(string); !regexp.MustCompile(`^transport\.go:\d+$`).MatchString(source) {
				t.Errorf("source %q, want the line in net/http's transport.go", source)
			}
		})
	}
}

// Whatever the text is, one JSON line with the place it came from is left of it, until serve ends.
func TestStdLogKeepsOnlyTheSource(t *testing.T) {
	var before, buf syncBuffer
	prev, flags := log.Writer(), log.Flags()
	log.SetOutput(&before)
	t.Cleanup(func() { log.SetOutput(prev); log.SetFlags(flags) })
	restore := takeStdLog(slog.New(slog.NewJSONHandler(&buf, nil)))
	for _, text := range []string{"secret", "a: secret: b", "\"secret\"\nsecret: {\"level\":\"secret\"}\n", ": secret", ""} {
		log.Print(text)
	}
	restore()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 5 || strings.Contains(buf.String(), "secret") || before.String() != "" {
		t.Fatalf("%d lines, want 5 without the text:\n%s\npast the log: %q", len(lines), buf.String(), before.String())
	}
	for _, line := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		source, _ := m["source"].(string)
		if m["msg"] != stdLogMsg || m["level"] != "WARN" || !regexp.MustCompile(`^stdlog_test\.go:\d+$`).MatchString(source) {
			t.Errorf("line %q", line)
		}
	}
	if log.Print("again"); !strings.Contains(before.String(), "again") || log.Flags() != flags {
		t.Errorf("not restored: %q, flags %d, want %d", before.String(), log.Flags(), flags)
	}
}
