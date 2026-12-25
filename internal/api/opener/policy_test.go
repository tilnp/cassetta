//go:build !e2e

package opener_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/api/opener"
)

// ADR-0020, ADR-0023: the release build's policy is a constant. With the e2e variable set, it is the same: the variable
// doesn't exist in this build.
func TestDefaultBuildIgnoresTheE2ESwitch(t *testing.T) {
	for _, v := range []string{"", "true"} {
		t.Setenv("CASSETTA_E2E_NO_COOP", v)
		if got := opener.Policy(); got != "same-origin" {
			t.Errorf("CASSETTA_E2E_NO_COOP=%q: policy %q, want same-origin", v, got)
		}
	}
}
