//go:build e2e

package opener

import "os"

// Policy is the header's value, or empty to leave the header out: in an e2e build only, when CASSETTA_E2E_NO_COOP is "true".
// WebKit can stall on a page with this header, which its tests can't work around (ADR-0023, until #134).
func Policy() string {
	if os.Getenv("CASSETTA_E2E_NO_COOP") == "true" {
		return ""
	}
	return "same-origin"
}
