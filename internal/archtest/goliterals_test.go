package archtest_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/archtest"
)

// TestRepoGoLiteralsHaveNoRawMarks: no Go string or rune literal in the repository holds a raw combining mark (Mn, Me)
// or format character (Cf). A decomposed "c" + caron looks exactly like the composed letter, and an editor that
// normalizes a file would change the string without a diff anyone notices; write them as \u escapes (owner decision,
// 2026-12-08). `make cfcheck` runs it, as part of `make check`.
func TestRepoGoLiteralsHaveNoRawMarks(t *testing.T) {
	root := filepath.Join("..", "..")
	files, err := archtest.RepoFiles(t.Context(), root)
	if err != nil {
		t.Fatalf("list repository files: %v", err)
	}
	got, err := archtest.CheckGoLiterals(root, files, archtest.GoLiteralAllowlist)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got {
		t.Errorf("%s: write it as an escape (\\u%04x)", c, c.Rune)
	}
}

// Only a testdata file that needs raw text may be allowlisted.
func TestGoLiteralAllowlistNamesOnlyTestdata(t *testing.T) {
	for path := range archtest.GoLiteralAllowlist {
		if !strings.Contains("/"+path, "/testdata/") {
			t.Errorf("%s is allowlisted but not under a testdata directory", path)
		}
	}
}

func TestCheckGoLiterals(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("x.go", "package x\n\n"+
		"// c\u030c in a comment is fine\n"+ // 3
		"var a = \"c\u030c\"\n"+ // 4: the decomposed c with caron
		"var b = \"\u010d\"\n"+ // 5: precomposed
		"var c = '\u0301'\n"+ // 6: a rune literal
		"var d = `\u20dd`\n"+ // 7: an enclosing mark (Me) in a raw string
		"var e = \"a\u200bb\"\n"+ // 8: a format character
		"var f = \"c\\u030c\"\n"+ // 9: an escape
		"var g = `first\n\u0301second`\n") // 10 and 11: a raw string over two lines
	write("broken.go", "package b\nvar a = \"c\u030c\" +\n")
	write("notgo.md", "c\u030c\n")
	write("testdata/allowed.go", "package t\nvar a = \"c\u030c\"\n")
	files := []string{"x.go", "broken.go", "notgo.md", "testdata/allowed.go", "deleted.go"}
	got, err := archtest.CheckGoLiterals(dir, files, map[string]bool{"testdata/allowed.go": true})
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, c := range got {
		s = append(s, c.String())
	}
	want := []string{
		"x.go:4:11: raw U+030C (Mn) in a Go literal",
		"x.go:6:10: raw U+0301 (Mn) in a Go literal",
		"x.go:7:10: raw U+20DD (Me) in a Go literal",
		"x.go:8:11: raw U+200B (Cf) in a Go literal",
		"x.go:11:1: raw U+0301 (Mn) in a Go literal",
		"broken.go:2:11: raw U+030C (Mn) in a Go literal",
	}
	if !slices.Equal(s, want) {
		t.Errorf("CheckGoLiterals =\n%q\nwant\n%q", s, want)
	}
}
