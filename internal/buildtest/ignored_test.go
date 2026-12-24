package buildtest

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestSettingsFileIsIgnored: the quick start makes cassetta.env, with the password hash, inside the clone. Neither git nor
// the image's build context takes it.
func TestSettingsFileIsIgnored(t *testing.T) {
	for _, name := range []string{".gitignore", ".dockerignore"} {
		b, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(strings.Split(string(b), "\n"), "cassetta.env") {
			t.Errorf("%s doesn't list cassetta.env", name)
		}
	}
}
