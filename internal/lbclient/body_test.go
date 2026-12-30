package lbclient_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
)

func seconds(n ...int) []time.Duration {
	out := make([]time.Duration, len(n))
	for i, s := range n {
		out[i] = time.Duration(s) * time.Second
	}
	return out
}

func repeat(n int, r lbfake.Response) []lbfake.Response {
	out := make([]lbfake.Response, n)
	for i := range out {
		out[i] = r
	}
	return out
}

func status(code int) lbfake.Response { return lbfake.Response{Status: code} }

// ADR-0017, amendment of 2026-12-30: LB sends an HTML page with status 200 now and then. The request is sent again, and
// a good answer after it is the answer, for a page of listens and for the count.
func TestAnHTMLPageIsRetried(t *testing.T) {
	for name, get := range requests {
		t.Run(name, func(t *testing.T) {
			fake := fakeWith(100, 200)
			fake.Enqueue(repeat(3, lbfake.HTMLPage(""))...)
			clk := newClock()
			n, err := get(t.Context(), serve(t, fake, clk, 0))
			if err != nil || n != 2 {
				t.Fatalf("%d, %v, want 2 listens", n, err)
			}
			if got := clk.Waits(); !reflect.DeepEqual(got, seconds(2, 4, 8)) {
				t.Fatalf("waits %v, want 2, 4, 8 s", got)
			}
			if n := len(fake.Requests()); n != 4 {
				t.Fatalf("%d requests, want 4", n)
			}
		})
	}
}

// requests are the client's two requests, for rob: how many listens the answer names.
var requests = map[string]func(context.Context, *lbclient.Client) (int, error){
	"listens": func(ctx context.Context, c *lbclient.Client) (int, error) {
		page, err := c.Listens(ctx, "rob", 0)
		return len(page), err
	},
	"listen-count": func(ctx context.Context, c *lbclient.Client) (int, error) {
		n, err := c.ListenCount(ctx, "rob")
		return int(n), err
	},
}

// A body that isn't what was asked for is retried up to MaxTotalAttempts, whatever is wrong with it: then the request fails.
func TestAWrongBodyGivesUpAfterTenAttempts(t *testing.T) {
	for name, get := range requests {
		for kind, answer := range map[string]lbfake.Response{
			"HTML": lbfake.HTMLPage(""), "JSON of something else": {Status: 200, Body: `{"payload":{}}`}, "empty": {Status: 200},
		} {
			t.Run(name+", "+kind, func(t *testing.T) {
				fake := fakeWith(100)
				fake.Enqueue(repeat(lbclient.MaxTotalAttempts+1, answer)...)
				clk := newClock()
				if _, err := get(t.Context(), serve(t, fake, clk, 0)); !errors.Is(err, lbclient.ErrUpstream) {
					t.Fatalf("err = %v, want ErrUpstream", err)
				}
				if got := clk.Waits(); !reflect.DeepEqual(got, seconds(2, 4, 8, 16, 30, 30, 30, 30, 30)) {
					t.Fatalf("waits %v", got)
				}
				if n := len(fake.Requests()); n != 10 {
					t.Fatalf("%d requests, want 10", n)
				}
			})
		}
	}
}

// Kinds that mix within one request: it ends at the fifth failure that is no wrong body or at the tenth in all, with the last
// one's class. The waits go by the number of failures, a 429's by its reset.
func TestMixedFailures(t *testing.T) {
	html := lbfake.HTMLPage("")
	for _, tc := range []struct {
		name    string
		answers []lbfake.Response
		want    error // nil: the good answer after them
		waits   []time.Duration
	}{
		{
			"four others and five bodies, then good",
			[]lbfake.Response{status(403), html, status(502), html, limited("7"), html, html, status(500), html},
			nil,
			seconds(2, 4, 8, 16, 7, 30, 30, 30, 30),
		},
		{
			"the fifth other ends it", append(repeat(3, html), repeat(5, status(503))...), lbclient.ErrUpstream,
			seconds(2, 4, 8, 16, 30, 30, 30),
		},
		{
			"the fifth other is a 429", append([]lbfake.Response{html}, append(repeat(4, status(403)), limited("7"))...),
			lbclient.ErrRateLimited, seconds(2, 4, 8, 16, 30),
		},
		{
			"the tenth failure ends it, a body", append(repeat(4, limited("7")), repeat(6, html)...), lbclient.ErrUpstream,
			seconds(7, 7, 7, 7, 30, 30, 30, 30, 30),
		},
		{
			"the tenth failure ends it, a 429", append(repeat(9, html), limited("7")), lbclient.ErrRateLimited,
			seconds(2, 4, 8, 16, 30, 30, 30, 30, 30),
		},
		{"a 404 ends it at once", []lbfake.Response{html, status(404)}, lbclient.ErrUserNotFound, seconds(2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := fakeWith(100)
			fake.Enqueue(tc.answers...)
			clk := newClock()
			_, err := serve(t, fake, clk, 0).Listens(t.Context(), "rob", 0)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if got := clk.Waits(); !reflect.DeepEqual(got, tc.waits) {
				t.Fatalf("waits %v, want %v", got, tc.waits)
			}
			want := len(tc.answers)
			if tc.want == nil {
				want++
			}
			if n := len(fake.Requests()); n != want {
				t.Fatalf("%d requests, want %d", n, want)
			}
		})
	}
}

