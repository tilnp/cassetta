package api_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestUnknownAPIPathIsProblem404NeverTheShell(t *testing.T) {
	h := spaHandler(t)
	methods := []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodOptions,
	}
	for _, path := range []string{"/api", "/api/", "/api/nope", "/api/v1/stats/top-artists"} {
		for _, m := range methods {
			rec := serve(t, h, newReq(t, m, path, nil))
			if rec.Code != 404 {
				t.Errorf("%s %s = %d, want 404", m, path, rec.Code)
				continue
			}
			if strings.Contains(rec.Body.String(), "<html") || strings.Contains(rec.Body.String(), "id=\"root\"") {
				t.Errorf("%s %s served the SPA shell", m, path)
			}
			if m == http.MethodHead {
				if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
					t.Errorf("HEAD %s Content-Type = %q", path, ct)
				}
				continue
			}
			decodeProblem(t, rec.Header(), rec.Body.Bytes())
		}
	}
}

// An unclean path of a spec operation passes the gate as that operation and is then redirected to its clean form by
// the ServeMux; an unclean /api/ path of no operation is 404 at the gate.
func TestUncleanAPIPaths(t *testing.T) {
	rec := serve(t, spaHandler(t), newReq(t, http.MethodGet, "/api/../livez", nil))
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "/livez" {
		t.Fatalf("got %d Location %q, want 307 to /livez", rec.Code, rec.Header().Get("Location"))
	}
	if rec := serve(t, spaHandler(t), newReq(t, http.MethodGet, "/api/../api/x", nil)); rec.Code != 404 {
		t.Fatalf("an unclean path of no operation: %d, want 404", rec.Code)
	}
}
