//go:build !e2e

package opener

// Policy is the header's value: in a release build a constant (ADR-0020). Only an e2e build reads CASSETTA_E2E_NO_COOP.
func Policy() string { return "same-origin" }
