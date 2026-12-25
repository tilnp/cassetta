package outbound_test

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tilnp/cassetta/internal/outbound"
)

// counting is a test server that counts the requests it gets.
func counting(t *testing.T, tls bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		_, _ = w.Write([]byte("ok"))
	})
	var srv *httptest.Server
	if tls {
		srv = httptest.NewTLSServer(h)
	} else {
		srv = httptest.NewServer(h)
	}
	t.Cleanup(srv.Close)
	return srv, &n
}

func get(t *testing.T, c *http.Client, url string) error {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
	return err
}

// ADR-0020: the address is checked after DNS resolution, when it is dialled: an allowlisted name that resolves to a
// loopback address (localhost) is refused before any connection, as is a loopback literal.
func TestDialRefusesANameResolvingToLoopback(t *testing.T) {
	c := outbound.NewClient(outbound.Policy{Hosts: []string{"localhost", "127.0.0.1", "[::1]"}})
	for _, url := range []string{"https://localhost/", "https://127.0.0.1/", "https://[::1]/"} {
		if err := get(t, c, url); !errors.Is(err, outbound.ErrBlockedAddress) {
			t.Errorf("GET %s: %v, want ErrBlockedAddress", url, err)
		}
	}
}

// The dialler itself refuses a loopback address, so nothing reaches a server listening there; an e2e policy allows
// loopback (and nothing else that isn't public).
func TestDialerRefusesLoopbackUnlessAllowed(t *testing.T) {
	srv, n := counting(t, false)
	addr := srv.Listener.Addr().String()
	_, port, _ := net.SplitHostPort(addr)
	d := outbound.Dialer(false)
	for _, a := range []string{addr, "localhost:" + port} {
		conn, err := d.DialContext(t.Context(), "tcp", a)
		if err == nil {
			_ = conn.Close()
			t.Fatalf("dial %s: connected", a)
		}
		if !errors.Is(err, outbound.ErrBlockedAddress) {
			t.Fatalf("dial %s: %v, want ErrBlockedAddress", a, err)
		}
	}
	conn, err := outbound.Dialer(true).DialContext(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatalf("dial with loopback allowed: %v", err)
	}
	_ = conn.Close()
	if _, err := outbound.Dialer(true).DialContext(t.Context(), "tcp", "10.255.255.1:9"); !errors.Is(err, outbound.ErrBlockedAddress) {
		t.Fatalf("a private address with loopback allowed: %v, want ErrBlockedAddress", err)
	}
	if n.Load() != 0 {
		t.Fatalf("the server got %d requests", n.Load())
	}
}

// The error names no URL: it would carry the username of a ListenBrainz request (ADR-0020).
func TestBlockedErrorNamesNoURL(t *testing.T) {
	c := outbound.NewClient(outbound.Policy{Hosts: []string{"localhost"}})
	err := get(t, c, "https://localhost/1/user/someone/listens")
	if !errors.Is(err, outbound.ErrBlockedAddress) {
		t.Fatalf("err = %v", err)
	}
	var ue interface{ Unwrap() error }
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(errors.Unwrap(err).Error(), "someone") {
		t.Fatalf("the error inside the url.Error quotes the URL: %v", errors.Unwrap(err))
	}
}

// No proxy from the environment: a proxy would be dialled instead of the checked address.
func TestClientIgnoresProxyVariables(t *testing.T) {
	c := outbound.NewClient(outbound.Policy{Hosts: []string{"api.example.org"}})
	if tr := outbound.BaseTransport(c); tr.Proxy != nil {
		t.Fatal("the transport has a proxy function")
	}
}

// ADR-0020: only an allowlisted host. The check comes before any dial: with loopback allowed (an e2e policy) the
// server could be reached, and still sees nothing for a host that isn't listed.
func TestClientRefusesAHostOffTheAllowlist(t *testing.T) {
	srv, n := counting(t, false)
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	off := outbound.NewClient(outbound.Policy{Hosts: []string{"localhost"}, AllowLoopback: true})
	if err := get(t, off, "http://127.0.0.1:"+port+"/"); !errors.Is(err, outbound.ErrNotAllowed) {
		t.Fatalf("a host off the allowlist: %v, want ErrNotAllowed", err)
	}
	if n.Load() != 0 {
		t.Fatalf("the server got %d requests", n.Load())
	}
	on := outbound.NewClient(outbound.Policy{Hosts: []string{"LocalHost"}, AllowLoopback: true})
	if err := get(t, on, "http://localhost:"+port+"/"); err != nil { // host names compare without case
		t.Fatalf("an allowlisted host: %v", err)
	}
	if n.Load() != 1 {
		t.Fatalf("the server got %d requests, want 1", n.Load())
	}
}

