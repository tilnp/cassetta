package archtest_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/archtest"
)

const m = archtest.Module

// TestModuleFollowsLayerRules is the architecture test of ADR-0002: it runs the rules over the real module.
func TestModuleFollowsLayerRules(t *testing.T) {
	pkgs := listModule(t)
	if len(pkgs) == 0 {
		t.Fatal("go list returned no packages")
	}
	if v := archtest.Check(pkgs); len(v) > 0 {
		for _, x := range v {
			t.Error(x)
		}
	}
}

// listModule runs `go list -json` over the module's own packages (not ./..., which reaches web/node_modules).
func listModule(t *testing.T) []archtest.Package {
	t.Helper()
	root, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "list", "-json", "./cmd/...", "./internal/...")
	cmd.Dir = string(bytes.TrimSpace(root))
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Fatalf("go list: %v\n%s", err, ee.Stderr)
		}
		t.Fatalf("go list: %v", err)
	}
	var pkgs []archtest.Package
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p archtest.Package
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("decode go list output: %v", err)
		}
		pkgs = append(pkgs, p)
	}
	return pkgs
}

func TestCheckReportsEachBrokenRule(t *testing.T) {
	cases := []struct {
		name string
		pkg  archtest.Package
		rule string
	}{
		{
			name: "domain imports services",
			pkg: archtest.Package{
				ImportPath: m + "/internal/domain/keys", Imports: []string{m + "/internal/services/stats"},
				Deps: []string{m + "/internal/services/stats"},
			},
			rule: archtest.RuleDomainPure,
		},
		{
			name: "domain reaches the module only transitively",
			pkg: archtest.Package{
				ImportPath: m + "/internal/domain/keys", Imports: []string{m + "/internal/domain/credits"},
				Deps: []string{m + "/internal/domain/credits", m + "/internal/version"},
			},
			rule: archtest.RuleDomainPure,
		},
		{
			name: "api skips services",
			pkg:  archtest.Package{ImportPath: m + "/internal/api", Imports: []string{m + "/internal/persistence"}},
			rule: archtest.RuleAPISkipsServices,
		},
		{
			name: "api subpackage reaches sqlite",
			pkg: archtest.Package{
				ImportPath: m + "/internal/api/spa", Imports: []string{m + "/internal/persistence/sqlite"},
			},
			rule: archtest.RuleAPISkipsServices,
		},
		{
			name: "services imports api",
			pkg:  archtest.Package{ImportPath: m + "/internal/services/health", Imports: []string{m + "/internal/api"}},
			rule: archtest.RuleServicesUpward,
		},
		{
			name: "services imports sqlite",
			pkg: archtest.Package{
				ImportPath: m + "/internal/services", Imports: []string{m + "/internal/persistence/sqlite"},
			},
			rule: archtest.RuleServicesUpward,
		},
		{
			name: "persistence interfaces import services",
			pkg: archtest.Package{
				ImportPath: m + "/internal/persistence", Imports: []string{m + "/internal/services/health"},
			},
			rule: archtest.RulePersistenceUpward,
		},
		{
			name: "persistence interfaces import their implementation",
			pkg: archtest.Package{
				ImportPath: m + "/internal/persistence", Imports: []string{m + "/internal/persistence/sqlite"},
			},
			rule: archtest.RulePersistenceUpward,
		},
		{
			name: "sqlite imports services",
			pkg: archtest.Package{
				ImportPath: m + "/internal/persistence/sqlite", Imports: []string{m + "/internal/services"},
			},
			rule: archtest.RuleSQLiteUpward,
		},
		{
			name: "sqlite imports api",
			pkg: archtest.Package{
				ImportPath: m + "/internal/persistence/sqlite/migrations", Imports: []string{m + "/internal/api"},
			},
			rule: archtest.RuleSQLiteUpward,
		},
		{
			name: "another internal package imports sqlite",
			pkg: archtest.Package{
				ImportPath: m + "/internal/lbclient", Imports: []string{m + "/internal/persistence/sqlite"},
			},
			rule: archtest.RuleSQLiteOnlyFromCmd,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := archtest.Check([]archtest.Package{tc.pkg})
			if !slices.ContainsFunc(got, func(v archtest.Violation) bool { return v.Rule == tc.rule }) {
				t.Fatalf("Check = %v, want a %s violation", got, tc.rule)
			}
		})
	}
}

func TestCheckAllowsTheIntendedDirections(t *testing.T) {
	pkgs := []archtest.Package{
		{ImportPath: m + "/cmd/cassetta", Imports: []string{
			m + "/internal/api", m + "/internal/services", m + "/internal/persistence/sqlite",
		}},
		{ImportPath: m + "/internal/api", Imports: []string{
			m + "/internal/services/health", m + "/internal/domain/errs", "net/http", "github.com/getkin/kin-openapi/openapi3",
		}},
		{ImportPath: m + "/internal/services/health", Imports: []string{m + "/internal/persistence", m + "/internal/domain"}},
		{ImportPath: m + "/internal/persistence", Imports: []string{m + "/internal/domain"}},
		{ImportPath: m + "/internal/persistence/sqlite", Imports: []string{
			m + "/internal/persistence", m + "/internal/domain", m + "/internal/persistence/sqlite/migrations",
		}},
		{
			ImportPath: m + "/internal/domain/resolve",
			Imports:    []string{m + "/internal/domain/keys", "golang.org/x/text/unicode/norm"},
			Deps:       []string{m + "/internal/domain/keys", "golang.org/x/text/unicode/norm", "strings"},
		},
	}
	if v := archtest.Check(pkgs); len(v) > 0 {
		t.Fatalf("Check = %v, want no violations", v)
	}
}
