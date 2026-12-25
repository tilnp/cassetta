package caaclient

import "net/http"

// HTTP is the client's HTTP client.
func HTTP(c *Client) *http.Client { return c.http }
