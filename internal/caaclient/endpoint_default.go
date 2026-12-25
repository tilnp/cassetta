//go:build !e2e

package caaclient

// endpoint is the archive's base URL and whether loopback addresses may be reached: in a release build the constant,
// never loopback (ADR-0020). Only an e2e build reads CASSETTA_E2E_CAA_BASE_URL.
func endpoint() (baseURL string, allowLoopback bool) { return DefaultBaseURL, false }
