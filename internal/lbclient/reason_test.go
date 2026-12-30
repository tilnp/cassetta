package lbclient_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/outbound"
)

const (
	secretUser = "secret-user"
	secretText = "secret-answer"
)

// failWith walks secretUser's listens from h's answers, or reads the count, and returns the log, debug lines included, and the
// error. client sends the requests.
func failWith(t *testing.T, client *http.Client, h http.Handler, count bool) (string, error) {
	t.Helper()
	srv := httptest.NewServer(h)
	defer srv.Close()
	var log bytes.Buffer
	clk := newClock()
	c, err := lbclient.New(lbclient.Options{
		HTTP: client, BaseURL: srv.URL, Now: clk.Now, Sleep: clk.Sleep,
		Logger: slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	if count {
		_, err = c.ListenCount(t.Context(), secretUser)
	} else {
		err = c.Walk(t.Context(), secretUser, lbclient.Window{Before: 200}, func([]lbclient.Listen) error { return nil })
	}
	return log.String(), err
}

// answer is a handler that always sends status and body, with a header that must not be logged either.
func answer(code int, contentType, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("X-Secret", secretText)
		w.Header().Set("Set-Cookie", secretText+"=1")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

// ADR-0017, amendment of 2026-12-30: every upstream failure has a reason in our own words, and a retry is logged with the
// same one. Neither the error nor the log has anything of the answer, its headers, the URL or the username (ADR-0020).
func TestEveryUpstreamFailureHasAReason(t *testing.T) {
	const json, html = "application/json", "text/html; charset=utf-8"
	page := func(listens string) string { return `{"payload":{"listens":[` + listens + `]}}` }
	redirect := func(to string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusFound) }
	}
	for _, tc := range []struct {
		name    string
		h       http.Handler
		count   bool // the listen-count instead of a walk
		inside  bool // the server's address is refused, as loopback is in a release build
		reason  string
		retried bool
	}{
		{name: "an HTML page", h: answer(200, html, lbfake.HTMLPage(secretText).Body), reason: "html instead of json", retried: true},
		{name: "an HTML page for the count", h: answer(200, html, lbfake.HTMLPage(secretText).Body), count: true, reason: "html instead of json", retried: true},
		{name: "an HTML page called JSON", h: answer(200, json, "\n <html>"+secretText), reason: "html instead of json", retried: true},
		{name: "another page called HTML", h: answer(200, html, secretText), reason: "html instead of json", retried: true},
		{name: "JSON of something else", h: answer(200, json, `{"payload":"`+secretText+`"}`), reason: "not a page of listens", retried: true},
		{name: "no count", h: answer(200, json, `{"payload":{"count":"`+secretText+`"}}`), count: true, reason: "not a count", retried: true},
		{name: "403", h: answer(403, html, secretText), reason: "status 403", retried: true},
		{name: "502", h: answer(502, html, secretText), reason: "status 502", retried: true},
		{name: "too large", h: answer(200, json, page(`"`+secretText+strings.Repeat("x", lbclient.MaxBodyBytes)+`"`)), reason: "body too large"},
		{name: "a redirect elsewhere", h: redirect("https://" + secretText + ".example/"), reason: "redirect not allowed"},
		{name: "redirects without end", h: redirect("/" + secretText), reason: "too many redirects"},
		{name: "an address inside", h: http.NotFoundHandler(), inside: true, reason: "address not public"},
		{name: "a listen past max_ts", h: answer(200, json, page(string(lbfake.Listen(500, secretText, secretText, "T")))), reason: "listen past max_ts"},
		{name: "no time", h: answer(200, json, page(`{"recording_msid":"`+secretText+`"}`)), reason: "page without a time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := outbound.NewClient(outbound.Policy{Hosts: []string{"127.0.0.1"}, AllowLoopback: true})
			if tc.inside {
				client = &http.Client{Transport: &http.Transport{DialContext: outbound.Dialer(false).DialContext}}
			}
			log, err := failWith(t, client, tc.h, tc.count)
			if !errors.Is(err, lbclient.ErrUpstream) {
				t.Fatalf("err = %v, want ErrUpstream", err)
			}
			if got := lbclient.Reason(err); got != tc.reason {
				t.Fatalf("reason %q, want %q", got, tc.reason)
			}
			if logged := strings.Contains(log, `"reason":"`+tc.reason+`"`); logged != tc.retried {
				t.Fatalf("a retry logged with the reason: %v, want %v: %s", logged, tc.retried, log)
			}
			if strings.Contains(err.Error()+log, "secret") || strings.Contains(err.Error()+log, "127.0.0.1") {
				t.Fatalf("the error or the log quotes the answer or the request: %v\n%s", err, log)
			}
		})
	}
}

// The other classes speak for themselves; what isn't the client's own error has no reason.
func TestReasonOfOtherErrors(t *testing.T) {
	for want, err := range map[string]error{
		"unreachable": lbclient.ErrUnreachable, "": errors.New(secretText),
	} {
		if got := lbclient.Reason(err); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
	if got := lbclient.Reason(nil); got != "" {
		t.Errorf("nil: %q", got)
	}
}
