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
	"strings"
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

// answerError is an ErrUpstream with its reason: what LB's answer was instead of what was asked for, in our own words, since it
// is logged (ADR-0017). A status has a type of its own, statusError.
type answerError string

const (
	errHTML             answerError = "html instead of json" // now and then LB sends a page that wants to check the browser
	errNotListens       answerError = "not a page of listens"
	errNotCount         answerError = "not a count"
	errTooLarge         answerError = "body too large"
	errRedirect         answerError = "redirect not allowed"
	errTooManyRedirects answerError = "too many redirects"
	errAddress          answerError = "address not public"
	errPastMaxTS        answerError = "listen past max_ts"
	errNoTime           answerError = "page without a time"
)

func (e answerError) Error() string { return string(e) }

func (answerError) Unwrap() error { return ErrUpstream }

// statusError is an answer other than 200 or 404: rate limited for a 429, else upstream.
type statusError struct{ code int }

func (e *statusError) Error() string { return "status " + strconv.Itoa(e.code) }

func (e *statusError) Unwrap() error {
	if e.code == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	return ErrUpstream
}

// Reason says why a request or a walk failed, for the log: one of a fixed set of our own words, or "status" and the code.
// Never anything else from the answer, nor the error's text: a transport error can quote what the server sent (ADR-0020).
// Empty for an error that has none.
func Reason(err error) string {
	var ae answerError
	var se *statusError
	switch {
	case errors.As(err, &ae):
		return ae.Error()
	case errors.As(err, &se):
		return se.Error()
	case errors.Is(err, ErrUnreachable):
		return "unreachable"
	}
	return ""
}

// MaxBodyBytes caps a response body: a page of 1,000 listens is a few MB.
const MaxBodyBytes = 16 << 20

// Listens returns one page of user's listens: those with listened_at before maxTS (no bound when 0), newest first,
// at most the page size. Each is a raw listen object, for listen.DecodeLB.
func (c *Client) Listens(ctx context.Context, user string, maxTS int64) ([]json.RawMessage, error) {
	q := url.Values{"count": {strconv.Itoa(c.page)}}
	if maxTS != 0 {
		q.Set("max_ts", strconv.FormatInt(maxTS, 10)) // never min_ts as well (ADR-0017)
	}
	page, err := get(ctx, c, user, "listens", q, func(body []byte) ([]json.RawMessage, error) {
		if page, ok := pageOf(body, c.page); ok {
			return page, nil
		}
		return nil, errNotListens
	})
	if err != nil {
		return nil, fmt.Errorf("lbclient: listens: %w", err)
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
	n, err := get(ctx, c, user, "listen-count", url.Values{}, countOf)
	if err != nil {
		return 0, fmt.Errorf("lbclient: listen-count: %w", err)
	}
	return n, nil
}

// countOf reads a listen-count's body.
func countOf(body []byte) (int64, error) {
	var env struct {
		Payload *struct {
			Count *int64 `json:"count"`
		} `json:"payload"`
	}
	if err := jsonv2.Unmarshal(body, &env); err != nil || env.Payload == nil || env.Payload.Count == nil ||
		*env.Payload.Count < 0 {
		return 0, errNotCount
	}
	return *env.Payload.Count, nil
}

// Pacing (LB's rate limiting rules) and retries (ADR-0017).
const (
	MinInterval      = time.Second      // LB asks for at most one call per second
	MaxRateLimitWait = 60 * time.Second // the longest wait for a rate-limit window to reset
	MaxAttempts      = 5                // tries of one request that may fail otherwise than with a wrong body
	MaxTotalAttempts = 10               // tries of one request in all
	firstBackoff     = 2 * time.Second  // the first retry's wait after a failure; it doubles up to maxBackoff
	maxBackoff       = 30 * time.Second
)

// get sends GET /1/user/{user}/{endpoint}?q and returns what read makes of a 200's body, or fails when the body isn't
// what the endpoint promises. Requests are serialized and paced: at least MinInterval apart, and after an exhausted window
// (X-RateLimit-Remaining: 0) not before it resets. A failure worth retrying is sent again until the MaxAttempts-th that is
// no wrong body, or the MaxTotalAttempts-th in all: the last failure is the error. It is sent as it was: LB's check of the
// browser is never passed or avoided (ADR-0017).
func get[T any](ctx context.Context, c *Client, user, endpoint string, q url.Values, read func([]byte) (T, error)) (T, error) {
	var none T
	u := *c.base
	u.Path = "/1/user/" + user + "/" + endpoint
	u.RawPath = "/1/user/" + url.PathEscape(user) + "/" + endpoint
	u.RawQuery = q.Encode()
	c.mu.Lock()
	defer c.mu.Unlock()
	others := 0 // the failures that are no wrong body
	for attempt := 1; ; attempt++ {
		if err := c.pace(ctx); err != nil {
			return none, err
		}
		body, h, err := c.once(ctx, u.String())
		if err == nil {
			var v T
			if v, err = read(body); err == nil {
				return v, nil
			}
			if isHTML(h, body) {
				err = errHTML
			}
		} else {
			others++
		}
		if !retried(err) || others == MaxAttempts || attempt == MaxTotalAttempts {
			return none, err
		}
		wait := retryAfter(err, h, attempt)
		c.log.DebugContext(ctx, "ListenBrainz request retried", "attempt", attempt, "wait", wait.String(),
			"reason", Reason(err))
		c.notBefore(wait)
	}
}

// isHTML reports whether a body that isn't what was asked for is an HTML page: by its Content-Type or its beginning.
func isHTML(h http.Header, body []byte) bool {
	const html = "text/html"
	declared, _, _ := strings.Cut(h.Get("Content-Type"), ";")
	return strings.EqualFold(strings.TrimSpace(declared), html) || strings.HasPrefix(http.DetectContentType(body), html)
}

// retried says whether a request that failed with err is worth sending again: after a wrong body, a network error and any
// status but 404. The rest is final: a 404, a body over the limit, a request the outbound policy refuses, a canceled context.
func retried(err error) bool {
	var se *statusError
	return errors.Is(err, errHTML) || errors.Is(err, errNotListens) || errors.Is(err, errNotCount) ||
		errors.Is(err, ErrUnreachable) || errors.As(err, &se)
}

// retryAfter is how long to wait after a request's attempt-th failure: a 429's X-RateLimit-Reset-In, else 2, 4, 8, 16, then
// 30 s each.
func retryAfter(err error, h http.Header, attempt int) time.Duration {
	if errors.Is(err, ErrRateLimited) {
		if d, ok := resetIn(h); ok {
			return d
		}
	}
	return min(firstBackoff<<(attempt-1), maxBackoff)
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
		if r, ok := refused(err); ok { // the policy, not the network: the next attempt would be refused alike
			return nil, nil, r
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
		return nil, nil, errTooLarge
	}
	return body, resp.Header, nil
}

// refused is why the outbound client refused the request (ADR-0020), if it did: a redirect off the allowlist, too many
// redirects, or an address that isn't public. LB answering so is upstream, and final.
func refused(err error) (answerError, bool) {
	switch {
	case errors.Is(err, outbound.ErrNotAllowed): // the base URL is on the allowlist, so only a redirect isn't
		return errRedirect, true
	case errors.Is(err, outbound.ErrTooManyRedirects):
		return errTooManyRedirects, true
	case errors.Is(err, outbound.ErrBlockedAddress):
		return errAddress, true
	}
	return "", false
}

// unwrapURL drops a url.Error's text, which quotes the URL and with it the username.
func unwrapURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
