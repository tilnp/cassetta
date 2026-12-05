package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func fakeReadyz(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String()
}

func TestHealthcheck(t *testing.T) {
	cases := []struct {
		name string
		addr string
		want int
	}{
		{"ready", fakeReadyz(t, 200), 0},
		{"not ready", fakeReadyz(t, 503), 1},
		{"redirect is not ready", fakeReadyz(t, 302), 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CASSETTA_LISTEN_ADDR", tc.addr)
			if got := run([]string{"healthcheck"}, io.Discard, io.Discard); got != tc.want {
				t.Fatalf("exit code = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestHealthcheckWithoutServer(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	t.Setenv("CASSETTA_LISTEN_ADDR", addr)
	if got := run([]string{"healthcheck"}, io.Discard, io.Discard); got != 1 {
		t.Fatalf("exit code = %d, want 1", got)
	}
}

func TestHealthcheckDialsLoopbackForAWildcardHost(t *testing.T) {
	_, port, _ := net.SplitHostPort(fakeReadyz(t, 200))
	for _, addr := range []string{":" + port, "0.0.0.0:" + port} {
		t.Setenv("CASSETTA_LISTEN_ADDR", addr)
		if got := run([]string{"healthcheck"}, io.Discard, io.Discard); got != 0 {
			t.Errorf("%s: exit code = %d, want 0", addr, got)
		}
	}
}

func TestHealthcheckInvalidConfig(t *testing.T) {
	t.Setenv("CASSETTA_LISTEN_ADDR", "nope")
	if got := run([]string{"healthcheck"}, io.Discard, io.Discard); got != 1 {
		t.Fatalf("exit code = %d, want 1", got)
	}
}

func TestReadyzURL(t *testing.T) {
	for in, want := range map[string]string{
		":8080":          "http://127.0.0.1:8080/readyz",
		"0.0.0.0:80":     "http://127.0.0.1:80/readyz",
		"[::]:8080":      "http://[::1]:8080/readyz",
		"10.0.0.5:8080":  "http://10.0.0.5:8080/readyz",
		"localhost:9000": "http://localhost:9000/readyz",
	} {
		if got := readyzURL(in); got != want {
			t.Errorf("readyzURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// An IPv6 zone holds a '%', which a URL must carry as "%25": a raw one makes the URL unparseable, and the
// healthcheck would report unhealthy forever.
func TestReadyzURLEscapesAnIPv6Zone(t *testing.T) {
	raw := readyzURL("[fe80::1%eth0]:8080")
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("readyzURL gave %q, which does not parse: %v", raw, err)
	}
	if u.Hostname() != "fe80::1%eth0" || u.Port() != "8080" || u.Path != "/readyz" {
		t.Fatalf("parsed %q as host %q port %q path %q", raw, u.Hostname(), u.Port(), u.Path)
	}
}
