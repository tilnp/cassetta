package lbclient_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
)

func TestListenCount(t *testing.T) {
	fake := lbfake.New()
	fake.Add("rob", lbfake.Listen(1, "a", "A", "T"), lbfake.Listen(2, "b", "A", "T"))
	c := serve(t, fake, newClock(), 0)
	n, err := c.ListenCount(t.Context(), "rob")
	if err != nil || n != 2 {
		t.Fatalf("ListenCount = %d, %v; want 2", n, err)
	}
	if p := fake.Requests()[0].Path; p != "/1/user/rob/listen-count" {
		t.Fatalf("path %q", p)
	}
	if _, err := c.ListenCount(t.Context(), "nobody"); !errors.Is(err, lbclient.ErrUserNotFound) {
		t.Fatalf("unknown user: %v", err)
	}
}

func TestListenCountRefusesABadBody(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"payload":{}}`, `{"payload":{"count":"3"}}`, `{"payload":{"count":-1}}`, `{"payload":{"count":1.5}}`,
		`{"payload":{"count":null}}`, `not json`,
	} {
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
		if _, err := serve(t, h, newClock(), 0).ListenCount(t.Context(), "rob"); !errors.Is(err, lbclient.ErrUpstream) {
			t.Errorf("%s: %v, want ErrUpstream", body, err)
		}
	}
}
