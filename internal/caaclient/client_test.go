package caaclient_test

import (
	"net/http"
	"testing"

	"github.com/tilnp/cassetta/internal/caaclient"
)

// get sends a request through c's HTTP client.
func get(t *testing.T, c *caaclient.Client, url string) error {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := caaclient.HTTP(c).Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
	return err
}

func TestNewRefusesABadBaseURL(t *testing.T) {
	for _, u := range []string{
		"", "coverartarchive.org", "ftp://example.org", "https://example.org/x", "https://a:b@example.org",
		"https://example.org?x=1", "https://example.org#x",
	} {
		if _, err := caaclient.New(caaclient.Options{HTTP: http.DefaultClient, BaseURL: u}); err == nil {
			t.Errorf("New(%q): no error", u)
		}
	}
	if _, err := caaclient.New(caaclient.Options{BaseURL: "https://example.org"}); err == nil {
		t.Error("without an HTTP client: no error")
	}
}
