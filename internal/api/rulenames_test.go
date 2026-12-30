package api_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
)

// schemaKeywords are the JSON Schema keywords a 400 can name (api.SchemaRule passes only these through); the spec's
// rule list says "a JSON Schema keyword such as …", so these need no entry of their own.
var schemaKeywords = api.SchemaKeywords

// ruleFuncs return a rule name from each of their string returns.
var ruleFuncs = map[string]bool{"checkSingleJSONValue": true, "UsernameRule": true, "NameRule": true}

// emittedRules collects the rule names the code under dirs puts into a 400: the value of a Rule field, the second
// argument of the collector's add and of binding's field, and the string returns of ruleFuncs.
func emittedRules(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	rules := map[string]string{}
	note := func(fset *token.FileSet, e ast.Expr) {
		if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil && s != "" {
				rules[s] = fset.Position(lit.Pos()).String()
			}
		}
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "gen" || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.KeyValueExpr:
					if id, ok := n.Key.(*ast.Ident); ok && id.Name == "Rule" {
						note(fset, n.Value)
					}
				case *ast.CallExpr:
					name := ""
					switch fn := n.Fun.(type) {
					case *ast.Ident:
						name = fn.Name
					case *ast.SelectorExpr:
						name = fn.Sel.Name
					}
					if (name == "add" || name == "field") && len(n.Args) >= 2 {
						note(fset, n.Args[1])
					}
				case *ast.FuncDecl:
					if ruleFuncs[n.Name.Name] && n.Body != nil {
						ast.Inspect(n.Body, func(m ast.Node) bool {
							if r, ok := m.(*ast.ReturnStmt); ok {
								for _, e := range r.Results {
									note(fset, e)
								}
							}
							return true
						})
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return rules
}

// ruleDescription is the spec's description of a 400's rule.
func ruleDescription(t *testing.T) string {
	t.Helper()
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	vp := spec.Components.Schemas["ValidationProblem"]
	if vp == nil || vp.Value == nil {
		t.Fatal("no ValidationProblem schema")
	}
	var desc string
	for _, s := range vp.Value.AllOf {
		if e := s.Value.Properties["errors"]; e != nil && e.Value.Items != nil {
			if r := e.Value.Items.Value.Properties["rule"]; r != nil {
				desc = r.Value.Description
			}
		}
	}
	if desc == "" {
		t.Fatal("the ValidationProblem's rule has no description")
	}
	return desc
}

// ADR-0004/0025: the spec's rule list names every rule a 400 can carry that isn't a JSON Schema keyword, so a client
// knows each one.
func TestSpecNamesEveryRule(t *testing.T) {
	desc := ruleDescription(t)
	rules := emittedRules(t, ".", filepath.Join("..", "services"), filepath.Join("..", "domain"))
	for _, want := range []string{"parse", "trailingData", "read", "invalid", "nonEmpty", "ianaZone", "pattern", "contrast"} {
		if _, ok := rules[want]; !ok {
			t.Fatalf("the scan missed %q (found %v): it no longer sees the code's rules", want, rules)
		}
	}
	for rule, at := range rules {
		if !schemaKeywords[rule] && !strings.Contains(desc, strconv.Quote(rule)) {
			t.Errorf("rule %q (%s) is not in the spec's rule list", rule, at)
		}
	}
}

// A rule kin-openapi produces (a schema error's keyword) reaches a 400 only as a JSON Schema keyword or a rule the
// spec names: the code's own rules are checked above, kin's can't be listed, so the mapping is.
func TestSchemaRuleIsAlwaysNamed(t *testing.T) {
	desc := ruleDescription(t)
	for _, field := range []string{
		"", "properties", "nullable", "$ref", "$dynamicRef", "discriminator", "readOnly", "writeOnly", "x-anything",
		"dependentRequired", "maxLength", "additionalProperties", "type",
	} {
		rule := api.SchemaRule(field)
		if !schemaKeywords[rule] && !strings.Contains(desc, strconv.Quote(rule)) {
			t.Errorf("SchemaRule(%q) = %q: neither a keyword nor in the spec's rule list", field, rule)
		}
	}
	for field, want := range map[string]string{"nullable": "type", "properties": "additionalProperties", "": "invalid"} {
		if got := api.SchemaRule(field); got != want {
			t.Errorf("SchemaRule(%q) = %q, want %q", field, got, want)
		}
	}
}