// Outside an e2e build: https only, on the default port, without user info; checked before DNS or a dial.
func TestClientRefusesAnotherSchemePortOrUserInfo(t *testing.T) {
	c := outbound.NewClient(outbound.Policy{Hosts: []string{"api.example.org"}})
	for _, url := range []string{
		"http://api.example.org/",
		"https://api.example.org:8443/",
		"https://api.example.org:80/",
		"https://user:secret@api.example.org/",
		"https://api.example.org.evil.test/",
		"https://evil.test/api.example.org",
		"ftp://api.example.org/",
	} {
		if err := get(t, c, url); !errors.Is(err, outbound.ErrNotAllowed) {
			t.Errorf("GET %s: %v, want ErrNotAllowed", url, err)
		}
	}
}

// redirecting is a server whose /hop/N redirects to /hop/N-1 and /hop/0 to target; /hop/off redirects to target.
func redirecting(t *testing.T, target string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hop/{n}", func(w http.ResponseWriter, r *http.Request) {
		n := r.PathValue("n")
		switch n {
		case "0", "off":
			http.Redirect(w, r, target, http.StatusFound)
		case "ok":
			_, _ = w.Write([]byte("ok"))
		default:
			var i int
			_, _ = fmt.Sscan(n, &i)
			http.Redirect(w, r, fmt.Sprintf("/hop/%d", i-1), http.StatusFound)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// ADR-0020: a redirect goes through the same checks. One off the allowlist is refused, and its target sees nothing;
// one to an allowlisted URL is followed, at most 5 in a row.
func TestRedirectsAreCheckedAgainstTheAllowlist(t *testing.T) {
	off, n := counting(t, false)
	_, offPort, _ := net.SplitHostPort(off.Listener.Addr().String())
	srv := redirecting(t, "http://localhost:"+offPort+"/")
	c := outbound.NewClient(outbound.Policy{Hosts: []string{"127.0.0.1"}, AllowLoopback: true})
	if err := get(t, c, srv.URL+"/hop/off"); !errors.Is(err, outbound.ErrNotAllowed) {
		t.Fatalf("a redirect off the allowlist: %v, want ErrNotAllowed", err)
	}
	if n.Load() != 0 {
		t.Fatalf("the redirect's target got %d requests", n.Load())
	}
	ok := redirecting(t, srv.URL+"/hop/ok")
	if err := get(t, c, ok.URL+"/hop/4"); err != nil { // 5 redirects
		t.Fatalf("5 redirects on the allowlist: %v", err)
	}
	if err := get(t, c, ok.URL+"/hop/5"); !errors.Is(err, outbound.ErrTooManyRedirects) {
		t.Fatalf("6 redirects: %v, want ErrTooManyRedirects", err)
	}
}

// ADR-0020 (amendment of 2026-12-25): a domain can be allowed with all its subdomains, compared by whole labels. The
// cover archive redirects to hosts that change. Everything else about the URL is checked as for a listed host, before
// DNS or a dial.
func TestClientAllowsSubdomains(t *testing.T) {
	c := outbound.NewClient(outbound.Policy{Hosts: []string{"covers.example"}, Subdomains: []string{"archive.example"}})
	for _, url := range []string{
		"https://covers.example/",
		"https://dn1.ca.archive.example/",
		"https://IA6.us.Archive.Example/",
		"https://dn1.archive.example:443/",
	} {
		if !outbound.Allowed(t, c, url) {
			t.Errorf("%s is refused", url)
		}
	}
	for _, url := range []string{
		"https://archive.example/", // the domain itself is listed in Hosts, or not allowed
		"https://evilarchive.example/",
		"https://archive.example.evil.test/",
		"https://dn1.covers.example/", // a listed host brings no subdomains
		"https://.archive.example/",
		"https://dn1..archive.example/",
		"https://dn1.archive.example./",
		"http://dn1.archive.example/",
		"https://dn1.archive.example:8443/",
		"https://user:secret@dn1.archive.example/",
		"https://evil.test/dn1.archive.example",
		"https://evil.test?.archive.example",
	} {
		if outbound.Allowed(t, c, url) {
			t.Errorf("%s is allowed", url)
		}
		if err := get(t, c, url); !errors.Is(err, outbound.ErrNotAllowed) {
			t.Errorf("GET %s: %v, want ErrNotAllowed", url, err)
		}
	}
	// An empty entry would allow every host with a dot at its start or end: it allows nothing.
	if outbound.Allowed(t, outbound.NewClient(outbound.Policy{Subdomains: []string{"", "."}}), "https://evil.test/") {
		t.Error("an empty domain allows a host")
	}
}
