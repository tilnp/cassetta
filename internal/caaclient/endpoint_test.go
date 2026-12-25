//go:build !e2e

package caaclient_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/outbound"
)

// ADR-0020: the release build's base URL is a constant. With the e2e variable set, it still targets the real host, and
// its HTTP client still refuses loopback: the variable doesn't exist in this build.
func TestDefaultBuildIgnoresTheE2EBaseURL(t *testing.T) {
	var hits atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer fake.Close()
	t.Setenv("CASSETTA_E2E_CAA_BASE_URL", fake.URL)

	c := caaclient.NewDefault("cassetta/test")
	if got := c.BaseURL(); got != "https://coverartarchive.org" {
		t.Fatalf("BaseURL = %q, want the real host", got)
	}
	for _, url := range []string{fake.URL + "/", "https://localhost/", "https://example.org/", "https://evilarchive.org/"} {
		if err := get(t, c, url); !errors.Is(err, outbound.ErrNotAllowed) {
			t.Errorf("GET %s: %v, want ErrNotAllowed", url, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("the fake got %d requests", hits.Load())
	}
}
