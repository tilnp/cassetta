package lbclient

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/tilnp/cassetta/internal/outbound"
)

// Error classes. An error wraps one of these and never quotes LB's answer or the request's URL, which names the
// user (ADR-0020, ADR-0025).
var (
	ErrUserNotFound = errors.New("lbclient: the ListenBrainz user was not found")
	ErrUpstream     = errors.New("lbclient: ListenBrainz answered something unexpected")
	ErrUnreachable  = errors.New("lbclient: ListenBrainz could not be reached")
	ErrRateLimited  = errors.New("lbclient: ListenBrainz kept rate limiting")
)

// MaxBodyBytes caps a response body: a page of 1,000 listens is a few MB.
const MaxBodyBytes = 16 << 20

// Listens returns one page of user's listens: those with listened_at before maxTS (no bound when 0), newest first,
// at most the page size. Each is a raw listen object, for listen.DecodeLB.
func (c *Client) Listens(ctx context.Context, user string, maxTS int64) ([]json.RawMessage, error) {
	q := url.Values{"count": {strconv.Itoa(c.page)}}
	if maxTS != 0 {
		q.Set("max_ts", strconv.FormatInt(maxTS, 10)) // never min_ts as well (ADR-0017)
	}
	body, err := c.get(ctx, user, "listens", q)
	if err != nil {
		return nil, fmt.Errorf("lbclient: listens: %w", err)
	}
	page, ok := pageOf(body, c.page)
	if !ok {
		return nil, fmt.Errorf("lbclient: listens: the body is not a page of listens: %w", ErrUpstream)
	}
	return page, nil
}

// pageOf reads a page's listens, as sent. Everything around them is decoded strictly: a body that isn't a page is
// refused, and so is a page of more than size listens, the count asked for, before the rest of it is read. A listen only
// has to be JSON: invalid UTF-8, a lone surrogate or a duplicate member in one doesn't fail its page (ADR-0017,
// amendment of 2026-12-20), since listen.DecodeLB refuses that listen alone.
func pageOf(body []byte, size int) ([]json.RawMessage, bool) {
	dec := jsontext.NewDecoder(bytes.NewReader(body), jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true))
	if !enter(dec, "payload") || !enter(dec, "listens") {
		return nil, false
	}
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != '[' {
		return nil, false
	}
	start := dec.InputOffset() - 1
	page := []json.RawMessage{}
	for dec.PeekKind() != ']' {
		l, err := dec.ReadValue()
		if err != nil || len(page) == size {
			return nil, false
		}
		page = append(page, json.RawMessage(l.Clone())) // l is valid only until the next read
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, false
	}
	var env struct {
		Payload *struct {
			Listens *[]jsontext.Value `json:"listens"`
		} `json:"payload"`
	}
	around := slices.Concat(body[:start], []byte("[]"), body[dec.InputOffset():])
	if jsonv2.Unmarshal(around, &env) != nil || env.Payload == nil || env.Payload.Listens == nil {
		return nil, false
	}
	return page, true
}

// enter reads the object that comes next up to its first member name, whose value is then next. False when no object
// comes next or it has no such member.
func enter(dec *jsontext.Decoder, name string) bool {
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != '{' {
		return false
	}
	for dec.PeekKind() == '"' {
		tok, err := dec.ReadToken()
		if err != nil {
			return false
		}
		if tok.String() == name {
			return true
		}
		if dec.SkipValue() != nil {
			return false
		}
	}
	return false
}

// ListenCount returns how many listens LB stores for user (GET /1/user/{user}/listen-count).
func (c *Client) ListenCount(ctx context.Context, user string) (int64, error) {
	body, err := c.get(ctx, user, "listen-count", url.Values{})
	if err != nil {
		return 0, fmt.Errorf("lbclient: listen-count: %w", err)
	}
	var env struct {
		Payload *struct {
			Count *int64 `json:"count"`
		} `json:"payload"`
	}
	if err := jsonv2.Unmarshal(body, &env); err != nil || env.Payload == nil || env.Payload.Count == nil ||
		*env.Payload.Count < 0 {
		return 0, fmt.Errorf("lbclient: listen-count: the body is not a count: %w", ErrUpstream)
	}
	return *env.Payload.Count, nil
}

// Pacing (LB's rate limiting rules).
const (
	MinInterval      = time.Second      // LB asks for at most one call per second
	MaxRateLimitWait = 60 * time.Second // the longest wait for a rate-limit window to reset
	MaxAttempts      = 5                // tries of one request: a 429, a 5xx or a network error is retried
	firstBackoff     = 2 * time.Second  // the first retry's wait after a failure; it doubles
)

