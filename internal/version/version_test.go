package version_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/version"
)

func TestStringDefaultsToDev(t *testing.T) {
	if got := version.String(); got != "dev" {
		t.Fatalf("version.String() = %q, want %q", got, "dev")
	}
}
