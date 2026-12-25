package api_test

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
)

func TestHTTPServerHasTimeouts(t *testing.T) {
	srv := api.NewHTTPServer(http.NotFoundHandler(), nil)
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Fatalf("timeouts: read-header %v, read %v, write %v, idle %v",
			srv.ReadHeaderTimeout, srv.ReadTimeout, srv.WriteTimeout, srv.IdleTimeout)
	}
	if srv.ReadHeaderTimeout > srv.ReadTimeout {
		t.Errorf("read-header timeout %v exceeds read timeout %v", srv.ReadHeaderTimeout, srv.ReadTimeout)
	}
	if api.ShutdownTimeout >= 10*time.Second {
		t.Errorf("shutdown timeout %v must end before Docker's default 10 s stop grace period", api.ShutdownTimeout)
	}
}

// The server's own errors, which net/http reports, are in the log in full: they are about Cassetta's code, not about what another
// server sent, and are needed to find a mistake. None goes to Go's standard logger, of which only the source is kept.
func TestHTTPServerLogsItsOwnErrorsInFull(t *testing.T) {
	var buf, std bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&std)
	t.Cleanup(func() { log.SetOutput(prev) })
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = api.NewHTTPServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		w.WriteHeader(http.StatusTeapot)
	}), testLogger(&buf))
	srv.Start()
	status, _, _ := send(t, srv, http.MethodGet, "/", "")
	srv.Close() // the request has ended: its line is written
	if status != http.StatusNoContent {
		t.Fatalf("status %d", status)
	}
	lines := logLines(t, &buf)
	if len(lines) != 1 || lines[0]["level"] != "WARN" {
		t.Fatalf("log lines %v, want one warning", lines)
	}
	want := regexp.MustCompile(`^http: superfluous response\.WriteHeader call from \S+TestHTTPServerLogsItsOwnErrorsInFull\S* \(server_test\.go:\d+\)$`)
	if msg, _ := lines[0]["msg"].(string); !want.MatchString(msg) {
		t.Errorf("msg %q, want net/http's whole message", msg)
	}
	if std.Len() != 0 {
		t.Errorf("in Go's standard log: %q", std.String())
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func TestRunCompletesInFlightRequestOnShutdown(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "done")
	})
	ln := listen(t)
	ctx, stop := context.WithCancel(t.Context())
	runErr := make(chan error, 1)
	go func() { runErr <- api.Run(ctx, api.NewHTTPServer(h, nil), ln, 5*time.Second) }()

	type result struct {
		body string
		err  error
	}
	got := make(chan result, 1)
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+ln.Addr().String(), nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			got <- result{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		got <- result{string(b), err}
	}()

	<-started
	stop() // as SIGTERM does
	select {
	case err := <-runErr:
		t.Fatalf("Run returned %v while a request was in flight", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	if r := <-got; r.err != nil || r.body != "done" {
		t.Fatalf("in-flight request: body %q, err %v", r.body, r.err)
	}
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after shutdown")
	}
}

func TestRunFailsWhenShutdownTimesOut(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	h := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	})
	ln := listen(t)
	ctx, stop := context.WithCancel(t.Context())
	runErr := make(chan error, 1)
	go func() { runErr <- api.Run(ctx, api.NewHTTPServer(h, nil), ln, 50*time.Millisecond) }()
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+ln.Addr().String(), nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-started
	stop()
	select {
	case err := <-runErr:
		if err == nil {
			t.Fatal("Run = nil, want a shutdown timeout error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not give up after the shutdown timeout")
	}
}

func TestRunReturnsServeError(t *testing.T) {
	ln := listen(t)
	_ = ln.Close()
	if err := api.Run(t.Context(), api.NewHTTPServer(http.NotFoundHandler(), nil), ln, time.Second); err == nil {
		t.Fatal("Run on a closed listener = nil, want an error")
	}
}

// The request targets net/http and the ServeMux answer themselves, in plain text or with an empty body, get our own
// answers: security headers, a request id and one access log line (ADR-0020, ADR-0025). The asterisk-form is only for
// OPTIONS (RFC 9112 section 3.2.4), which keeps the empty 200 net/http gives it.
func TestRequestTargetsOutsideTheRoutes(t *testing.T) {
	for _, c := range []struct {
		request string
		want    int
	}{
		{"CONNECT example.com:443", http.StatusNotFound},
		{"GET *", http.StatusBadRequest},
		{"POST *", http.StatusBadRequest},
		{"OPTIONS *", http.StatusOK},
	} {
		t.Run(c.request, func(t *testing.T) {
			var log bytes.Buffer
			srv := api.NewHTTPServer(api.NewHandler(api.Options{Auth: &fakeAuth{}, Logger: testLogger(&log)}), nil)
			ln := listen(t)
			served := make(chan struct{})
			go func() { defer close(served); _ = srv.Serve(ln) }()
			conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", ln.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.WriteString(conn, c.request+" HTTP/1.1\r\nHost: cassetta.test\r\nConnection: close\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			_ = srv.Shutdown(t.Context()) // the request has ended: its log line is written
			<-served
			if resp.StatusCode != c.want {
				t.Errorf("status %d, want %d", resp.StatusCode, c.want)
			}
			if resp.Header.Get("Content-Security-Policy") == "" || resp.Header.Get("X-Request-Id") == "" {
				t.Errorf("no security headers or request id: %v", resp.Header)
			}
			lines := logLines(t, &log)
			if len(lines) != 1 || lines[0]["msg"] != "request" || lines[0]["status"] != float64(c.want) {
				t.Errorf("log lines %v, want one request line with status %d", lines, c.want)
			}
			if c.want == http.StatusOK {
				if len(body) != 0 {
					t.Errorf("body %q, want none", body)
				}
				return
			}
			if p := decodeProblem(t, resp.Header, body); p.Status != c.want {
				t.Errorf("problem %+v", p)
			}
		})
	}
}

// A client that never reads its answer doesn't hold a shutdown up: its write is cut off before the shutdown times out,
// while a request that takes a moment still gets its answer (ADR-0020).
func TestRunCutsOffAStuckWrite(t *testing.T) {
	started := make(chan struct{}, 2)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		if r.URL.Path == "/slow" {
			time.Sleep(500 * time.Millisecond)
			_, _ = io.WriteString(w, "done")
			return
		}
		for chunk := make([]byte, 1<<20); ; {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	})
	ln := listen(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	runErr := make(chan error, 1)
	go func() { runErr <- api.Run(ctx, api.NewHTTPServer(h, nil), ln, 4*time.Second) }()
	dial := func(path string) net.Conn {
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: cassetta.test\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		<-started
		return conn
	}
	stuck := dial("/")
	defer func() { _ = stuck.Close() }()
	slow := dial("/slow")
	defer func() { _ = slow.Close() }()
	stop() // as SIGTERM does
	_ = slow.SetReadDeadline(time.Now().Add(5 * time.Second))
	if got, err := io.ReadAll(slow); err != nil || !bytes.HasSuffix(got, []byte("done")) {
		t.Errorf("the slow request got %q, %v; want its answer", got, err)
	}
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after shutdown")
	}
}
