//go:build e2e

package caaclient_test

import (
	"net/http/httptest"
	"testing"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
)

// ADR-0020: only an e2e build reads CASSETTA_E2E_CAA_BASE_URL and reaches the fake on loopback.
func TestE2EBuildUsesTheFakeBaseURL(t *testing.T) {
	fake := httptest.NewServer(caafake.New())
	defer fake.Close()
	t.Setenv("CASSETTA_E2E_CAA_BASE_URL", fake.URL)

	c := caaclient.NewDefault("cassetta/test")
	if got := c.BaseURL(); got != fake.URL {
		t.Fatalf("BaseURL = %q, want %q", got, fake.URL)
	}
	if err := get(t, c, fake.URL+"/"); err != nil {
		t.Fatalf("the e2e client didn't reach the fake: %v", err)
	}
}

// Without the variable, an e2e build targets the real host too.
func TestE2EBuildDefaultsToTheRealHost(t *testing.T) {
	t.Setenv("CASSETTA_E2E_CAA_BASE_URL", "")
	if got := caaclient.NewDefault("cassetta/test").BaseURL(); got != "https://coverartarchive.org" {
		t.Fatalf("BaseURL = %q", got)
	}
}
