// Package lbclient reads a user's listens from the ListenBrainz API (ADR-0017) through the allowlisted outbound
// client (ADR-0020): pages backward by max_ts, never with min_ts; requests at least a second apart, as LB asks;
// 429s, failures and answers that aren't what was asked for retried a bounded number of times.
package lbclient

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/outbound"
)

// Options configure a client. HTTP and BaseURL are required; zero values take the defaults.
type Options struct {
	HTTP      *http.Client // the allowlisted client (NewDefault), or a test's
	BaseURL   string       // scheme://host[:port], no path
	UserAgent string
	PageSize  int // listens per request, 1 to MaxPageSize; default MaxPageSize
	Now       func() time.Time
	Sleep     func(ctx context.Context, d time.Duration) error // waits d or until ctx ends (its error)
	Logger    *slog.Logger
}

// MaxPageSize is the most listens LB returns for one request (MAX_ITEMS_PER_GET).
const MaxPageSize = 1000

// Client reads listens. Safe for concurrent use; its requests are serialized by the pacing.
type Client struct {
	http *http.Client
	base *url.URL
	ua   string
	page int
	now  func() time.Time
	wait func(ctx context.Context, d time.Duration) error
	log  *slog.Logger

	mu   sync.Mutex // serializes requests, for the pacing
	next time.Time  // when the next request may start
}

var errBaseURL = errors.New("lbclient: the base URL must be http(s)://host[:port] without a path")

// New returns a client.
func New(o Options) (*Client, error) {
	if o.HTTP == nil {
		return nil, errors.New("lbclient: no HTTP client")
	}
	u, err := url.Parse(o.BaseURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || (u.Path != "" && u.Path != "/") ||
		u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errBaseURL
	}
	u.Path = ""
	if o.PageSize <= 0 || o.PageSize > MaxPageSize {
		o.PageSize = MaxPageSize
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Sleep == nil {
		o.Sleep = sleep
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	return &Client{http: o.HTTP, base: u, ua: o.UserAgent, page: o.PageSize, now: o.Now, wait: o.Sleep, log: o.Logger}, nil
}

// NewDefault returns the client a server uses: ListenBrainz's API through the allowlisted outbound client (an e2e
// build may point it at a fake, ADR-0020). userAgent names the application and its version.
func NewDefault(userAgent string, logger *slog.Logger) *Client {
	base, loopback := endpoint()
	u, err := url.Parse(base)
	if err != nil {
		panic(fmt.Sprintf("lbclient: base URL: %v", err)) // a constant, or an e2e build's test setting
	}
	c, err := New(Options{
		HTTP:    outbound.NewClient(outbound.Policy{Hosts: []string{u.Hostname()}, AllowLoopback: loopback}),
		BaseURL: base, UserAgent: userAgent, Logger: logger,
	})
	if err != nil {
		panic(err)
	}
	return c
}

// BaseURL is the API's base URL.
func (c *Client) BaseURL() string { return c.base.String() }

// sleep waits d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
