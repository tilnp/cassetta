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
		archtest.RuleFoldOnlyInKeys + ": cmd/tool/main.go:4 imports golang.org/x/text/cases",
		archtest.RuleFoldOnlyInKeys + ": cmd/tool/main.go:5 imports golang.org/x/text/unicode/norm",
		archtest.RuleFoldOnlyInKeys + ": internal/api/alias_test.go:5 imports strings.ToLower",
		archtest.RuleFoldOnlyInKeys + ": internal/api/dot.go:10 imports bytes.ToLower",
		archtest.RuleFoldOnlyInKeys + ": internal/api/dot.go:8 imports strings.ToLower",
		archtest.RuleFoldOnlyInKeys + ": internal/domain/keysextra/extra.go:5 imports strings.ToLower",
		archtest.RuleFoldOnlyInKeys + ": internal/services/case/case.go:11 imports unicode.ToLower",
		archtest.RuleFoldOnlyInKeys + ": internal/services/case/case.go:13 imports strings.ToTitle",
		archtest.RuleFoldOnlyInKeys + ": internal/services/case/case.go:13 imports strings.ToUpper",
		archtest.RuleFoldOnlyInKeys + ": internal/services/case/case.go:19 imports unicode.SimpleFold",
		archtest.RuleFoldOnlyInKeys + ": internal/services/case/case.go:7 imports golang.org/x/text/runes",
		archtest.RuleFoldOnlyInKeys + ": internal/services/case/case.go:8 imports golang.org/x/text/transform",
		archtest.RuleFoldOnlyInKeys + ": internal/services/stats/stats.go:5 imports strings.ToLower",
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
