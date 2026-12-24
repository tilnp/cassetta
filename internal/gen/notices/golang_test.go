package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeFiles writes files (slash paths) into a new directory and returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// pkg is a package of module path at root, in its directory dir.
func pkg(path, root, dir string) goPackage {
	p := goPackage{Dir: filepath.Join(root, filepath.FromSlash(dir))}
	p.Module = &struct {
		Path, Version, Dir string
		Main               bool
	}{Path: path, Version: "v1.2.3", Dir: root}
	return p
}

func textNames(c component) []string {
	var names []string
	for _, x := range c.Texts {
		names = append(names, x.Name)
	}
	return names
}

func TestGoComponents(t *testing.T) {
	mit, apache, bsd := readLicense(t, "MIT"), readLicense(t, "Apache-2.0"), readLicense(t, "BSD-3-Clause")
	b := writeFiles(t, map[string]string{
		"LICENSE": apache, "NOTICE": "Example, by its authors.", "PATENTS": "A grant.", "README.md": "no license here",
		"license.go": "package b", "linked/LICENSE.txt": mit, "linked/deep/x.go": "package deep",
		"unlinked/LICENSE": readLicense(t, "GPL-3.0"),
	})
	a := writeFiles(t, map[string]string{"COPYING": bsd})
	main := pkg("example.org/main", t.TempDir(), ".") // no license file, and none needed
	main.Module.Main = true
	got, err := goComponents([]goPackage{
		{Standard: true}, main, pkg("example.org/b", b, "linked/deep"), pkg("example.org/b", b, "."), pkg("example.org/a", a, "."),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "example.org/a" || got[1].Name != "example.org/b" || got[1].Version != "v1.2.3" {
		t.Fatalf("components = %+v, want a and b", got)
	}
	if want := []string{"LICENSE", "NOTICE", "PATENTS", "linked/LICENSE.txt"}; !slices.Equal(textNames(got[1]), want) {
		t.Errorf("b's texts = %v, want %v", textNames(got[1]), want)
	}
	if want := []string{"Apache-2.0", "MIT"}; !slices.Equal(got[1].Licenses, want) {
		t.Errorf("b's licenses = %v, want %v", got[1].Licenses, want)
	}
	if got[1].Texts[0].Body != apache {
		t.Error("b's license isn't passed on whole")
	}
}

func TestGoComponentsRefuse(t *testing.T) {
	mit, gpl := readLicense(t, "MIT"), readLicense(t, "GPL-3.0")
	for name, files := range map[string]map[string]string{
		"no license file":                   {"README.md": mit},
		"only a notice":                     {"NOTICE": "Example, by its authors."},
		"an empty license":                  {"LICENSE": ""},
		"a license that isn't allowed":      {"LICENSE": gpl},
		"one of two isn't allowed":          {"LICENSE": mit, "LICENSE-DOCS": gpl},
		"a notice with other terms":         {"LICENSE": mit, "NOTICE": "Parts: GNU General Public License."},
		"a linked directory of its own":     {"LICENSE": mit, "linked/LICENSE": gpl},
		"a list only modernc.org may have":  {"LICENSE": mit, "LICENSE-3RD-PARTY.md": gpl},
		"a logo file only modernc.org has":  {"LICENSE": mit, "LICENSE-LOGO": "https://example.org/logo.png"},
		"a text that isn't a known license": {"LICENSE": "All rights reserved."},
	} {
		t.Run(name, func(t *testing.T) {
			root := writeFiles(t, files)
			if err := os.MkdirAll(filepath.Join(root, "linked"), 0o750); err != nil {
				t.Fatal(err)
			}
			_, err := goComponents([]goPackage{pkg("example.org/a", root, "linked")})
			if err == nil || !strings.Contains(err.Error(), "example.org/a v1.2.3") {
				t.Errorf("error = %v, want one naming example.org/a v1.2.3", err)
			}
		})
	}
}

// TestShippedGoModules runs the collection over the real binary: known modules with a special case each are there, and
// what only tests or tools use isn't.
func TestShippedGoModules(t *testing.T) {
	pkgs, err := goPackages(t.Context(), filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	got, err := goComponents(pkgs)
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string][]string{}
	for _, c := range got {
		texts[c.Name] = textNames(c)
	}
	for name, want := range map[string][]string{
		"modernc.org/sqlite":        {"LICENSE", "LICENSE-3RD-PARTY.md", "LICENSE-SQLITE", "LICENSE-SQLITE_VEC"},
		"modernc.org/memory":        {"LICENSE", "LICENSE-GO", "LICENSE-MMAP-GO"},
		"go.yaml.in/yaml/v4":        {"LICENSE", "NOTICE"},
		"golang.org/x/crypto":       {"LICENSE", "PATENTS"},
		"go.uber.org/multierr":      {"LICENSE.txt"},
		"pgregory.net/rapid":        nil,
		"github.com/tilnp/cassetta": nil,
	} {
		if !slices.Equal(texts[name], want) {
			t.Errorf("%s: texts = %v, want %v", name, texts[name], want)
		}
	}
}

func TestGoToolchain(t *testing.T) {
	root := writeFiles(t, map[string]string{"LICENSE": readLicense(t, "BSD-3-Clause"), "PATENTS": "A grant."})
	got, err := goToolchain(root, "go1.99.0")
	if err != nil || got.Version != "go1.99.0" || !slices.Equal(textNames(got), []string{"LICENSE", "PATENTS"}) {
		t.Errorf("goToolchain = %+v, %v", got, err)
	}
	if _, err := goToolchain(t.TempDir(), "go1.99.0"); !errors.Is(err, errNoText) {
		t.Errorf("without a license: %v, want errNoText", err)
	}
}
