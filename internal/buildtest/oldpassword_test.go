package buildtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNothingAsksForTheOldPasswordVariable: since 0.7 the password is in the database (ADR-0015). Only the upgrade from 0.6 and the way back to
// it still name the variable and the command that made its value.
func TestNothingAsksForTheOldPasswordVariable(t *testing.T) {
	old := regexp.MustCompile(`hash-password|ADMIN_PASSWORD_HASH`)
	allowed := regexp.MustCompile(`^(CHANGELOG\.md|CLAUDE\.md|docs/adr/.*|cmd/cassetta/(oldvariable|main_test|startpassword_test)\.go|` +
		`internal/config/config_test\.go|scripts/docker-test\.sh|internal/buildtest/(dockertest|oldpassword)_test\.go)$`)
	root := filepath.Join("..", "..")
	found := 0
	for _, name := range strings.Split(strings.TrimSuffix(gitOut(t, root, "ls-files", "-z"), "\x00"), "\x00") {
		if allowed.MatchString(name) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(root, name)) //nolint:gosec // a tracked file
		if os.IsNotExist(err) {
			continue // deleted, not committed yet
		}
		if err != nil {
			t.Fatal(err)
		}
		section := ""
		for i, line := range strings.Split(string(content), "\n") {
			if strings.HasPrefix(line, "## ") {
				section = line
			}
			if !old.MatchString(line) {
				continue
			}
			if name == "docs/deploy.md" && (section == "## Upgrading" || section == "## Going back to an older version") {
				found++
				continue
			}
			t.Errorf("%s:%d: %s", name, i+1, line)
		}
	}
	if found == 0 {
		t.Error("the deploy guide doesn't say what becomes of the variable")
	}
}
