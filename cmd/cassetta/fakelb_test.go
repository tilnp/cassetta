//go:build !e2e

package main

import (
	"io"
	"strings"
	"testing"
)

// ADR-0020: the default build has no fake ListenBrainz.
func TestTheDefaultBuildHasNoFakeLB(t *testing.T) {
	var stderr strings.Builder
	if code := run([]string{"fake-lb"}, io.Discard, &stderr); code != 2 || !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("fake-lb: exit %d, %s", code, stderr.String())
	}
}
