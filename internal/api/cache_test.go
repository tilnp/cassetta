package api_test

import (
	"net/http"
	"testing"
)

func TestSPACacheHeaders(t *testing.T) {
	h := spaHandler(t)
	const immutable = "public, max-age=31536000, immutable"
	for path, want := range map[string]string{
		"/":                        "no-cache",
		"/index.html":              "no-cache",
		"/deep/link":               "no-cache",
		"/assets/index-abc123.js":  immutable,
		"/assets/index-def456.css": immutable,
		"/favicon.svg":             "no-cache", // not content-hashed
		"/assets/missing.js":       "no-store", // a problem
	} {
		rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
		if got := rec.Header().Get("Cache-Control"); got != want {
			t.Errorf("GET %s Cache-Control = %q, want %q", path, got, want)
		}
	}
}
