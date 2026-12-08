package lbclient

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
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
	var env struct {
		Payload *struct {
			Listens *[]jsontext.Value `json:"listens"`
		} `json:"payload"`
	}
	if err := jsonv2.Unmarshal(body, &env); err != nil || env.Payload == nil || env.Payload.Listens == nil {
		return nil, fmt.Errorf("lbclient: listens: the body is not a page of listens: %w", ErrUpstream)
	}
	out := make([]json.RawMessage, len(*env.Payload.Listens))
	for i, l := range *env.Payload.Listens {
		out[i] = json.RawMessage(l)
	}
	return out, nil
}

// get sends GET /1/user/{user}/{endpoint}?q and returns the body of a 200.
func (c *Client) get(ctx context.Context, user, endpoint string, q url.Values) ([]byte, error) {
	u := *c.base
	u.Path = "/1/user/" + user + "/" + endpoint
	u.RawPath = "/1/user/" + url.PathEscape(user) + "/" + endpoint
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("request: %w", ErrUpstream) // never reached: the URL is built from parts
	}
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, unwrapURL(err))
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrUserNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("status %d: %w", resp.StatusCode, ErrUpstream)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: reading the body: %w", ErrUnreachable, unwrapURL(err))
	}
	if len(body) > MaxBodyBytes {
		return nil, fmt.Errorf("the body is over %d bytes: %w", MaxBodyBytes, ErrUpstream)
	}
	return body, nil
}

// unwrapURL drops a url.Error's text, which quotes the URL and with it the username.
func unwrapURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
