package caaclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/tilnp/cassetta/internal/domain/mbid"
	"github.com/tilnp/cassetta/internal/outbound"
)

// Size is a thumbnail the archive offers: the longer side in pixels.
type Size int

// The sizes Cassetta uses (ADR-0022): Small in a list's rows, Large in its lead tiles.
const (
	Small Size = 250
	Large Size = 500
)

// MaxBytes caps a cover (ADR-0020); the archive's 500 px thumbnails are around 100 KB.
const MaxBytes = 2 << 20

// Error classes. An error wraps one of these and never quotes the archive's answer, the release or an address (ADR-0020).
var (
	ErrBadRequest  = errors.New("caaclient: not an MBID or not a size the archive is asked for")
	ErrNoCover     = errors.New("caaclient: the release has no cover") // the archive's own 404, not one after its redirect
	ErrBusy        = errors.New("caaclient: the archive asks to wait") // always a *BusyError
	ErrUpstream    = errors.New("caaclient: the archive answered something unexpected")
	ErrUnreachable = errors.New("caaclient: the archive could not be reached")
)

// MaxRetryAfter caps the wait a BusyError passes on (ADR-0022).
const MaxRetryAfter = time.Hour

// BusyError is a 429 or a 503.
type BusyError struct {
	RetryAfter time.Duration // what the archive asked for, at most MaxRetryAfter; 0 when it named no time to come
}

func (e *BusyError) Error() string { return ErrBusy.Error() }
func (e *BusyError) Unwrap() error { return ErrBusy }

// Front returns the front cover of a release as the archive sent it: a JPEG (CheckJPEG) of at most MaxBytes. It sends one request and follows
// its redirects; a failure isn't tried again. When ctx ends, its error is returned.
func (c *Client) Front(ctx context.Context, release string, size Size) ([]byte, error) {
	if !mbid.Valid(release) || size != Small && size != Large {
		return nil, ErrBadRequest
	}
	u := *c.base
	u.Path = "/release/" + release + "/front-" + strconv.Itoa(int(size))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrBadRequest // never reached: the URL is built from parts
	}
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "image/jpeg")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, failure(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		if resp.Request.Response != nil { // after a redirect: the archive has a cover, its storage doesn't find it now
			return nil, fmt.Errorf("status 404 after a redirect: %w", ErrUpstream)
		}
		return nil, ErrNoCover
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return nil, &BusyError{RetryAfter: c.retryAfter(resp.Header)}
	default:
		return nil, fmt.Errorf("status %d: %w", resp.StatusCode, ErrUpstream)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return nil, failure(ctx, err)
	}
	if len(body) > MaxBytes {
		return nil, fmt.Errorf("the cover is over %d bytes: %w", MaxBytes, ErrUpstream)
	}
	if err := CheckJPEG(body); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	return body, nil
}

// failure classes a request's error. Its own text isn't kept: it can quote the URL, a redirect's target or an address.
func failure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// The policy refused it (ADR-0020), not the network: a redirect off the allowlist, too many of them, or an address
	// that isn't public. The archive answering so is unexpected.
	if errors.Is(err, outbound.ErrNotAllowed) || errors.Is(err, outbound.ErrTooManyRedirects) ||
		errors.Is(err, outbound.ErrBlockedAddress) {
		return fmt.Errorf("a request the outbound policy refuses: %w", ErrUpstream)
	}
	reason := "the connection failed"
	var dns *net.DNSError
	var timeout net.Error
	switch {
	case errors.As(err, &timeout) && timeout.Timeout():
		reason = "timeout"
	case errors.As(err, &dns):
		reason = "the name was not resolved"
	}
	return fmt.Errorf("%s: %w", reason, ErrUnreachable)
}

// retryAfter reads Retry-After, whole seconds or a date: at most MaxRetryAfter, 0 when it names no time to come.
func (c *Client) retryAfter(h http.Header) time.Duration {
	v := h.Get("Retry-After")
	if n, err := strconv.ParseInt(v, 10, 64); err == nil || errors.Is(err, strconv.ErrRange) { // then n is the largest or smallest
		return time.Duration(max(0, min(n, int64(MaxRetryAfter/time.Second)))) * time.Second
	}
	if at, err := http.ParseTime(v); err == nil {
		return max(0, min(at.Sub(c.now()), MaxRetryAfter))
	}
	return 0
}
