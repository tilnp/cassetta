package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func toolFiles(mit string) map[string]string {
	return map[string]string{
		"rolldown/package.json": `{"name":"rolldown","version":"1.0.0"}`, "rolldown/LICENSE": mit,
		"rolldown/THIRD-PARTY-LICENSE": "The following MIT license applies to parts:\n\n" + mit,
		"tailwindcss/package.json":     `{"name":"tailwindcss","version":"4.0.0"}`, "tailwindcss/LICENSE": mit,
		"vite/package.json": `{"name":"vite","version":"8.0.0","text":"not a license"}`,
		"vite/LICENSE.md":   mit + "\n# Licenses of bundled dependencies\n\nMozilla Public License 2.0\n",
	}
}

func TestWebComponents(t *testing.T) {
	mit, isc := readLicense(t, "MIT"), readLicense(t, "ISC")
	modules := writeFiles(t, toolFiles(mit))
	got, err := webComponents([]webPackage{{"react", "19.0.0", mit}, {"@scope/a", "1.0.0", isc}}, modules)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range got {
		names = append(names, c.Name+" "+c.Version+" "+strings.Join(c.Licenses, "+"))
	}
	want := []string{
		"@scope/a 1.0.0 ISC", "react 19.0.0 MIT", "rolldown 1.0.0 MIT", "tailwindcss 4.0.0 MIT", "vite 8.0.0 MIT",
	}
	if !slices.Equal(names, want) {
		t.Errorf("components = %q, want %q", names, want)
	}
	if texts := got[2].Texts; len(texts) != 2 || texts[1].Name != "THIRD-PARTY-LICENSE" || !strings.Contains(texts[1].Body, "applies to parts") {
		t.Errorf("rolldown's texts = %+v, want its license and its third-party list", texts)
	}
	if body := got[4].Texts[0].Body; strings.Contains(body, "bundled dependencies") || !strings.HasPrefix(body, mit) {
		t.Errorf("vite's text isn't its own license alone: %q", body)
	}
}

func TestWebComponentsRefuse(t *testing.T) {
	mit := readLicense(t, "MIT")
	react := []webPackage{{"react", "19.0.0", mit}}
	for _, c := range []struct {
		name   string
		pkgs   []webPackage
		change map[string]string // of the tools' files; "" leaves the file out
		want   string
	}{
		{"an empty list", nil, nil, "no package"},
		{"no license text", []webPackage{{"react", "19.0.0", ""}}, nil, "react 19.0.0: no license text"},
		{"not allowed", []webPackage{{"react", "19.0.0", readLicense(t, "GPL-3.0")}}, nil, "react 19.0.0: terms"},
		{"a tool isn't installed", react, map[string]string{"vite/package.json": ""}, "vite: "},
		{"a tool without a license", react, map[string]string{"tailwindcss/LICENSE": ""}, "tailwindcss: no license text"},
		{"a tool that changed its license", react, map[string]string{"rolldown/LICENSE": "All rights reserved."}, "rolldown 1.0.0: "},
		{"no third-party list", react, map[string]string{"rolldown/THIRD-PARTY-LICENSE": ""}, "rolldown: "},
		{"a third-party part not allowed", react, map[string]string{"rolldown/THIRD-PARTY-LICENSE": mit + readLicense(t, "GPL-3.0")}, "rolldown 1.0.0: THIRD-PARTY-LICENSE: terms"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := toolFiles(mit)
			for name, body := range c.change {
				if files[name] = body; body == "" {
					delete(files, name)
				}
			}
			if _, err := webComponents(c.pkgs, writeFiles(t, files)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %v, want %q in it", err, c.want)
			}
		})
	}
}

// TestShippedWebPackages builds the real bundle: every runtime dependency the app imports is listed.
func TestShippedWebPackages(t *testing.T) {
	web := filepath.Join("..", "..", "..", "web")
	pkgs, err := webPackages(t.Context(), web)
	if err != nil {
		t.Fatal(err)
	}
	got, err := webComponents(pkgs, filepath.Join(web, "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"@tanstack/react-query", "openapi-fetch", "react", "react-dom", "react-router", "tailwindcss"} {
		if !slices.ContainsFunc(got, func(c component) bool { return c.Name == name }) {
			t.Errorf("%s isn't listed", name)
		}
	}
	if slices.ContainsFunc(got, func(c component) bool { return c.Name == "vitest" }) {
		t.Error("vitest, a test tool, is listed")
	}
}
