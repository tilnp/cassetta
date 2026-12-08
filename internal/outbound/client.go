package outbound

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

// ErrNotAllowed means the request's URL is not one the policy allows: its scheme, host, port or user info.
var ErrNotAllowed = errors.New("outbound: the URL is not on the allowlist")

// ErrTooManyRedirects means a request was redirected more than MaxRedirects times in a row.
var ErrTooManyRedirects = errors.New("outbound: too many redirects")

// MaxRedirects is how many redirects in a row a request follows; each goes through the same checks.
const MaxRedirects = 5

// ErrBlockedAddress means the host resolved to an address that is not public (Public), so no connection was made.
var ErrBlockedAddress = errors.New("outbound: the address is not public")

// Policy is what a client may reach.
type Policy struct {
	// Hosts are the host names requests may go to, as in a URL's host without the port (a literal IPv6 address in
	// brackets).
	Hosts []string
	// AllowLoopback lets an e2e build reach the fake servers on loopback addresses (ADR-0020); never set otherwise.
	AllowLoopback bool
	// Timeout bounds a whole request, the body's reading included; zero: DefaultTimeout.
	Timeout time.Duration
}

// Timeouts of an outbound request.
const (
	DefaultTimeout        = 60 * time.Second
	dialTimeout           = 10 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
	responseHeaderTimeout = 30 * time.Second
	maxResponseHeader     = 64 << 10
)

// NewClient returns a client that only reaches what p allows.
func NewClient(p Policy) *http.Client {
	if p.Timeout == 0 {
		p.Timeout = DefaultTimeout
	}
	tr := &http.Transport{
		Proxy:                  nil, // a proxy would be dialled instead of the checked address
		DialContext:            Dialer(p.AllowLoopback).DialContext,
		ForceAttemptHTTP2:      true,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    tlsHandshakeTimeout,
		ResponseHeaderTimeout:  responseHeaderTimeout,
		MaxResponseHeaderBytes: maxResponseHeader,
		MaxIdleConns:           4,
		IdleConnTimeout:        90 * time.Second,
	}
	hosts := make([]string, len(p.Hosts))
	for i, h := range p.Hosts {
		hosts[i] = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	}
	return &http.Client{
		Transport: &guard{next: tr, hosts: hosts, loopback: p.AllowLoopback},
		// A redirect's request goes through the guard (and the dialler) like the first one.
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) > MaxRedirects {
				return ErrTooManyRedirects
			}
			return nil
		},
		Timeout: p.Timeout,
	}
}

// Dialer connects only to public addresses (or loopback ones when allowLoopback), checked after DNS resolution: the
// address it is about to connect to, so a name can't resolve to one thing when checked and another when used.
func Dialer(allowLoopback bool) *net.Dialer {
	return &net.Dialer{
		Timeout:   dialTimeout,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("outbound: dial address: %w", ErrBlockedAddress)
			}
			if a := ap.Addr().Unmap(); Public(a) || allowLoopback && a.IsLoopback() {
				return nil
			}
			return ErrBlockedAddress
		},
	}
}

// guard checks every request, a redirect's too, before it reaches the transport.
type guard struct {
	next     *http.Transport
	hosts    []string // without brackets
	loopback bool     // an e2e build: http and any port too
}

func (g *guard) RoundTrip(req *http.Request) (*http.Response, error) {
	if !g.allowed(req.URL) {
		if req.Body != nil {
			_ = req.Body.Close() // a RoundTripper closes the body, even on an error
		}
		return nil, ErrNotAllowed
	}
	return g.next.RoundTrip(req)
}

// allowed reports whether u is https (or, in an e2e build, http) to an allowlisted host on the scheme's default
// port (any port in an e2e build), without user info.
func (g *guard) allowed(u *url.URL) bool {
	if u.User != nil || u.Opaque != "" {
		return false
	}
	switch {
	case u.Scheme == "https":
		if p := u.Port(); p != "" && p != "443" && !g.loopback {
			return false
		}
	case u.Scheme == "http" && g.loopback:
	default:
		return false
	}
	host := u.Hostname()
	return slices.ContainsFunc(g.hosts, func(h string) bool { return strings.EqualFold(h, host) })
}
