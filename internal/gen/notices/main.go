// Command notices writes THIRD_PARTY_NOTICES (ADR-0031): the code of others that Cassetta ships, with the license and
// notice texts in full. `make notices` (part of `make gen`) runs it at the repository root; the web app's dependencies
// must be installed.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const fileName = "THIRD_PARTY_NOTICES"

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: notices <repository root>")
		os.Exit(2)
	}
	if err := run(context.Background(), os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, root string) error {
	b, err := generate(ctx, root)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, fileName), []byte(b), 0o644) //nolint:gosec // a public document
}

var toolchainLine = regexp.MustCompile(`(?m)^toolchain go(\S+)$`)

// generate returns the file for the repository at root.
func generate(ctx context.Context, root string) (string, error) {
	pkgs, err := goPackages(ctx, root)
	if err != nil {
		return "", err
	}
	modules, err := goComponents(pkgs)
	if err != nil {
		return "", err
	}
	// The version go.mod names, which the image is built with: a newer local Go must not make the file stale.
	mod, err := os.ReadFile(filepath.Join(root, "go.mod")) //nolint:gosec // the repository's own file
	if err != nil {
		return "", err
	}
	version := toolchainLine.FindSubmatch(mod)
	if version == nil {
		return "", errors.New("go.mod has no toolchain line")
	}
	cmd := exec.CommandContext(ctx, "go", "env", "GOROOT")
	cmd.Dir = root
	goroot, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env GOROOT: %w", err)
	}
	toolchain, err := goToolchain(strings.TrimSpace(string(goroot)), string(version[1]))
	if err != nil {
		return "", err
	}
	web := filepath.Join(root, "web")
	bundled, err := webPackages(ctx, web)
	if err != nil {
		return "", err
	}
	packages, err := webComponents(bundled, filepath.Join(web, "node_modules"))
	if err != nil {
		return "", err
	}
	return render(append([]component{toolchain}, modules...), packages), nil
}

const (
	head = `THIRD-PARTY NOTICES

Cassetta is distributed under the MIT license (the LICENSE file). It ships with the software below, whose license and
notice texts follow in full. A text may also name parts that Cassetta doesn't ship.

This file is generated: run "make notices" after a dependency changes (docs/adr/0031-license-and-third-party-notices.md).
`
	rule = "================================================================================\n"
)

// render writes the file: a list of the components, then every text.
func render(golang, web []component) string {
	var b strings.Builder
	b.WriteString(head)
	for _, part := range []struct {
		title string
		cs    []component
	}{{"In the server binary", golang}, {"In the web app", web}} {
		b.WriteString("\n" + part.title + ":\n\n")
		for _, c := range part.cs {
			fmt.Fprintf(&b, "- %s %s (%s)\n", c.Name, c.Version, strings.Join(c.Licenses, ", "))
		}
	}
	for _, c := range append(append([]component{}, golang...), web...) {
		for _, t := range c.Texts {
			body := strings.TrimSpace(strings.ReplaceAll(t.Body, "\r\n", "\n"))
			fmt.Fprintf(&b, "\n%s%s %s: %s\n%s\n%s\n", rule, c.Name, c.Version, t.Name, rule, body)
		}
	}
	return b.String()
}
