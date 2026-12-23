package archtest

import (
	"cmp"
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

// foldImportsAllowed lets more directories import one of foldImports, and nothing else of the rule: domain/password
// normalizes a password to NFC before hashing it (NIST SP 800-63B-4, ADR-0015), which derives no identity key.
var foldImportsAllowed = map[string][]string{"golang.org/x/text/unicode/norm": {"internal/domain/password"}}

// foldImports may only be imported where folding is allowed.
var foldImports = []string{
	"golang.org/x/text/unicode/norm", "golang.org/x/text/cases", "golang.org/x/text/runes",
	"golang.org/x/text/transform", "golang.org/x/text/secure/precis", "golang.org/x/text/width",
}

// caseFuncs change letter case: any of them can derive a second, different key.
var caseFuncs = []string{
	"ToLower", "ToUpper", "ToTitle", "Title", "ToLowerSpecial", "ToUpperSpecial", "ToTitleSpecial",
}

// foldFuncs are the forbidden functions per standard package, referenced or called. strings.EqualFold stays
// allowed: it compares protocol tokens and separators and derives no key.
var foldFuncs = map[string][]string{
	"strings": caseFuncs,
	"bytes":   caseFuncs,
	"unicode": {"ToLower", "ToUpper", "ToTitle", "To", "SimpleFold", "SpecialCase", "TurkishCase", "AzeriCase", "CaseRanges"},
}

// RuleZonesOnlyInDomainTime forbids loading zone rules outside internal/domain/time (ADR-0014): time.LoadLocation
// prefers $ZONEINFO and the system zoneinfo, time.Local is the host's zone, and time.LoadLocationFromTZData takes
// rules from any bytes; domain/time.LoadZone reads the embedded copy of the toolchain's tz database. time/tzdata is
// only LoadLocation's last fallback. t.Local() converts to the host's zone, and time.Now().Location() is that zone.
// Known limits: without type information, every call without arguments to a method of these names is reported, whatever
// its type, and such a method that is not called at once (time.Time.Local) is not; nor is a time that is in the host's
// zone implicitly (time.Now().Hour(), time.Unix(…).Format(…)).
const RuleZonesOnlyInDomainTime = "zones-only-in-domain-time"

// useRule forbids some imports and package functions outside the allowed directories.
type useRule struct {
	name    string
	allowed []string            // directories relative to the module root, subdirectories included
	imports []string            // forbidden import paths
	funcs   map[string][]string // forbidden functions per standard package, referenced or called
	methods []string            // names no method called without arguments may have, whatever its type
	// importAllowed names, per forbidden import path, further directories (subdirectories included) that may
	// import it; every other rule still applies there.
	importAllowed map[string][]string
}

var (
	foldRule = useRule{
		name:          RuleFoldOnlyInKeys,
		allowed:       foldAllowed,
		imports:       foldImports,
		funcs:         foldFuncs,
		importAllowed: foldImportsAllowed,
	}
	zoneRule = useRule{
		name:    RuleZonesOnlyInDomainTime,
		allowed: []string{"internal/domain/time"},
		imports: []string{"time/tzdata"},
		funcs:   map[string][]string{"time": {"LoadLocation", "LoadLocationFromTZData", "Local"}},
		methods: []string{"Local", "Location"},
	}
)

// FoldUse is one forbidden use of a function or package.
type FoldUse struct {
	Rule string
	File string // relative to the module root, slash-separated
	Line int
	Use  string // "strings.ToLower", an import path or a method's "Local()"
}

func (u FoldUse) String() string {
	return fmt.Sprintf("%s: %s:%d uses %s", u.Rule, u.File, u.Line, u.Use)
}

// CheckFolding reports every use of a folding function or package outside internal/domain/keys and
// internal/domain/search (RuleFoldOnlyInKeys), as checkUses does.
func CheckFolding(root string) ([]FoldUse, error) { return checkUses(root, foldRule) }

// CheckZoneLoading reports every use of the host's zone or of zone rules from elsewhere outside internal/domain/time
// (RuleZonesOnlyInDomainTime), as checkUses does.
func CheckZoneLoading(root string) ([]FoldUse, error) { return checkUses(root, zoneRule) }

// checkUses parses every Go file (tests included) under root's cmd/, internal/ and web/ trees, skipping what the go
// tool ignores (testdata, names starting with "." or "_") and node_modules, and reports each of rule's forbidden
// imports or references outside its allowed directories, sorted by file and line. A file that doesn't parse is an
// error: an unchecked file must not pass.
func checkUses(root string, rule useRule) ([]FoldUse, error) {
	var out []FoldUse
	files := 0
	fset := token.NewFileSet()
	for _, top := range []string{"cmd", "internal", "web"} {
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
				if rel != top && (ignored(d.Name()) || d.Name() == "testdata" || d.Name() == "node_modules") ||
					slices.ContainsFunc(rule.allowed, func(a string) bool { return rel == a }) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(rel, ".go") || ignored(d.Name()) {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("parse %s: %w", rel, err)
			}
			files++
			out = append(out, uses(fset, f, rel, rule)...)
			return nil
		})
		if err != nil && !isMissingRoot(err, root, top) {
			return nil, err
		}
	}
	if files == 0 {
		return nil, fmt.Errorf("no Go files under %s/cmd or %s/internal: nothing was checked", root, root)
	}
	slices.SortFunc(out, func(a, b FoldUse) int {
		return cmp.Or(strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), strings.Compare(a.Use, b.Use))
	})
	return out, nil
}

