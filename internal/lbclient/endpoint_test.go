//go:build !e2e

package lbclient_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/outbound"
)

// ADR-0020: the release build's base URL is a constant. With the e2e variable set, it still targets the real host,
// and its HTTP client still refuses loopback: the variable doesn't exist in this build.
func TestDefaultBuildIgnoresTheE2EBaseURL(t *testing.T) {
	var hits atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer fake.Close()
	t.Setenv("CASSETTA_E2E_LB_BASE_URL", fake.URL)

	c := lbclient.NewDefault("cassetta/test", nil)
	if got := c.BaseURL(); got != "https://api.listenbrainz.org" {
		t.Fatalf("BaseURL = %q, want the real host", got)
	}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.URL+"/1/user/x/listen-count", nil)
	resp, err := lbclient.HTTP(c).Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("the client reached the loopback fake")
	}
	if !errors.Is(err, outbound.ErrNotAllowed) && !errors.Is(err, outbound.ErrBlockedAddress) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	req, _ = http.NewRequestWithContext(t.Context(), http.MethodGet, "https://localhost/", nil)
	resp, err = lbclient.HTTP(c).Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, outbound.ErrNotAllowed) {
		t.Fatalf("localhost: %v, want ErrNotAllowed", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("the fake got %d requests", hits.Load())
	}
}