// Each request has its attempts for itself: two pages in a row may each see bad answers.
func TestTheAttemptsAreCountedPerRequest(t *testing.T) {
	fake := fakeWith(100)
	c := serve(t, fake, newClock(), 0)
	for range 2 {
		fake.Enqueue(repeat(9, lbfake.HTMLPage(""))...)
		if _, err := c.Listens(t.Context(), "rob", 0); err != nil {
			t.Fatal(err)
		}
	}
}

// A body over the size limit is final: it is no passing page, and each attempt would read 16 MiB of it.
func TestABodyTooLargeIsFinal(t *testing.T) {
	var hits atomic.Int64
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("<html>" + strings.Repeat("x", lbclient.MaxBodyBytes)))
	})
	if _, err := serve(t, h, newClock(), 0).Listens(t.Context(), "rob", 0); !errors.Is(err, lbclient.ErrUpstream) {
		t.Fatalf("err = %v", err)
	}
	if n := hits.Load(); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
}

// What the walk itself finds wrong with a page is final (ADR-0017): each page came as it was asked for.
func TestTheWalksOwnErrorsAreFinal(t *testing.T) {
	for name, listens := range map[string]string{
		"a listen past max_ts": string(lbfake.Listen(500, "a", "A", "T")),
		"no time":              `{"recording_msid":"a"}`,
	} {
		t.Run(name, func(t *testing.T) {
			fake := lbfake.New()
			fake.Enqueue(lbfake.Response{Status: 200, Body: `{"payload":{"listens":[` + listens + `]}}`})
			err := serve(t, fake, newClock(), 0).Walk(t.Context(), "rob", lbclient.Window{Before: 200},
				func([]lbclient.Listen) error { return nil })
			if !errors.Is(err, lbclient.ErrUpstream) {
				t.Fatalf("err = %v, want ErrUpstream", err)
			}
			if n := len(fake.Requests()); n != 1 {
				t.Fatalf("%d requests, want 1", n)
			}
		})
	}
}

// A context that ends during the wait after an HTML page ends the request at once, with its error: nothing more is sent.
func TestACanceledWaitAfterAnHTMLPage(t *testing.T) {
	fake := fakeWith(100)
	fake.Enqueue(repeat(2, lbfake.HTMLPage(""))...)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	var waits []time.Duration
	clk := newClock()
	c, err := lbclient.New(lbclient.Options{
		HTTP: srv.Client(), BaseURL: srv.URL, Now: clk.Now,
		Sleep: func(ctx context.Context, d time.Duration) error {
			if waits = append(waits, d); len(waits) == 2 {
				cancel()
				return ctx.Err()
			}
			return clk.Sleep(ctx, d)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listens(ctx, "rob", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if n := len(fake.Requests()); n != 2 || !reflect.DeepEqual(waits, seconds(2, 4)) {
		t.Fatalf("%d requests, waits %v", n, waits)
	}
}

// A retry is the same honest request (ADR-0017): our User-Agent, no cookie, though the page sets one.
func TestARetryNeverPassesForABrowser(t *testing.T) {
	page := lbfake.HTMLPage("")
	var got []http.Header
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Clone())
		if len(got) < 3 {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Set-Cookie", "verified=1; Path=/")
			_, _ = w.Write([]byte(page.Body))
			return
		}
		_, _ = w.Write([]byte(`{"payload":{"count":0,"listens":[]}}`))
	})
	if _, err := serve(t, h, newClock(), 0).Listens(t.Context(), "rob", 0); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("%d requests, want 3", len(got))
	}
	for i, h := range got {
		if h.Get("User-Agent") != "cassetta/test" || h.Get("Cookie") != "" || !reflect.DeepEqual(h, got[0]) {
			t.Errorf("request %d: %v", i+1, h)
		}
	}
}
