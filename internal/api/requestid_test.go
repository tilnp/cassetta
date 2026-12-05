package api_test

import (
	"net/http"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

func TestRequestIDOnEveryResponse(t *testing.T) {
	var seenInHandler string
	h := api.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenInHandler = api.RequestIDFrom(r.Context())
		switch r.URL.Path {
		case "/bad":
			http.Error(w, "bad", http.StatusBadRequest)
		default:
			http.NotFound(w, r)
		}
	}))
	ids := map[string]bool{}
	for _, path := range []string{"/nope", "/bad", "/nope"} {
		rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
		id := rec.Header().Get("X-Request-Id")
		if len(id) < 20 {
			t.Fatalf("%s: X-Request-Id = %q, want a random id", path, id)
		}
		if id != seenInHandler {
			t.Fatalf("%s: header %q differs from the context's %q", path, id, seenInHandler)
		}
		if ids[id] {
			t.Fatalf("request id %q reused", id)
		}
		ids[id] = true
	}
}

func TestRequestIDIgnoresIncomingHeader(t *testing.T) {
	h := api.RequestID(http.NotFoundHandler())
	req := newReq(t, http.MethodGet, "/", nil)
	req.Header.Set("X-Request-Id", "attacker-chosen")
	rec := serve(t, h, req)
	if got := rec.Header().Get("X-Request-Id"); got == "attacker-chosen" || got == "" {
		t.Fatalf("X-Request-Id = %q, want a fresh id", got)
	}
}

func TestRequestIDFromEmptyContext(t *testing.T) {
	if got := api.RequestIDFrom(t.Context()); got != "" {
		t.Fatalf("RequestIDFrom = %q, want empty", got)
	}
}

func TestHandlerSetsRequestID(t *testing.T) {
	h := api.NewHandler(api.Options{})
	rec := serve(t, h, newReq(t, http.MethodGet, "/nope", nil))
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("NewHandler response has no X-Request-Id")
	}
}
