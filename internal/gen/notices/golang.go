package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// component is something shipped: a Go module, the Go toolchain or an npm package.
type component struct {
	Name, Version string
	Licenses      []string // what its texts are, sorted
	Texts         []text
}

// text is a license or notice file, whole.
type text struct{ Name, Body string }

// goPackage is what `go list -deps -json` says about a package.
type goPackage struct {
	Dir      string
	Standard bool
	Module   *struct {
		Path, Version, Dir string
		Main               bool
	}
}

// architectures are those the image is built for; a module may be linked into one of them only.
var architectures = []string{"amd64", "arm64"}

// goPackages lists the packages linked into cmd/cassetta's release binary for every architecture.
func goPackages(ctx context.Context, root string) ([]goPackage, error) {
	var out []goPackage
	for _, arch := range architectures {
		cmd := exec.CommandContext(ctx, "go", "list", "-deps", "-json=Dir,Standard,Module", "./cmd/cassetta")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0", "GOFLAGS=")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list for %s: %w: %s", arch, err, stderr.String())
		}
		for dec := json.NewDecoder(bytes.NewReader(b)); ; {
			var p goPackage
			if err := dec.Decode(&p); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return nil, fmt.Errorf("go list for %s: %w", arch, err)
			}
			out = append(out, p)
		}
	}
	return out, nil
}

var (
	licenseName = regexp.MustCompile(`(?i)^(un)?(licen[cs]e|copying)`)
	noticeName  = regexp.MustCompile(`(?i)^(notice|patents|copyright)`)
	sourceName  = regexp.MustCompile(`(?i)\.go$`)
)

// notShipped are files that say nothing about code in the binary.
var notShipped = map[string]bool{
	"modernc.org/memory/LICENSE-LOGO": true, // where the module's logo comes from
}

// lists are files that collect the notices of what a module is made from. They also name what only its tests or its own
// tools use (an MPL-2.0 module for modernc.org/sqlite, which goPackages would report if it were linked), so they are
// passed on whole, but their terms aren't checked.
var lists = map[string]bool{
	"modernc.org/libc/LICENSE-3RD-PARTY.md":   true,
	"modernc.org/sqlite/LICENSE-3RD-PARTY.md": true,
}

// goComponents reads the license and notice files of the packages' modules, sorted by module: those at the module's root
// and in every directory from there down to a linked package, which may hold code under a license of its own.
func goComponents(pkgs []goPackage) ([]component, error) {
	type module struct {
		version, dir string
		dirs         map[string]bool
	}
	modules := map[string]*module{}
	for _, p := range pkgs {
		if p.Standard || p.Module == nil || p.Module.Main {
			continue
		}
		m := modules[p.Module.Path]
		if m == nil {
			m = &module{version: p.Module.Version, dir: p.Module.Dir, dirs: map[string]bool{}}
			modules[p.Module.Path] = m
		}
		rel, err := filepath.Rel(m.dir, p.Dir)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("%s: package directory %s is outside the module", p.Module.Path, p.Dir)
		}
		for ; rel != "."; rel = filepath.Dir(rel) {
			m.dirs[rel] = true
		}
		m.dirs["."] = true
	}
	var out []component
	for path, m := range modules {
		var dirs []string
		for d := range m.dirs {
			dirs = append(dirs, d)
		}
		c, err := readComponent(path, m.version, m.dir, dirs)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b component) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// goToolchain is the Go distribution at goroot: its runtime and standard library are in every binary it builds.
func goToolchain(goroot, version string) (component, error) {
	return readComponent("Go", version, goroot, []string{"."})
}

// readComponent reads the license and notice files in dirs (relative to root) and checks each. A component without a
// license file is an error.
func readComponent(name, version, root string, dirs []string) (component, error) {
	c := component{Name: name, Version: version}
	slices.Sort(dirs)
	for _, dir := range dirs {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			return component{}, fmt.Errorf("%s: %w", name, err)
		}
		for _, e := range entries {
			isLicense, isNotice := licenseName.MatchString(e.Name()), noticeName.MatchString(e.Name())
			file := filepath.ToSlash(filepath.Join(dir, e.Name()))
			id := name + "/" + file
			if e.IsDir() || !isLicense && !isNotice || sourceName.MatchString(e.Name()) || notShipped[id] {
				continue
			}
			b, err := os.ReadFile(filepath.Join(root, dir, e.Name())) //nolint:gosec // a dependency's own file
			if err != nil {
				return component{}, fmt.Errorf("%s: %w", name, err)
			}
			switch {
			case lists[id]:
			case isLicense:
				ids, err := classify(string(b))
				if err != nil {
					return component{}, fmt.Errorf("%s %s: %s: %w", name, version, file, err)
				}
				c.Licenses = append(c.Licenses, ids...)
			default:
				if err := checkTerms(string(b)); err != nil {
					return component{}, fmt.Errorf("%s %s: %s: %w", name, version, file, err)
				}
			}
			c.Texts = append(c.Texts, text{Name: file, Body: string(b)})
		}
	}
	if len(c.Licenses) == 0 {
		return component{}, fmt.Errorf("%s %s: %w", name, version, errNoText)
	}
	slices.Sort(c.Licenses)
	c.Licenses = slices.Compact(c.Licenses)
	return c, nil
}
