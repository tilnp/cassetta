//go:build !e2e

package api_test

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

// The default build always sends Cross-Origin-Opener-Policy (ADR-0020), whatever the variable says that switches it off in an
// e2e build (ADR-0023): on pages, API answers, covers' addresses, errors and panics.
func TestDefaultBuildAlwaysSendsTheOpenerPolicy(t *testing.T) {
	t.Setenv("CASSETTA_E2E_NO_COOP", "true")
	check := func(t *testing.T, h http.Handler, method, path string) {
		t.Helper()
		got := serve(t, h, newReq(t, method, path, nil)).Header().Values("Cross-Origin-Opener-Policy")
		if len(got) != 1 || got[0] != "same-origin" {
			t.Errorf("%s %s: Cross-Origin-Opener-Policy = %q, want one same-origin", method, path, got)
		}
	}
	for _, secure := range []bool{true, false} {
		h := api.NewHandler(api.Options{SecureCookies: secure, SPA: spaFS()})
		check(t, h, http.MethodGet, "/")
		check(t, h, http.MethodGet, "/livez")
		check(t, h, http.MethodGet, "/api/art/track/1")
		for _, rc := range allRoutes {
			check(t, h, rc.method, rc.path)
		}
	}
	var buf bytes.Buffer
	panics := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") })
	check(t, api.SecurityHeaders(true)(api.Recover(api.NewErrorWriter(testLogger(&buf)))(panics)), http.MethodGet, "/")
}
