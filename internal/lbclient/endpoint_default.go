//go:build !e2e

package lbclient

// endpoint is the API's base URL and whether loopback addresses may be reached: in a release build the constant,
// never loopback (ADR-0020). Only an e2e build reads CASSETTA_E2E_LB_BASE_URL.
func endpoint() (baseURL string, allowLoopback bool) { return DefaultBaseURL, false }
