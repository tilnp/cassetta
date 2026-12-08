package outbound

import "net/http"

// BaseTransport is the transport under a client's checks.
func BaseTransport(c *http.Client) *http.Transport { return c.Transport.(*guard).next }
