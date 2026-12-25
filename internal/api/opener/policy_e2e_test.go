//go:build e2e

package opener_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/api/opener"
)

// ADR-0023: an e2e build leaves the policy out only when it is told to, for the tests in WebKit.
func TestE2EBuildLeavesThePolicyOutWhenTold(t *testing.T) {
	for v, want := range map[string]string{"true": "", "": "same-origin", "false": "same-origin", "1": "same-origin"} {
		t.Setenv("CASSETTA_E2E_NO_COOP", v)
		if got := opener.Policy(); got != want {
			t.Errorf("CASSETTA_E2E_NO_COOP=%q: policy %q, want %q", v, got, want)
		}
	}
}
