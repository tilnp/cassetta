package archtest_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/archtest"
)

// TestModuleFoldsOnlyInKeysAndSearch is the lint test of ADR-0007/ADR-0010: identity folding happens only in
// internal/domain/keys (and SearchFold in internal/domain/search).
func TestModuleFoldsOnlyInKeysAndSearch(t *testing.T) {
	// The module root is two levels up from this package; `go list -m` would list every module of a workspace.
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("module root: %v", err)
	}
	v, err := archtest.CheckFolding(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range v {
		t.Error(x)
	}
}

func TestCheckFoldingReportsEachUse(t *testing.T) {
	got, err := archtest.CheckFolding("testdata/fold")
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, v := range got {
		s = append(s, v.String())
	}
	want := []string{
		"cmd/tool/main.go:4 uses golang.org/x/text/cases",
		"cmd/tool/main.go:5 uses golang.org/x/text/unicode/norm",
		"internal/api/alias_test.go:5 uses strings.ToLower",
		"internal/api/dot.go:8 uses strings.ToLower",
		"internal/api/dot.go:10 uses bytes.ToLower",
		"internal/domain/keysextra/extra.go:5 uses strings.ToLower",
		"internal/domain/password/password.go:6 uses golang.org/x/text/cases",
		"internal/domain/password/password.go:14 uses strings.ToLower",
		"internal/domain/passwordx/x.go:3 uses golang.org/x/text/unicode/norm",
		"internal/services/case/case.go:7 uses golang.org/x/text/runes",
		"internal/services/case/case.go:8 uses golang.org/x/text/transform",
		"internal/services/case/case.go:11 uses unicode.ToLower",
		"internal/services/case/case.go:13 uses strings.ToTitle",
		"internal/services/case/case.go:13 uses strings.ToUpper",
		"internal/services/case/case.go:19 uses unicode.SimpleFold",
		"internal/services/dotspecial/dotspecial.go:8 uses unicode.TurkishCase",
		"internal/services/dotspecial/dotspecial.go:10 uses unicode.AzeriCase",
		"internal/services/dotspecial/dotspecial.go:12 uses unicode.CaseRanges",
		"internal/services/dotspecial/dotspecial.go:12 uses unicode.SpecialCase",
		"internal/services/precis/precis.go:7 uses golang.org/x/text/secure/precis",
		"internal/services/precis/precis.go:8 uses golang.org/x/text/width",
		"internal/services/precis/precis.go:13 uses bytes.Title",
		"internal/services/precis/precis.go:13 uses strings.Title",
		"internal/services/special/special.go:8 uses unicode.TurkishCase",
		"internal/services/special/special.go:10 uses unicode.AzeriCase",
		"internal/services/special/special.go:10 uses unicode.SpecialCase",
		"internal/services/stats/stats.go:5 uses strings.ToLower",
		"web/embed.go:5 uses strings.ToLower",
	}
	for i := range want {
		want[i] = archtest.RuleFoldOnlyInKeys + ": " + want[i]
	}
	if !slices.Equal(s, want) {
		t.Errorf("CheckFolding =\n%v\nwant\n%v", s, want)
	}
}

func TestCheckFoldingFailsOnUnparsableFile(t *testing.T) {
	if _, err := archtest.CheckFolding("testdata/foldbroken"); err == nil {
		t.Fatal("CheckFolding on a file that doesn't parse returned no error")
	}
}

// TestCheckFoldingFailsWithNothingChecked: a root with no Go files (a wrong path, a workspace listing several
// modules) or a tree it can't read must not pass as clean.
func TestCheckFoldingFailsWithNothingChecked(t *testing.T) {
	for name, root := range map[string]string{
		"empty root":   t.TempDir(),
		"missing root": filepath.Join(t.TempDir(), "nope"),
		"two roots":    "../..\n../../tools",
	} {
		if _, err := archtest.CheckFolding(root); err == nil {
			t.Errorf("%s: CheckFolding returned no error", name)
		}
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads unreadable directories")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "internal", "x")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "ok.go"), []byte("package internal\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // a directory needs its x bit to be removed
	if _, err := archtest.CheckFolding(root); err == nil {
		t.Error("unreadable directory: CheckFolding returned no error")
	}
}
