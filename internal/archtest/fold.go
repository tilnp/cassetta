package archtest

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// RuleFoldOnlyInKeys forbids identity folding outside internal/domain/keys and internal/domain/search (ADR-0007,
// ADR-0010): two code paths deriving "the same" key differently is a classic source of bugs.
const RuleFoldOnlyInKeys = "fold-only-in-domain-keys-and-search"

// foldAllowed are the directories (relative to the module root) that may fold.
var foldAllowed = []string{"internal/domain/keys", "internal/domain/search"}

// foldImports may only be imported where folding is allowed.
var foldImports = []string{
	"golang.org/x/text/unicode/norm", "golang.org/x/text/cases", "golang.org/x/text/runes",
	"golang.org/x/text/transform",
}

// caseFuncs change letter case: any of them can derive a second, different key.
var caseFuncs = []string{"ToLower", "ToUpper", "ToTitle", "ToLowerSpecial", "ToUpperSpecial", "ToTitleSpecial"}

// foldFuncs are the forbidden functions per standard package, referenced or called. strings.EqualFold stays
// allowed: it compares protocol tokens and separators and derives no key.
var foldFuncs = map[string][]string{
	"strings": caseFuncs,
	"bytes":   caseFuncs,
	"unicode": {"ToLower", "ToUpper", "ToTitle", "To", "SimpleFold"},
}

// CheckFolding parses every Go file (tests included) under root's cmd/ and internal/ trees, skipping testdata, and
// reports each forbidden import or call outside the allowed directories, sorted. A file that doesn't parse is an
// error: an unchecked file must not pass.
func CheckFolding(root string) ([]Violation, error) {
	var out []Violation
	fset := token.NewFileSet()
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if d.Name() == "testdata" || slices.ContainsFunc(foldAllowed, func(a string) bool { return rel == a }) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(rel, ".go") {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("parse %s: %w", rel, err)
			}
			out = append(out, foldUses(fset, f, rel)...)
			return nil
		})
		if err != nil && !isMissingRoot(err, root, top) {
			return nil, err
		}
	}
	slices.SortFunc(out, func(a, b Violation) int { return strings.Compare(a.String(), b.String()) })
	return out, nil
}

// isMissingRoot reports whether err only says that root/top doesn't exist (a fixture tree without cmd/).
func isMissingRoot(err error, root, top string) bool {
	var pe *fs.PathError
	return errors.As(err, &pe) && pe.Path == filepath.Join(root, top)
}

// foldUses lists one file's forbidden imports and calls.
func foldUses(fset *token.FileSet, f *ast.File, rel string) []Violation {
	var out []Violation
	at := func(p token.Pos) string { return fmt.Sprintf("%s:%d", rel, fset.Position(p).Line) }
	local := map[string]string{} // local name → standard package with forbidden functions
	dot := map[string]bool{}     // dot-imported packages with forbidden functions
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if slices.Contains(foldImports, path) {
			out = append(out, Violation{RuleFoldOnlyInKeys, at(imp.Pos()), path})
		}
		if _, ok := foldFuncs[path]; !ok {
			continue
		}
		switch {
		case imp.Name == nil:
			local[path] = path
		case imp.Name.Name == ".":
			dot[path] = true
		case imp.Name.Name != "_":
			local[imp.Name.Name] = path
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			if !ok {
				return true
			}
			if pkg, ok := local[id.Name]; ok && slices.Contains(foldFuncs[pkg], x.Sel.Name) {
				out = append(out, Violation{RuleFoldOnlyInKeys, at(x.Pos()), pkg + "." + x.Sel.Name})
			}
			return false // the selector's name is not a dot-imported identifier
		case *ast.Ident:
			for pkg := range dot {
				if slices.Contains(foldFuncs[pkg], x.Name) {
					out = append(out, Violation{RuleFoldOnlyInKeys, at(x.Pos()), pkg + "." + x.Name})
				}
			}
		}
		return true
	})
	return out
}
