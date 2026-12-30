package lbclient_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/outbound"
)

func limited(resetIn string) lbfake.Response {
	h := http.Header{}
	if resetIn != "" {
		h.Set("X-RateLimit-Reset-In", resetIn)
	}
	return lbfake.Response{Status: http.StatusTooManyRequests, Header: h}
}

// paced removes the pacing waits (1 s after each request) from waits: the retry waits are what is left.
func paced(waits []time.Duration) []time.Duration {
	var out []time.Duration
	for _, w := range waits {
		if w != lbclient.MinInterval {
			out = append(out, w)
		}
	}
	return out
}

// ADR-0017: a 429 waits X-RateLimit-Reset-In, then the request is sent again.
func TestA429WaitsForTheResetAndRetries(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob")
	fake.Enqueue(limited("5"))
	clk := newClock()
	if _, err := serve(t, fake, clk, 0).Listens(t.Context(), "rob", 0); err != nil {
		t.Fatal(err)
	}
	if got := clk.Waits(); !reflect.DeepEqual(got, []time.Duration{5 * time.Second}) {
		t.Fatalf("waits %v, want 5s", got)
	}
	if n := len(fake.Requests()); n != 2 {
		t.Fatalf("%d requests, want 2", n)
	}
}

// A 429 without a usable Reset-In backs off like a failure; a 5xx and a network error back off 2, 4, 8 s.
func TestFailuresBackOff(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob")
	fake.Enqueue(limited(""), lbfake.Response{Status: 502}, limited("soon"), lbfake.Response{Status: 503})
	clk := newClock()
	if _, err := serve(t, fake, clk, 0).Listens(t.Context(), "rob", 0); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	if got := clk.Waits(); !reflect.DeepEqual(got, want) {
		t.Fatalf("waits %v, want %v", got, want)
	}
}

// The retries are bounded: after MaxAttempts the request gives up with the last failure's class.
func TestRetriesGiveUpAfterTheBound(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply lbfake.Response
		want  error
		waits []time.Duration
	}{
		{"429", limited("3"), lbclient.ErrRateLimited, []time.Duration{3 * time.Second, 3 * time.Second, 3 * time.Second, 3 * time.Second}},
		{"500", lbfake.Response{Status: 500}, lbclient.ErrUpstream, []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}},
		{"403", lbfake.Response{Status: 403}, lbclient.ErrUpstream, []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}},
		{"204", lbfake.Response{Status: 204}, lbclient.ErrUpstream, []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := lbfake.New()
			fake.AddUser("rob")
			for range lbclient.MaxAttempts + 1 {
				fake.Enqueue(tc.reply)
			}
			clk := newClock()
			_, err := serve(t, fake, clk, 0).Listens(t.Context(), "rob", 0)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if n := len(fake.Requests()); n != lbclient.MaxAttempts {
				t.Fatalf("%d requests, want %d", n, lbclient.MaxAttempts)
			}
			if got := paced(clk.Waits()); !reflect.DeepEqual(got, tc.waits) {
				t.Fatalf("waits %v, want %v", got, tc.waits)
			}
		})
	}
}

func TestUnreachableGivesUpAfterTheBound(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	clk := newClock()
	c, err := lbclient.New(lbclient.Options{HTTP: &http.Client{}, BaseURL: base, Now: clk.Now, Sleep: clk.Sleep})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listens(t.Context(), "rob", 0); !errors.Is(err, lbclient.ErrUnreachable) {
		t.Fatalf("err = %v", err)
	}
	if got := len(clk.Waits()); got != lbclient.MaxAttempts-1 {
		t.Fatalf("%d waits, want %d", got, lbclient.MaxAttempts-1)
	}
}

// A 404 is final: LB doesn't know the user, and won't in a moment.
func TestA404IsNotRetried(t *testing.T) {
	fake := lbfake.New()
	if _, err := serve(t, fake, newClock(), 0).Listens(t.Context(), "nobody", 0); !errors.Is(err, lbclient.ErrUserNotFound) {
		t.Fatalf("404: %v", err)
	}
	if n := len(fake.Requests()); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
}

// A context that ends during a wait ends the request with its error; nothing more is sent.
func TestACanceledWaitEndsTheRequest(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob")
	fake.Enqueue(limited("30"))
	srv := httptest.NewServer(fake)
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	c, err := lbclient.New(lbclient.Options{
		HTTP: srv.Client(), BaseURL: srv.URL,
		Sleep: func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listens(ctx, "rob", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if n := len(fake.Requests()); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
}

// A retried request's debug line says why without the error's text: a transport error can quote what the server
// sent (here a malformed status line), and that never reaches a log (ADR-0017, ADR-0020).
func TestARetryLogsNoUpstreamText(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Write([]byte("HTTP/1.1 upstream-secret OK\r\n\r\n"))
			_ = conn.Close()
		}
	}()
	var logs bytes.Buffer
	clk := newClock()
	c, err := lbclient.New(lbclient.Options{
		HTTP: &http.Client{}, BaseURL: "http://" + ln.Addr().String(), Now: clk.Now, Sleep: clk.Sleep,
		Logger: slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listens(t.Context(), "rob", 0); !errors.Is(err, lbclient.ErrUnreachable) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(logs.String(), "ListenBrainz request retried") || strings.Contains(logs.String(), "upstream-secret") {
		t.Fatalf("log: %s", logs.String())
	}
}

// A redirect the outbound client refuses (off the allowlist) is final, never retried: the policy won't change in
// the next attempt. It is upstream, LB answering what it shouldn't.
func TestARefusedRedirectIsUpstreamAndFinal(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "https://elsewhere.example/1/user/rob/listens", http.StatusFound)
	}))
	defer srv.Close()
	clk := newClock()
	c, err := lbclient.New(lbclient.Options{
		HTTP:    outbound.NewClient(outbound.Policy{Hosts: []string{"127.0.0.1"}, AllowLoopback: true}),
		BaseURL: srv.URL, Now: clk.Now, Sleep: clk.Sleep,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listens(t.Context(), "rob", 0); !errors.Is(err, lbclient.ErrUpstream) || errors.Is(err, lbclient.ErrUnreachable) {
		t.Fatalf("err = %v, want upstream", err)
	}
	if n := hits.Load(); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
}
