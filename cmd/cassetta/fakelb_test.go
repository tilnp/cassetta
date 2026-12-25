//go:build !e2e

package main

import (
	"io"
	"strings"
	"testing"
)

// ADR-0020: the default build has no fake ListenBrainz and no fake Cover Art Archive.
func TestTheDefaultBuildHasNoFakes(t *testing.T) {
	for _, name := range []string{"fake-lb", "fake-caa"} {
		var stderr strings.Builder
		if code := run([]string{name}, io.Discard, &stderr); code != 2 || !strings.Contains(stderr.String(), "unknown command") {
			t.Errorf("%s: exit %d, %s", name, code, stderr.String())
		}
	}
}
