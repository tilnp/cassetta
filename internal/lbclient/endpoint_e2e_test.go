//go:build e2e

package lbclient_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tilnp/cassetta/internal/lbclient"
)

// ADR-0020: only an e2e build reads CASSETTA_E2E_LB_BASE_URL and reaches the fake on loopback.
func TestE2EBuildUsesTheFakeBaseURL(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	defer fake.Close()
	t.Setenv("CASSETTA_E2E_LB_BASE_URL", fake.URL)

	c := lbclient.NewDefault("cassetta/test", nil)
	if got := c.BaseURL(); got != fake.URL {
		t.Fatalf("BaseURL = %q, want %q", got, fake.URL)
	}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.URL+"/", nil)
	resp, err := lbclient.HTTP(c).Do(req)
	if err != nil {
		t.Fatalf("the e2e client didn't reach the fake: %v", err)
	}
	_ = resp.Body.Close()
}

// Without the variable, an e2e build targets the real host too.
func TestE2EBuildDefaultsToTheRealHost(t *testing.T) {
	t.Setenv("CASSETTA_E2E_LB_BASE_URL", "")
	if got := lbclient.NewDefault("cassetta/test", nil).BaseURL(); got != "https://api.listenbrainz.org" {
		t.Fatalf("BaseURL = %q", got)
	}
}
