package archtest

import (
	"bytes"
	"fmt"
	"go/scanner"
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"
)

// GoLiteralAllowlist names the repository Go files (slash paths from the root) whose string and rune literals may hold
// a raw combining mark or format character. Only a testdata file that needs raw text may be named (a test checks
// that); it is empty: write such characters as \u escapes instead.
var GoLiteralAllowlist = map[string]bool{}

// LiteralChar is a raw combining mark (Unicode category Mn or Me) or format character (Cf) inside a Go string or rune
// literal. A decomposed letter looks exactly like the composed one, and an editor that normalizes a file changes it
// without a visible diff (owner decision, 2026-12-08).
type LiteralChar struct {
	Path      string // slash path from the repository root
	Line, Col int    // 1-based; Col counts runes
	Rune      rune
	Category  string // "Mn", "Me" or "Cf"
}

func (c LiteralChar) String() string {
	return fmt.Sprintf("%s:%d:%d: raw U+%04X (%s) in a Go literal", c.Path, c.Line, c.Col, c.Rune, c.Category)
}

// literalCategory names the category of a rune a Go literal must not hold raw, or "" for any other rune.
func literalCategory(r rune) string {
	switch {
	case unicode.Is(unicode.Mn, r):
		return "Mn"
	case unicode.Is(unicode.Me, r):
		return "Me"
	case unicode.Is(unicode.Cf, r):
		return "Cf"
	}
	return ""
}

// CheckGoLiterals reports every raw combining mark or format character inside a string or rune literal (raw strings
// included) of the .go files among files, in file order. Comments are not checked. Files are skipped as
// CheckFormatChars skips them; a file with syntax errors is still checked token by token.
func CheckGoLiterals(root string, files []string, allow map[string]bool) ([]LiteralChar, error) {
	var out []LiteralChar
	for _, f := range files {
		if allow[f] || !strings.HasSuffix(f, ".go") {
			continue
		}
		data, ok, err := readText(root, f)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		fset := token.NewFileSet()
		file := fset.AddFile(f, -1, len(data))
		var s scanner.Scanner
		s.Init(file, data, func(token.Position, string) {}, 0)
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok != token.STRING && tok != token.CHAR {
				continue
			}
			start := file.Offset(pos)
			for i, r := range string(literalSource(data, start, lit)) {
				if cat := literalCategory(r); cat != "" {
					line, col := lineCol(data, start+i)
					out = append(out, LiteralChar{Path: f, Line: line, Col: col, Rune: r, Category: cat})
				}
			}
		}
	}
	return out, nil
}

// literalSource is a literal's text in the file: the scanner's lit drops carriage returns from a raw string, so a raw
// string is cut from data up to its closing backquote (or the end of an unterminated one).
func literalSource(data []byte, start int, lit string) []byte {
	if !strings.HasPrefix(lit, "`") {
		return data[start : start+len(lit)]
	}
	end := bytes.IndexByte(data[start+1:], '`')
	if end < 0 {
		return data[start:]
	}
	return data[start : start+end+2]
}

// lineCol is the 1-based line and rune column of the byte offset off in data.
func lineCol(data []byte, off int) (line, col int) {
	before := data[:off]
	lineStart := bytes.LastIndexByte(before, '\n') + 1
	return bytes.Count(before, []byte("\n")) + 1, utf8.RuneCount(before[lineStart:]) + 1
}