// under reports whether the slash-separated path rel is dir or inside it.
func under(rel, dir string) bool { return rel == dir || strings.HasPrefix(rel, dir+"/") }

// ignored reports whether the go tool ignores a file or directory of this name.
func ignored(name string) bool { return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") }

// isMissingRoot reports whether err only says that root/top doesn't exist (a fixture tree without cmd/). Any other
// error, such as an unreadable tree, fails the check.
func isMissingRoot(err error, root, top string) bool {
	var pe *fs.PathError
	return errors.As(err, &pe) && pe.Path == filepath.Join(root, top) && errors.Is(err, fs.ErrNotExist)
}

// uses lists one file's imports and calls that rule forbids.
func uses(fset *token.FileSet, f *ast.File, rel string, rule useRule) []FoldUse {
	var out []FoldUse
	use := func(p token.Pos, what string) {
		out = append(out, FoldUse{rule.name, rel, fset.Position(p).Line, what})
	}
	local := map[string]string{} // local name → standard package with forbidden functions
	dot := map[string]bool{}     // dot-imported packages with forbidden functions
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if slices.Contains(rule.imports, path) &&
			!slices.ContainsFunc(rule.importAllowed[path], func(dir string) bool { return under(rel, dir) }) {
			use(imp.Pos(), path)
		}
		if _, ok := rule.funcs[path]; !ok {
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
	var declared map[string]bool // names the file declares itself, which shadow a dot import
	// visit reports references to the forbidden functions. Names that only look like one are skipped: a
	// selector's name, a declared function, method or field name, and a composite-literal field key.
	var visit func(ast.Node) bool
	inspect := func(n ast.Node) { ast.Inspect(n, visit) }
	visit = func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && len(x.Args) == 0 && slices.Contains(rule.methods, sel.Sel.Name) {
				use(sel.Sel.Pos(), sel.Sel.Name+"()")
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if pkg, ok := local[id.Name]; ok {
					if slices.Contains(rule.funcs[pkg], x.Sel.Name) {
						use(x.Pos(), pkg+"."+x.Sel.Name)
					}
					return false
				}
			}
			inspect(x.X)
			return false
		case *ast.FuncDecl:
			if x.Recv != nil {
				inspect(x.Recv)
			}
			inspect(x.Type)
			if x.Body != nil {
				inspect(x.Body)
			}
			return false
		case *ast.Field:
			inspect(x.Type)
			return false
		case *ast.KeyValueExpr:
			if _, ok := x.Key.(*ast.Ident); !ok {
				inspect(x.Key)
			}
			inspect(x.Value)
			return false
		case *ast.Ident:
			if declared[x.Name] {
				return true
			}
			for pkg := range dot {
				if slices.Contains(rule.funcs[pkg], x.Name) {
					use(x.Pos(), pkg+"."+x.Name)
				}
			}
		}
		return true
	}
	if len(dot) > 0 {
		declared = declaredNames(f)
	}
	inspect(f)
	return out
}

// declaredNames lists the names a file declares itself: variables, constants, types, parameters, results, range
// and type-switch variables, and labels. Under a dot import such a name shadows the package's function, so its uses
// are not references to it. Without type information this is file-wide: a file that both shadows a name and uses
// the dot-imported function of that name is not reported (revive already rejects dot imports).
func declaredNames(f *ast.File) map[string]bool {
	names := map[string]bool{}
	add := func(ids ...*ast.Ident) {
		for _, id := range ids {
			if id != nil {
				names[id.Name] = true
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, e := range x.Lhs {
					if id, ok := e.(*ast.Ident); ok {
						add(id)
					}
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if id, ok := e.(*ast.Ident); ok {
						add(id)
					}
				}
			}
		case *ast.ValueSpec:
			add(x.Names...)
		case *ast.TypeSpec:
			add(x.Name)
		case *ast.Field:
			add(x.Names...)
		case *ast.LabeledStmt:
			add(x.Label)
		}
		return true
	})
	return names
}
