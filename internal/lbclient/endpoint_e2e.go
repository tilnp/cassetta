//go:build e2e

package lbclient

import "os"

// endpoint is, in an e2e build only, CASSETTA_E2E_LB_BASE_URL when it is set (the fake ListenBrainz server
// Playwright starts), with loopback addresses allowed (ADR-0020).
func endpoint() (baseURL string, allowLoopback bool) {
	if u := os.Getenv("CASSETTA_E2E_LB_BASE_URL"); u != "" {
		return u, true
	}
	return DefaultBaseURL, false
}
