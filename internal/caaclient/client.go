// Package caaclient gets front covers from the Cover Art Archive (ADR-0022) through the allowlisted outbound client
// (ADR-0020). What the archive sends is untrusted.
package caaclient

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/tilnp/cassetta/internal/outbound"
)

// Options configure a client. HTTP and BaseURL are required.
type Options struct {
	HTTP      *http.Client // the allowlisted client (NewDefault), or a test's
	BaseURL   string       // scheme://host[:port], no path
	UserAgent string
	Now       func() time.Time // default time.Now
}

// Client gets covers. Safe for concurrent use.
type Client struct {
	http *http.Client
	base *url.URL
	ua   string
	now  func() time.Time
}

var errBaseURL = errors.New("caaclient: the base URL must be http(s)://host[:port] without a path")

// New returns a client.
func New(o Options) (*Client, error) {
	if o.HTTP == nil {
		return nil, errors.New("caaclient: no HTTP client")
	}
	u, err := url.Parse(o.BaseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || (u.Path != "" && u.Path != "/") ||
		u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errBaseURL
	}
	u.Path = ""
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Client{http: o.HTTP, base: u, ua: o.UserAgent, now: o.Now}, nil
}

// NewDefault returns the client a server uses: the archive through the allowlisted outbound client (an e2e build may
// point it at a fake, ADR-0020). userAgent names the application and its version, never the admin's contact: the
// archive's redirects would pass it on (ADR-0022).
func NewDefault(userAgent string) *Client {
	base, loopback := endpoint()
	u, err := url.Parse(base)
	if err != nil {
		panic(fmt.Sprintf("caaclient: base URL: %v", err)) // a constant, or an e2e build's test setting
	}
	c, err := New(Options{
		HTTP: outbound.NewClient(outbound.Policy{
			Hosts: []string{u.Hostname(), archiveHost}, Subdomains: []string{archiveHost}, AllowLoopback: loopback,
		}),
		BaseURL: base, UserAgent: userAgent,
	})
	if err != nil {
		panic(err)
	}
	return c
}

// BaseURL is the archive's base URL.
func (c *Client) BaseURL() string { return c.base.String() }
