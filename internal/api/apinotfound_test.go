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

// An unclean path is redirected to its clean form by the ServeMux, which then answers it as above.
func TestUncleanAPIPathRedirectsToTheCleanPath(t *testing.T) {
	rec := serve(t, spaHandler(t), newReq(t, http.MethodGet, "/api/../api/x", nil))
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "/api/x" {
		t.Fatalf("got %d Location %q, want 307 to /api/x", rec.Code, rec.Header().Get("Location"))
	}
}
