package buildtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

type issueForm struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Labels      []string `yaml:"labels"`
	Body        []struct {
		Type       string `yaml:"type"`
		ID         string `yaml:"id"`
		Attributes struct {
			Label   string `yaml:"label"`
			Value   string `yaml:"value"`
			Options []any  `yaml:"options"`
		} `yaml:"attributes"`
	} `yaml:"body"`
}

// formProblems checks what GitHub requires of an issue form; it drops a form that breaks a rule without telling anybody.
func formProblems(data []byte) []string {
	var f issueForm
	if err := yaml.Unmarshal(data, &f); err != nil {
		return []string{"not YAML: " + err.Error()}
	}
	var out []string
	if f.Name == "" || f.Description == "" {
		out = append(out, "no name or description")
	}
	ids, inputs := map[string]bool{}, 0
	for _, b := range f.Body {
		switch b.Type {
		case "markdown":
			if b.Attributes.Value == "" {
				out = append(out, "markdown without a value")
			}
			continue
		case "textarea", "input":
		case "dropdown", "checkboxes":
			if len(b.Attributes.Options) == 0 {
				out = append(out, b.Type+" without options")
			}
		default:
			out = append(out, "unknown type "+b.Type)
		}
		inputs++
		if b.Attributes.Label == "" {
			out = append(out, b.Type+" without a label")
		}
		if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(b.ID) || ids[b.ID] {
			out = append(out, "missing, invalid or repeated id "+b.ID)
		}
		ids[b.ID] = true
	}
	if inputs == 0 {
		out = append(out, "no field to fill in")
	}
	return out
}

func TestIssueForms(t *testing.T) {
	files, err := filepath.Glob("../../.github/ISSUE_TEMPLATE/*")
	if err != nil {
		t.Fatal(err)
	}
	forms := 0
	for _, file := range files {
		if filepath.Base(file) == "config.yml" {
			continue
		}
		forms++
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Ext(file) != ".yml" {
			t.Errorf("%s: not a .yml form", file)
		}
		for _, p := range formProblems(data) {
			t.Errorf("%s: %s", file, p)
		}
	}
	if forms != 2 {
		t.Errorf("%d issue forms, want the bug and the feature form", forms)
	}
}

func TestFormProblems(t *testing.T) {
	const head = "name: a\ndescription: b\nbody:\n"
	for name, tc := range map[string]struct{ form, want string }{
		"not YAML":     {"name: [", "not YAML"},
		"no name":      {"description: b\nbody:\n- {type: input, id: x, attributes: {label: l}}", "no name"},
		"no fields":    {head + "- {type: markdown, attributes: {value: hi}}", "no field"},
		"unknown type": {head + "- {type: text, id: x, attributes: {label: l}}", "unknown type"},
		"no label":     {head + "- {type: input, id: x}", "without a label"},
		"no options":   {head + "- {type: dropdown, id: x, attributes: {label: l}}", "without options"},
		"repeated id":  {head + "- {type: input, id: x, attributes: {label: l}}\n- {type: input, id: x, attributes: {label: m}}", "repeated id"},
	} {
		if got := strings.Join(formProblems([]byte(tc.form)), "; "); !strings.Contains(got, tc.want) {
			t.Errorf("%s: problems %q, want %q", name, got, tc.want)
		}
	}
}

// TestIssueChooser: a weakness is reported in private, so the chooser leads there and offers no empty issue.
func TestIssueChooser(t *testing.T) {
	data, err := os.ReadFile("../../.github/ISSUE_TEMPLATE/config.yml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Blank *bool `yaml:"blank_issues_enabled"`
		Links []struct {
			Name  string `yaml:"name"`
			URL   string `yaml:"url"`
			About string `yaml:"about"`
		} `yaml:"contact_links"`
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	if c.Blank == nil || *c.Blank {
		t.Error("blank issues are enabled")
	}
	private := false
	for _, l := range c.Links {
		if l.Name == "" || l.URL == "" || l.About == "" {
			t.Errorf("contact link %+v lacks a name, a URL or an about", l)
		}
		private = private || strings.HasSuffix(l.URL, "/security/advisories/new")
	}
	if !private {
		t.Error("no contact link to private vulnerability reporting")
	}
}

// TestDependabot: it proposes new actions and base images once a month, in one pull request each (owner, 2026-12-24). Go and npm
// dependencies need make notices (ADR-0031), and a new Go or Node version changes several files, so they stay manual.
func TestDependabot(t *testing.T) {
	var c struct {
		Version int `yaml:"version"`
		Updates []struct {
			Ecosystem string `yaml:"package-ecosystem"`
			Directory string `yaml:"directory"`
			Schedule  struct {
				Interval string `yaml:"interval"`
			} `yaml:"schedule"`
			Groups map[string]struct {
				Patterns []string `yaml:"patterns"`
			} `yaml:"groups"`
			Ignore []struct {
				Name  string   `yaml:"dependency-name"`
				Types []string `yaml:"update-types"`
			} `yaml:"ignore"`
			Commit struct {
				Prefix  string `yaml:"prefix"`
				Include string `yaml:"include"`
			} `yaml:"commit-message"`
		} `yaml:"updates"`
	}
	if err := yaml.Unmarshal([]byte(readRepoFile(t, ".github/dependabot.yml")), &c); err != nil {
		t.Fatal(err)
	}
	var ecosystems []string
	for _, u := range c.Updates {
		ecosystems = append(ecosystems, u.Ecosystem)
		if u.Directory != "/" || u.Schedule.Interval != "monthly" || u.Commit.Prefix != "build" || u.Commit.Include != "scope" {
			t.Errorf("%s: %+v, want the root, monthly, and commits as build(deps): …", u.Ecosystem, u)
		}
		if len(u.Groups) != 1 {
			t.Errorf("%s: %d groups, want one pull request for all", u.Ecosystem, len(u.Groups))
		}
		for name, g := range u.Groups {
			if len(g.Patterns) != 1 || g.Patterns[0] != "*" {
				t.Errorf("%s: the group %s has the patterns %q, want all", u.Ecosystem, name, g.Patterns)
			}
		}
		if u.Ecosystem != "docker" {
			continue
		}
		ignored := map[string]string{}
		for _, i := range u.Ignore {
			ignored[i.Name] = strings.Join(i.Types, " ")
		}
		const versions = "version-update:semver-major version-update:semver-minor version-update:semver-patch"
		if ignored["golang"] != versions || ignored["node"] != versions || len(ignored) != 2 {
			t.Errorf("docker ignores %q, want the versions of golang and node", ignored)
		}
	}
	if got := strings.Join(ecosystems, " "); c.Version != 2 || got != "github-actions docker" {
		t.Errorf("version %d for %q, want 2 for github-actions and docker", c.Version, got)
	}
}
