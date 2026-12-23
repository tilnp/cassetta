// Package archtest checks the layer rules of ADR-0002 over a package → imports map, so the rules can be tested
// with fixture maps as well as against the real module (built from `go list -json`).
//
//	internal/api → internal/services → internal/persistence (interfaces) ← internal/persistence/sqlite
//
// Only the composition root (cmd/…) wires the SQLite implementation in. Packages under internal/domain import no
// module package outside internal/domain. Only non-test imports count: tests may wire real implementations. Files
// behind a build tag count too: the test lists the module with and without the tags.
package archtest

import (
	"fmt"
	"slices"
	"strings"
)

// Module is the module path the rules apply to.
const Module = "github.com/tilnp/cassetta"

// Package is one package of the module as `go list -json` reports it.
type Package struct {
	ImportPath string
	Imports    []string // direct, non-test imports
	Deps       []string // transitive, non-test dependencies
}

// Violation is one broken rule.
type Violation struct {
	Rule    string
	Package string
	Imports string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s: %s imports %s", v.Rule, v.Package, v.Imports)
}

const (
	pathAPI         = Module + "/internal/api"
	pathServices    = Module + "/internal/services"
	pathPersistence = Module + "/internal/persistence"
	pathSQLite      = Module + "/internal/persistence/sqlite"
	pathDomain      = Module + "/internal/domain"
	pathCmd         = Module + "/cmd"
)

// Rule names, as reported in violations.
const (
	RuleDomainPure        = "domain-imports-only-domain"
	RuleAPISkipsServices  = "api-must-not-import-persistence"
	RuleServicesUpward    = "services-must-not-import-api-or-sqlite"
	RulePersistenceUpward = "persistence-must-not-import-api-services-or-sqlite"
	RuleSQLiteUpward      = "sqlite-must-not-import-api-or-services" //nolint:gosec // a rule name, not a credential
	RuleSQLiteOnlyFromCmd = "only-cmd-imports-sqlite"
)

// within reports whether path is the package root or one of its subpackages.
func within(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+"/")
}

func inModule(path string) bool { return within(path, Module) }

// importRules lists, per layer, the module packages it must not import directly. The first matching layer applies,
// so the more specific persistence/sqlite comes before persistence.
var importRules = []struct {
	rule, layer string
	forbidden   []string
}{
	{RuleAPISkipsServices, pathAPI, []string{pathPersistence}},
	{RuleServicesUpward, pathServices, []string{pathAPI, pathSQLite}},
	{RuleSQLiteUpward, pathSQLite, []string{pathAPI, pathServices}},
	{RulePersistenceUpward, pathPersistence, []string{pathAPI, pathServices, pathSQLite}},
}

// Check returns every violation of the layer rules, sorted for stable output.
func Check(pkgs []Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		out = append(out, checkDomain(p)...)
		out = append(out, checkImports(p)...)
	}
	slices.SortFunc(out, func(a, b Violation) int { return strings.Compare(a.String(), b.String()) })
	return slices.Compact(out)
}

// checkDomain is transitive: a domain package must not reach the rest of the module through anything.
func checkDomain(p Package) []Violation {
	if !within(p.ImportPath, pathDomain) {
		return nil
	}
	var out []Violation
	for _, d := range p.Deps {
		if inModule(d) && !within(d, pathDomain) {
			out = append(out, Violation{RuleDomainPure, p.ImportPath, d})
		}
	}
	return out
}

func checkImports(p Package) []Violation {
	var out []Violation
	for _, imp := range p.Imports {
		if within(imp, pathSQLite) && !within(p.ImportPath, pathSQLite) && !within(p.ImportPath, pathCmd) {
			out = append(out, Violation{RuleSQLiteOnlyFromCmd, p.ImportPath, imp})
		}
		for _, r := range importRules {
			if !within(p.ImportPath, r.layer) {
				continue
			}
			if slices.ContainsFunc(r.forbidden, func(f string) bool { return within(imp, f) }) {
				out = append(out, Violation{r.rule, p.ImportPath, imp})
			}
			break
		}
	}
	return out
}