// get sends GET /1/user/{user}/{endpoint}?q and returns the body of a 200. Requests are serialized and paced: at
// least MinInterval apart, and after an exhausted window (X-RateLimit-Remaining: 0) not before it resets. A failure
// worth retrying is sent again, up to MaxAttempts tries (see retryAfter).
func (c *Client) get(ctx context.Context, user, endpoint string, q url.Values) ([]byte, error) {
	u := *c.base
	u.Path = "/1/user/" + user + "/" + endpoint
	u.RawPath = "/1/user/" + url.PathEscape(user) + "/" + endpoint
	u.RawQuery = q.Encode()
	c.mu.Lock()
	defer c.mu.Unlock()
	for attempt := 1; ; attempt++ {
		if err := c.pace(ctx); err != nil {
			return nil, err
		}
		body, h, err := c.once(ctx, u.String())
		if err == nil {
			return body, nil
		}
		wait, retry := retryAfter(err, h, attempt)
		if !retry || attempt == MaxAttempts {
			return nil, err
		}
		c.log.DebugContext(ctx, "ListenBrainz request retried", "attempt", attempt, "wait", wait.String(),
			"reason", retryReason(err))
		c.notBefore(wait)
	}
}

// retryAfter says whether a failed request is sent again and after how long: a 429 after X-RateLimit-Reset-In
// (else as a failure), a 5xx or a network error after 2, 4, 8, 16 s. Anything else is final.
func retryAfter(err error, h http.Header, attempt int) (time.Duration, bool) {
	backoff := firstBackoff << (attempt - 1)
	var se *statusError
	switch {
	case errors.As(err, &se) && se.code == http.StatusTooManyRequests:
		if d, ok := resetIn(h); ok {
			return d, true
		}
		return backoff, true
	case errors.As(err, &se) && se.code >= 500, errors.Is(err, ErrUnreachable):
		return backoff, true
	}
	return 0, false
}

// retryReason names why a request is retried, never with the error's text: a transport error can quote what the
// server sent (ADR-0020).
func retryReason(err error) string {
	var se *statusError
	if errors.As(err, &se) {
		return se.Error()
	}
	return "unreachable"
}

// statusError is an answer other than 200 or 404: rate limited for a 429, else upstream.
type statusError struct{ code int }

func (e *statusError) Error() string { return "status " + strconv.Itoa(e.code) }

func (e *statusError) Unwrap() error {
	if e.code == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	return ErrUpstream
}

// pace waits until the next request may start, and sets when the one after it may.
func (c *Client) pace(ctx context.Context) error {
	if d := c.next.Sub(c.now()); d > 0 {
		if err := c.wait(ctx, d); err != nil {
			return err
		}
	}
	c.next = c.now().Add(MinInterval)
	return nil
}

// notBefore delays the next request until at least d from now.
func (c *Client) notBefore(d time.Duration) {
	if t := c.now().Add(min(d, MaxRateLimitWait)); t.After(c.next) {
		c.next = t
	}
}

// resetIn reads X-RateLimit-Reset-In, whole seconds; ok is false when it is absent or not a number.
func resetIn(h http.Header) (time.Duration, bool) {
	n, err := strconv.Atoi(h.Get("X-RateLimit-Reset-In"))
	if err != nil || n < 0 {
		return 0, false
	}
	return time.Duration(min(n, int(MaxRateLimitWait/time.Second))) * time.Second, true
}

// once sends one request and returns the body of a 200, or an error and the response's headers.
func (c *Client) once(ctx context.Context, rawURL string) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("request: %w", ErrUpstream) // never reached: the URL is built from parts
	}
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if refused(err) { // the policy, not the network: the next attempt would be refused alike
			return nil, nil, fmt.Errorf("a request the outbound policy refuses: %w", ErrUpstream)
		}
		return nil, nil, fmt.Errorf("%w: %w", ErrUnreachable, unwrapURL(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if d, ok := resetIn(resp.Header); ok {
			c.notBefore(d)
		}
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, resp.Header, ErrUserNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, resp.Header, &statusError{code: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, fmt.Errorf("%w: reading the body: %w", ErrUnreachable, unwrapURL(err))
	}
	if len(body) > MaxBodyBytes {
		return nil, nil, fmt.Errorf("the body is over %d bytes: %w", MaxBodyBytes, ErrUpstream)
	}
	return body, resp.Header, nil
}

// refused reports whether the outbound client refused the request (ADR-0020): a redirect off the allowlist, too
// many redirects, or an address that isn't public. LB answering so is upstream, and final.
func refused(err error) bool {
	return errors.Is(err, outbound.ErrNotAllowed) || errors.Is(err, outbound.ErrTooManyRedirects) ||
		errors.Is(err, outbound.ErrBlockedAddress)
}

// unwrapURL drops a url.Error's text, which quotes the URL and with it the username.
func unwrapURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
