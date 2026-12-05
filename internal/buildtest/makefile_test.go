// Package buildtest checks the build rules in the Makefile.
package buildtest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// webFixture lays out a web/ tree whose bundle is up to date: every input is older than dist/index.html.
func webFixture(t *testing.T) string {
	t.Helper()
	web := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	files := []string{
		"package.json", "package-lock.json", "node_modules/.package-lock.json",
		"index.html", "vite.config.ts", "tsconfig.json",
		"src/main.tsx", "src/unused.ts", "src/deep/nested/util.ts", "public/robots.txt",
	}
	for _, f := range files {
		p := filepath.Join(web, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Directories last: creating their entries changed their mtimes.
	dirs := []string{"node_modules", "src/deep/nested", "src/deep", "src", "public", "."}
	for _, f := range append(files, dirs...) {
		if err := os.Chtimes(filepath.Join(web, f), old, old); err != nil {
			t.Fatal(err)
		}
	}
	dist := filepath.Join(web, "dist", "index.html")
	if err := os.MkdirAll(filepath.Dir(dist), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dist, []byte("built"), 0o600); err != nil {
		t.Fatal(err)
	}
	built := time.Now().Add(-time.Hour)
	if err := os.Chtimes(dist, built, built); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(web, old, old); err != nil { // creating dist/ changed it
		t.Fatal(err)
	}
	return web
}

// bundleUpToDate asks make (-q: run nothing) whether the bundle of web is up to date.
func bundleUpToDate(t *testing.T, web string) bool {
	t.Helper()
	makefile, err := filepath.Abs("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "make", "-q", "-f", makefile, "WEB="+web, filepath.Join(web, "dist", "index.html"))
	cmd.Dir = filepath.Dir(makefile)
	// Run as a fresh make, not as a sub-make of `make check`.
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "MAKEFLAGS=") && !strings.HasPrefix(kv, "MFLAGS=") && !strings.HasPrefix(kv, "MAKELEVEL=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return true
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return false
	default:
		t.Fatalf("make -q: %v\n%s", err, out)
		return false
	}
}

// A deleted source or public file must rebuild the bundle: the binary would otherwise embed the stale file.
func TestWebBundleRebuildsWhenAnInputIsDeleted(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	for _, f := range []string{
		"public/robots.txt", "src/unused.ts", "src/deep/nested/util.ts", // inside a listed directory
		"public", "src/deep", "vite.config.ts", "tsconfig.json", "index.html", // a whole top-level input
	} {
		t.Run(f, func(t *testing.T) {
			web := webFixture(t)
			if !bundleUpToDate(t, web) {
				t.Fatal("the fixture's bundle is not up to date before the change")
			}
			if err := os.RemoveAll(filepath.Join(web, f)); err != nil {
				t.Fatal(err)
			}
			if bundleUpToDate(t, web) {
				t.Fatalf("deleting %s left the bundle up to date", f)
			}
		})
	}
}

func TestWebBundleRebuildsWhenAnInputChanges(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	web := webFixture(t)
	now := time.Now()
	if err := os.Chtimes(filepath.Join(web, "src", "main.tsx"), now, now); err != nil {
		t.Fatal(err)
	}
	if bundleUpToDate(t, web) {
		t.Fatal("a changed source left the bundle up to date")
	}
}
