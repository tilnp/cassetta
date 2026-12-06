package archtest_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/archtest"
)

// TestRepoFilesHaveNoFormatChars: no tracked or untracked-but-not-ignored text file holds a raw invisible format
// character (Unicode category Cf); tests write them as escapes (owner decisions, 2026-12-06). Untracked files count,
// so a new file fails before it is committed. `make cfcheck` runs it, as part of `make check`.
func TestRepoFilesHaveNoFormatChars(t *testing.T) {
	root := filepath.Join("..", "..")
	files, err := archtest.RepoFiles(t.Context(), root)
	if err != nil {
		t.Fatalf("list repository files: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("git lists no files")
	}
	got, err := archtest.CheckFormatChars(root, files, archtest.FormatCharAllowlist)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got {
		t.Errorf("%s: write it as an escape, or allowlist the file in archtest.FormatCharAllowlist", f)
	}
}

func TestCheckFormatChars(t *testing.T) {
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
	write("clean.go", "package x // Björk, 東京, en dash \u2013, minus \u2212\n")
	write("zwsp.md", "line one\nButter\u200Bflies and \u2060\n")
	write("bom.ts", "\uFEFFexport {}\n")
	write("sub/tag.txt", "flag \U000E0001\n")
	write("binary.png", "\x89PNG\x00\x00\u200B")
	write("allowed.txt", "\u200D")
	if err := os.Symlink("zwsp.md", filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	files := []string{"clean.go", "zwsp.md", "bom.ts", "sub/tag.txt", "binary.png", "allowed.txt", "link.md", "deleted.txt"}
	got, err := archtest.CheckFormatChars(dir, files, map[string]bool{"allowed.txt": true})
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, f := range got {
		s = append(s, f.String())
	}
	want := []string{
		"zwsp.md:2:7: raw format character U+200B",
		"zwsp.md:2:18: raw format character U+2060",
		"bom.ts:1:1: raw format character U+FEFF",
		"sub/tag.txt:1:6: raw format character U+E0001",
	}
	if !slices.Equal(s, want) {
		t.Errorf("CheckFormatChars =\n%q\nwant\n%q", s, want)
	}
}

func TestCheckFormatCharsFailsOnUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "d", "f.txt"), []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() == 0 {
		t.Skip("root reads unreadable files")
	}
	if _, err := archtest.CheckFormatChars(dir, []string{"d/f.txt"}, nil); err == nil {
		t.Error("an unreadable tracked file passed the check")
	}
}

// TestRepoFiles: tracked files and untracked files git doesn't ignore, sorted; ignored files are left out.
func TestRepoFiles(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	for name, content := range map[string]string{
		".gitignore": "ignored.txt\nlocal/\n", "tracked.txt": "t", "untracked.txt": "u", "ignored.txt": "i",
		"local/notes.md": "n", "sub/new.go": "package sub",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "tracked.txt", ".gitignore")
	got, err := archtest.RepoFiles(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".gitignore", "sub/new.go", "tracked.txt", "untracked.txt"}; !slices.Equal(got, want) {
		t.Errorf("RepoFiles = %q, want %q", got, want)
	}
	if _, err := archtest.RepoFiles(t.Context(), filepath.Join(dir, "missing")); err == nil {
		t.Error("RepoFiles outside a repository returned no error")
	}
}
