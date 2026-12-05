package archtest_test

import (
	"bytes"
	"os/exec"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/archtest"
)

// TestModuleFoldsOnlyInKeysAndSearch is the lint test of ADR-0007/ADR-0010: identity folding happens only in
// internal/domain/keys (and SearchFold in internal/domain/search).
func TestModuleFoldsOnlyInKeysAndSearch(t *testing.T) {
	root, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	v, err := archtest.CheckFolding(string(bytes.TrimSpace(root)))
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
		"internal/services/case/case.go:7 uses golang.org/x/text/runes",
		"internal/services/case/case.go:8 uses golang.org/x/text/transform",
		"internal/services/case/case.go:11 uses unicode.ToLower",
		"internal/services/case/case.go:13 uses strings.ToTitle",
		"internal/services/case/case.go:13 uses strings.ToUpper",
		"internal/services/case/case.go:19 uses unicode.SimpleFold",
		"internal/services/precis/precis.go:7 uses golang.org/x/text/secure/precis",
		"internal/services/precis/precis.go:8 uses golang.org/x/text/width",
		"internal/services/precis/precis.go:13 uses bytes.Title",
		"internal/services/precis/precis.go:13 uses strings.Title",
		"internal/services/special/special.go:8 uses unicode.TurkishCase",
		"internal/services/special/special.go:10 uses unicode.AzeriCase",
		"internal/services/special/special.go:10 uses unicode.SpecialCase",
		"internal/services/stats/stats.go:5 uses strings.ToLower",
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
