package lbclient_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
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
		{"duplicate listens", 200, `{"payload":{"listens":[],"listens":[]}}`, lbclient.ErrUpstream},
		{"duplicate member beside the listens", 200, `{"payload":{"count":0,"count":0,"listens":[]}}`, lbclient.ErrUpstream},
		{"invalid UTF-8 beside the listens", 200, "{\"payload\":{\"user_id\":\"\xff\",\"listens\":[]}}", lbclient.ErrUpstream},
		{"lone surrogate beside the listens", 200, `{"payload":{"listens":[],"user_id":"\ud800"}}`, lbclient.ErrUpstream},
		{"listens elsewhere", 200, `{"payload":{"x":{"listens":[]}},"listens":[]}`, lbclient.ErrUpstream},
		{"listens null", 200, `{"payload":{"listens":null}}`, lbclient.ErrUpstream},
		{"payload a list", 200, `{"payload":[{"listens":[]}]}`, lbclient.ErrUpstream},
		{"cut off in a listen", 200, `{"payload":{"listens":[{"a":1`, lbclient.ErrUpstream},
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

// undecodable are listens of second ts, msid "bad", that listen.DecodeLB refuses for their JSON alone. Each holds secret.
func undecodable(ts int64) map[string][]byte {
	listenOf := func(names string) []byte {
		return fmt.Appendf(nil, `{"listened_at":%d,"recording_msid":"bad","track_metadata":{%s,"track_name":"T"}}`, ts, names)
	}
	return map[string][]byte{
		"lone surrogate":   listenOf(`"artist_name":"secret-name\ud800"`),
		"invalid UTF-8":    listenOf("\"artist_name\":\"secret-name\xff\""),
		"duplicate member": listenOf(`"artist_name":"secret-name","artist_name":"B"`),
	}
}

// One undecodable listen doesn't fail its page (ADR-0017, amendment of 2026-12-20): it is returned as sent, for the walk to
// count as malformed, among the others.
func TestListensReturnsAnUndecodableListenAsSent(t *testing.T) {
	for name, bad := range undecodable(200) {
		t.Run(name, func(t *testing.T) {
			first, last := lbfake.Listen(300, "a", "A", "T"), lbfake.Listen(100, "b", "A", "T")
			h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprintf(w, `{"payload": {"count": 3, "listens": [%s, %s , %s], "user_id": "rob"}}`, first, bad, last)
			})
			page, err := serve(t, h, newClock(), 0).Listens(t.Context(), "rob", 0)
			if err != nil {
				t.Fatal(err)
			}
			if want := [][]byte{first, bad, last}; !slices.EqualFunc(page, want, func(a json.RawMessage, b []byte) bool { return bytes.Equal(a, b) }) {
				t.Fatalf("page %q, want %q", page, want)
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
