package lbclient_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
)

// clock is a fake clock: Sleep advances it and records each wait.
type clock struct {
	mu    sync.Mutex
	t     time.Time
	waits []time.Duration
}

func newClock() *clock { return &clock{t: time.Unix(1_700_000_000, 0)} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if d > 0 {
		c.waits = append(c.waits, d)
		c.t = c.t.Add(d)
	}
	return nil
}

func (c *clock) Waits() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.waits...)
}

// serve starts the fake (or any handler) and a client for it on the fake clock.
func serve(t *testing.T, h http.Handler, clk *clock, pageSize int) *lbclient.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := lbclient.New(lbclient.Options{
		HTTP: srv.Client(), BaseURL: srv.URL, UserAgent: "cassetta/test", PageSize: pageSize,
		Now: clk.Now, Sleep: clk.Sleep,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func msids(t *testing.T, page []json.RawMessage) []string {
	t.Helper()
	out := make([]string, len(page))
	for i, l := range page {
		r, err := listen.DecodeLB(l)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = r.RecordingMSID
	}
	return out
}

// One page by max_ts and count, newest first; never min_ts (ADR-0017).
func TestListensFetchesOnePageByMaxTS(t *testing.T) {
	fake := lbfake.New()
	fake.Add("rob", lbfake.Listen(100, "a", "A", "T"), lbfake.Listen(200, "b", "A", "T"), lbfake.Listen(300, "c", "A", "T"))
	c := serve(t, fake, newClock(), 2)
	page, err := c.Listens(t.Context(), "rob", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(msids(t, page), ","); got != "c,b" {
		t.Fatalf("first page %s, want c,b", got)
	}
	page, err = c.Listens(t.Context(), "rob", 200)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(msids(t, page), ","); got != "a" {
		t.Fatalf("max_ts=200: %s, want a", got)
	}
	reqs := fake.Requests()
	if q := reqs[0].Query; q.Has("max_ts") || q.Get("count") != "2" || q.Has("min_ts") {
		t.Fatalf("first request %v", q)
	}
	if q := reqs[1].Query; q.Get("max_ts") != "200" || q.Get("count") != "2" || q.Has("min_ts") {
		t.Fatalf("second request %v", q)
	}
}

// The username is one escaped path segment: "/", "?", "#" and "%" stay in it.
func TestListensEscapesTheUsername(t *testing.T) {
	const user = "a/b?c#d%e f"
	fake := lbfake.New()
	fake.Add(user, lbfake.Listen(100, "a", "A", "T"))
	c := serve(t, fake, newClock(), 0)
	page, err := c.Listens(t.Context(), user, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 {
		t.Fatalf("%d listens", len(page))
	}
	if p := fake.Requests()[0].Path; p != "/1/user/"+user+"/listens" {
		t.Fatalf("path %q", p)
	}
}

func TestListensSendsTheUserAgent(t *testing.T) {
	var ua string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{"payload":{"count":0,"listens":[]}}`))
	})
	if _, err := serve(t, h, newClock(), 0).Listens(t.Context(), "rob", 0); err != nil {
		t.Fatal(err)
	}
	if ua != "cassetta/test" {
		t.Fatalf("User-Agent %q", ua)
	}
}

// Errors are classes, never LB's text: a 404 is the user not found; another status or a body that isn't LB's
// envelope is ErrUpstream; a body over the cap is refused without reading it all.
func TestListensErrors(t *testing.T) {
	big := `{"payload":{"listens":["` + strings.Repeat("x", lbclient.MaxBodyBytes) + `"]}}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"unknown user", 404, `{"code":404,"error":"Cannot find user: secret-name"}`, lbclient.ErrUserNotFound},
		{"bad request", 400, `{"code":400,"error":"secret-name"}`, lbclient.ErrUpstream},
		{"not JSON", 200, `<html>secret-name</html>`, lbclient.ErrUpstream},
		{"no payload", 200, `{"listens":[]}`, lbclient.ErrUpstream},
		{"no listens", 200, `{"payload":{"count":0}}`, lbclient.ErrUpstream},
		{"listens not a list", 200, `{"payload":{"listens":{}}}`, lbclient.ErrUpstream},
		{"duplicate member", 200, `{"payload":{"listens":[]},"payload":{"listens":[]}}`, lbclient.ErrUpstream},
		{"invalid UTF-8", 200, "{\"payload\":{\"listens\":[\"\xff\"]}}", lbclient.ErrUpstream},
		{"trailing data", 200, `{"payload":{"listens":[]}} {}`, lbclient.ErrUpstream},
		{"too large", 200, big, lbclient.ErrUpstream},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			_, err := serve(t, h, newClock(), 0).Listens(t.Context(), "rob", 0)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if strings.Contains(err.Error(), "secret-name") {
				t.Fatalf("the error quotes LB's answer: %v", err)
			}
		})
	}
}

// A server that can't be reached is ErrUnreachable, and the error names no URL (it carries the username).
func TestListensUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	clk := newClock()
	c, err := lbclient.New(lbclient.Options{HTTP: &http.Client{}, BaseURL: base, Now: clk.Now, Sleep: clk.Sleep})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Listens(t.Context(), "secret-name", 0)
	if !errors.Is(err, lbclient.ErrUnreachable) {
		t.Fatalf("err = %v, want ErrUnreachable", err)
	}
	if strings.Contains(err.Error(), "secret-name") {
		t.Fatalf("the error names the URL: %v", err)
	}
}

// A canceled context is the context's error, not a class.
func TestListensCanceled(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := serve(t, fake, newClock(), 0).Listens(ctx, "rob", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
