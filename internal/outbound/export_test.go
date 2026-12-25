package outbound

import (
	"net/http"
	"net/url"
	"testing"
)

// BaseTransport is the transport under a client's checks.
func BaseTransport(c *http.Client) *http.Transport { return c.Transport.(*guard).next }

// Allowed reports whether c's policy allows a request to rawURL, without sending one.
func Allowed(t *testing.T, c *http.Client, rawURL string) bool {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return c.Transport.(*guard).allowed(u)
}
