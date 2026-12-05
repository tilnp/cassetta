package gen_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

const (
	configPath    = "internal/api/gen/oapi-codegen.yaml"
	specPath      = "docs/api/openapi.yaml"
	generatedPath = "internal/api/gen/gen.go"
)

// TestGeneratedCodeIsFresh regenerates the server from the spec and fails when the committed file differs, so
// `make check` fails on stale generated code (ADR-0004). Fix: make gen, then commit.
func TestGeneratedCodeIsFresh(t *testing.T) {
	root := repoRoot(t)
	if err := checkFresh(t, root, filepath.Join(root, generatedPath)); err != nil {
		t.Fatal(err)
	}
}

func TestCheckFreshReportsAHandEditedFile(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, generatedPath))
	if err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(t.TempDir(), "gen.go")
	if err := os.WriteFile(edited, append(b, []byte("\n// hand edit\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkFresh(t, root, edited); err == nil {
		t.Fatal("checkFresh accepted a hand-edited generated file")
	}
}

// checkFresh generates the code into a temp dir and compares it with committed.
func checkFresh(t *testing.T, root, committed string) error {
	t.Helper()
	cfg, err := os.ReadFile(filepath.Join(root, configPath))
	if err != nil {
		return err
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "gen.go")
	cfg = regexp.MustCompile(`(?m)^output:.*$`).ReplaceAll(cfg, []byte("output: "+out))
	tmpCfg := filepath.Join(dir, "oapi-codegen.yaml")
	if err := os.WriteFile(tmpCfg, cfg, 0o600); err != nil {
		return err
	}
	cmd := exec.CommandContext(t.Context(), "go", "tool", "-modfile=tools/go.mod", "oapi-codegen",
		"-config", tmpCfg, specPath)
	cmd.Dir = root
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("oapi-codegen: %w\n%s", err, msg)
	}
	want, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	got, err := os.ReadFile(committed)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return errors.New(generatedPath + " is stale or hand-edited: run `make gen` and commit the result")
	}
	return nil
}

func repoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	return string(bytes.TrimSpace(out))
}
