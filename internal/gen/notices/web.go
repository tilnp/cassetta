package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// webPackage is a package of Vite's license list (build.license): one with modules in the bundle's JavaScript.
type webPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Text    string `json:"text"` // its license file; empty when it has none
}

// buildScript builds the web app into a directory outside the checkout, as `npm run build` does, with the list of the
// packages the bundler put into it.
const buildScript = `import { build } from "vite";
await build({ logLevel: "error", build: { outDir: process.argv[1], emptyOutDir: true, license: { fileName: "licenses.json" } } });`

// webPackages builds the bundle of web and returns its packages.
func webPackages(ctx context.Context, web string) ([]webPackage, error) {
	out, err := os.MkdirTemp("", "cassetta-notices-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(out) }()
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", buildScript, out) //nolint:gosec // a fixed script
	cmd.Dir = web
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("building the web bundle: %w: %s", err, output.String())
	}
	b, err := os.ReadFile(filepath.Join(out, "licenses.json")) //nolint:gosec // written by the build above
	if err != nil {
		return nil, fmt.Errorf("the bundler's license list: %w", err)
	}
	var pkgs []webPackage
	if err := json.Unmarshal(b, &pkgs); err != nil {
		return nil, fmt.Errorf("the bundler's license list: %w", err)
	}
	return pkgs, nil
}

// buildTools put code of their own into the bundle, which the bundler's list leaves out: Tailwind its base styles, Vite
// and Rolldown (the bundler Vite runs) the helpers around the modules.
var buildTools = []string{"rolldown", "tailwindcss", "vite"}

// bundledLicenses starts the part of a tool's license file about what the tool itself is built from (Vite's), none of
// which gets into the bundle.
const bundledLicenses = "\n# Licenses of bundled dependencies"

// toolLists are files with the licenses of what a tool's own code derives from. Rolldown's helpers get into the bundle, and
// its license points to the list, so the list goes in whole (owner, 2026-12-24).
var toolLists = map[string]string{"rolldown": "THIRD-PARTY-LICENSE"}

// webComponents are the bundle's packages and the build tools, the latter read from modules (node_modules), sorted.
func webComponents(pkgs []webPackage, modules string) ([]component, error) {
	if len(pkgs) == 0 {
		return nil, errors.New("the bundler lists no package")
	}
	pkgs = slices.Clone(pkgs)
	derived := map[string]text{}
	for _, name := range buildTools {
		p, err := readTool(filepath.Join(modules, name))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		pkgs = append(pkgs, p)
		if list := toolLists[name]; list != "" {
			b, err := os.ReadFile(filepath.Join(modules, name, list)) //nolint:gosec // a dependency's own file
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if _, err := classify(string(b)); err != nil {
				return nil, fmt.Errorf("%s %s: %s: %w", name, p.Version, list, err)
			}
			derived[name] = text{Name: list, Body: string(b)}
		}
	}
	var out []component
	for _, p := range pkgs {
		ids, err := classify(p.Text)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", p.Name, p.Version, err)
		}
		texts := []text{{Name: "LICENSE", Body: p.Text}}
		if list, ok := derived[p.Name]; ok {
			texts = append(texts, list)
		}
		out = append(out, component{Name: p.Name, Version: p.Version, Licenses: ids, Texts: texts})
	}
	slices.SortFunc(out, func(a, b component) int {
		return strings.Compare(a.Name+"@"+a.Version, b.Name+"@"+b.Version)
	})
	return out, nil
}

// readTool reads an npm package's name, version and license file from its directory.
func readTool(dir string) (webPackage, error) {
	b, err := os.ReadFile(filepath.Join(dir, "package.json")) //nolint:gosec // a dependency's own file
	if err != nil {
		return webPackage{}, err
	}
	var p webPackage
	if err := json.Unmarshal(b, &p); err != nil {
		return webPackage{}, fmt.Errorf("package.json: %w", err)
	}
	p.Text = ""
	for _, name := range []string{"LICENSE", "LICENSE.md"} {
		b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // a dependency's own file
		if errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return webPackage{}, err
		}
		p.Text, _, _ = strings.Cut(string(b), bundledLicenses)
		return p, nil
	}
	return webPackage{}, errNoText
}
