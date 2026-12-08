package archtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// FormatCharAllowlist names the repository files (slash paths from the root) that may hold a raw format
// character. It is empty: write such characters as escapes ("\u200B") instead.
var FormatCharAllowlist = map[string]bool{}

// FormatChar is a raw invisible format character (Unicode category Cf) in a repository text file.
type FormatChar struct {
	Path      string // slash path from the repository root
	Line, Col int    // 1-based; Col counts runes
	Rune      rune
}

func (f FormatChar) String() string {
	return fmt.Sprintf("%s:%d:%d: raw format character U+%04X", f.Path, f.Line, f.Col, f.Rune)
}

// RepoFiles lists the files git tracks under root and the untracked files it doesn't ignore, as sorted slash paths:
// what a commit could contain.
func RepoFiles(ctx context.Context, root string) ([]string, error) {
	//nolint:gosec // a fixed git command; root is a test path
	out, err := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "-z", "--cached", "--others",
		"--exclude-standard").Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

// CheckFormatChars reports every raw format character in the given files under root, in file order. Allowlisted
// files, files that are gone from the working tree, symlinks and other non-regular files, and binary files (a NUL
// byte in the first 8000 bytes, as git decides) are skipped.
func CheckFormatChars(root string, files []string, allow map[string]bool) ([]FormatChar, error) {
	var out []FormatChar
	for _, f := range files {
		if allow[f] {
			continue
		}
		data, ok, err := readText(root, f)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		for i, line := range strings.Split(string(data), "\n") {
			col := 0
			for _, r := range line {
				col++
				if unicode.Is(unicode.Cf, r) {
					out = append(out, FormatChar{Path: f, Line: i + 1, Col: col, Rune: r})
				}
			}
		}
	}
	return out, nil
}

// readText reads the repository file f (a slash path) under root. ok is false, with no error, for a file that is
// gone from the working tree, a symlink or other non-regular file, or a binary file (a NUL byte in the first 8000
// bytes, as git decides).
func readText(root, f string) (data []byte, ok bool, err error) {
	p := filepath.Join(root, filepath.FromSlash(f))
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, nil
	}
	data, err = os.ReadFile(p) //nolint:gosec // a tracked file of this repository, listed by git
	if err != nil {
		return nil, false, err
	}
	if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return nil, false, nil
	}
	return data, true, nil
}
