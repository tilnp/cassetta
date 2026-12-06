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
	"strings"
	"unicode"
)

// FormatCharAllowlist names the tracked files (slash paths from the repository root) that may hold a raw format
// character. It is empty: write such characters as escapes ("\u200B") instead.
var FormatCharAllowlist = map[string]bool{}

// FormatChar is a raw invisible format character (Unicode category Cf) in a tracked text file.
type FormatChar struct {
	Path      string // slash path from the repository root
	Line, Col int    // 1-based; Col counts runes
	Rune      rune
}

func (f FormatChar) String() string {
	return fmt.Sprintf("%s:%d:%d: raw format character U+%04X", f.Path, f.Line, f.Col, f.Rune)
}

// TrackedFiles lists the files git tracks under root, as slash paths.
func TrackedFiles(ctx context.Context, root string) ([]string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "-z").Output() //nolint:gosec // fixed git command; root is a test path
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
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
		p := filepath.Join(root, filepath.FromSlash(f))
		info, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(p) //nolint:gosec // a tracked file of this repository, listed by git
		if err != nil {
			return nil, err
		}
		if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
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
