package caaclient_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
	"github.com/tilnp/cassetta/internal/outbound"
)

const release = "aaaaaaaa-0000-4000-8000-000000000001"

var now = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

// client returns a client for an archive that h plays, with the outbound client's rules.
func client(t *testing.T, h http.Handler) *caaclient.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return at(t, srv.URL, 5*time.Second)
}

func at(t *testing.T, base string, timeout time.Duration) *caaclient.Client {
	t.Helper()
	c, err := caaclient.New(caaclient.Options{
		HTTP: outbound.NewClient(outbound.Policy{
			Hosts: []string{"127.0.0.1"}, AllowLoopback: true, Timeout: timeout,
		}),
		BaseURL: base, UserAgent: "cassetta/test", Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestFrontFollowsTheArchivesRedirects(t *testing.T) {
	fake := caafake.New()
	fake.AddCover(release)
	c := client(t, fake)
	for _, size := range []caaclient.Size{caaclient.Small, caaclient.Large} {
		got, err := c.Front(t.Context(), release, size)
		if err != nil {
			t.Fatalf("%d: %v", size, err)
		}
		if !bytes.Equal(got, caafake.Picture(release, int(size))) {
			t.Fatalf("%d: %d bytes, not the archive's picture", size, len(got))
		}
	}
	first := fake.Requests()[0]
	if first.Path != "/release/"+release+"/front-250" || first.UserAgent != "cassetta/test" {
		t.Fatalf("the first request: %+v", first)
	}
}

// Nothing but an MBID and one of the two sizes gets into the address.
func TestFrontRefusesABadRequestWithoutSendingIt(t *testing.T) {
	fake := caafake.New()
	fake.CoverEverything()
	c := client(t, fake)
	for _, id := range []string{"", "x", "../../etc/passwd", release + "/..", strings.ReplaceAll(release, "a", "A")} {
		if _, err := c.Front(t.Context(), id, caaclient.Small); !errors.Is(err, caaclient.ErrBadRequest) {
			t.Errorf("Front(%q): %v, want ErrBadRequest", id, err)
		}
	}
	if _, err := c.Front(t.Context(), release, 1200); !errors.Is(err, caaclient.ErrBadRequest) {
		t.Errorf("size 1200: %v, want ErrBadRequest", err)
	}
	if n := len(fake.Requests()); n != 0 {
		t.Fatalf("%d requests were sent", n)
	}
}

// filled is a cover of n bytes, zeros after the picture's end.
func filled(n int) []byte { return append(caafake.Picture(release, 250), make([]byte, n)...)[:n] }

func TestFrontErrors(t *testing.T) {
	picture := caafake.Picture(release, 250)
	after := func(v string) http.Header { return http.Header{"Retry-After": {v}} }
	for name, tc := range map[string]struct {
		answer caafake.Response
		want   error
		wait   time.Duration // of a BusyError
	}{
		"none": {answer: caafake.Response{Status: 404}, want: caaclient.ErrNoCover},
		// The archive knows a cover, its storage has none now: that isn't the archive's "no cover", which is remembered.
		"none at the storage":  {answer: caafake.Response{Status: 307, Header: http.Header{"Location": {"/elsewhere"}}}, want: caaclient.ErrUpstream},
		"429":                  {answer: caafake.Response{Status: 429}, want: caaclient.ErrBusy},
		"429 with seconds":     {answer: caafake.Response{Status: 429, Header: after("120")}, want: caaclient.ErrBusy, wait: 2 * time.Minute},
		"503 with a date":      {answer: caafake.Response{Status: 503, Header: after(now.Add(90 * time.Second).Format(http.TimeFormat))}, want: caaclient.ErrBusy, wait: 90 * time.Second},
		"503 with a past date": {answer: caafake.Response{Status: 503, Header: after(now.Add(-time.Hour).Format(http.TimeFormat))}, want: caaclient.ErrBusy},
		"503 with nonsense":    {answer: caafake.Response{Status: 503, Header: after("soon")}, want: caaclient.ErrBusy},
		"429 below zero":       {answer: caafake.Response{Status: 429, Header: after("-5")}, want: caaclient.ErrBusy},
		"429 for ever":         {answer: caafake.Response{Status: 429, Header: after("99999999999999999")}, want: caaclient.ErrBusy, wait: caaclient.MaxRetryAfter},
		"429 past int64":       {answer: caafake.Response{Status: 429, Header: after("99999999999999999999")}, want: caaclient.ErrBusy, wait: caaclient.MaxRetryAfter},
		"429 below int64":      {answer: caafake.Response{Status: 429, Header: after("-99999999999999999999")}, want: caaclient.ErrBusy},
		"500":                  {answer: caafake.Response{Status: 500}, want: caaclient.ErrUpstream},
		"403":                  {answer: caafake.Response{Status: 403}, want: caaclient.ErrUpstream},
		"206":                  {answer: caafake.Response{Status: 206, Body: picture}, want: caaclient.ErrUpstream},
		"too large":            {answer: caafake.Response{Status: 200, Body: filled(caaclient.MaxBytes + 1)}, want: caaclient.ErrUpstream},
		"cut off":              {answer: caafake.Response{Status: 200, Body: picture, CutOff: true}, want: caaclient.ErrUnreachable},
		"redirect elsewhere":   {answer: caafake.Response{Status: 307, Header: http.Header{"Location": {"http://localhost/" + release}}}, want: caaclient.ErrUpstream},
		"redirect to nonsense": {answer: caafake.Response{Status: 307, Header: http.Header{"Location": {"http://[" + release}}}, want: caaclient.ErrUnreachable},
	} {
		t.Run(name, func(t *testing.T) {
			fake := caafake.New()
			fake.Enqueue(tc.answer)
			got, err := client(t, fake).Front(t.Context(), release, caaclient.Small)
			if !errors.Is(err, tc.want) || got != nil {
				t.Fatalf("%d bytes, %v; want %v", len(got), err, tc.want)
			}
			var busy *caaclient.BusyError
			if errors.As(err, &busy) != errors.Is(tc.want, caaclient.ErrBusy) || busy != nil && busy.RetryAfter != tc.wait {
				t.Fatalf("%#v, want a wait of %v", err, tc.wait)
			}
			quotesNothing(t, err)
			if n := fake.Fronts(); n != 1 {
				t.Fatalf("%d requests: a failure isn't tried again here", n)
			}
		})
	}
}

// quotesNothing checks that an error names neither the release nor an address (ADR-0020).
func quotesNothing(t *testing.T, err error) {
	t.Helper()
	for _, s := range []string{release, "127.0.0.1", "localhost", "/release", "http://", "https://"} {
		if strings.Contains(err.Error(), s) {
			t.Fatalf("the error quotes %q: %v", s, err)
		}
	}
}

// A body of exactly the limit is still read.
func TestFrontReadsUpToTheLimit(t *testing.T) {
	fake := caafake.New()
	fake.Enqueue(caafake.Response{Status: 200, Body: filled(caaclient.MaxBytes)})
	if got, err := client(t, fake).Front(t.Context(), release, caaclient.Small); err != nil || len(got) != caaclient.MaxBytes {
		t.Fatalf("%d bytes, %v", len(got), err)
	}
}

func TestFrontWithoutAnArchive(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	_, err = at(t, "http://"+addr, 5*time.Second).Front(t.Context(), release, caaclient.Small)
	if !errors.Is(err, caaclient.ErrUnreachable) {
		t.Fatalf("nothing listens: %v, want ErrUnreachable", err)
	}
	quotesNothing(t, err)

	slow := caafake.New()
	slow.AddCover(release)
	defer slow.Hold()()
	srv := httptest.NewServer(slow)
	defer srv.Close()
	_, err = at(t, srv.URL, 50*time.Millisecond).Front(t.Context(), release, caaclient.Small)
	if !errors.Is(err, caaclient.ErrUnreachable) || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("too slow: %v, want ErrUnreachable, a timeout", err)
	}
	quotesNothing(t, err)
}

// The caller's context ends the request, and its error says so: it isn't a failure of the archive.
func TestFrontEndsWithItsContext(t *testing.T) {
	fake := caafake.New()
	fake.AddCover(release)
	defer fake.Hold()()
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(20*time.Millisecond, cancel)
	if _, err := client(t, fake).Front(ctx, release, caaclient.Small); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v, want context.Canceled", err)
	}
}
