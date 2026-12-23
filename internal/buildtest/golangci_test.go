//go:build unix

package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestLintWaitsForAnotherLint: golangci-lint takes one lock per machine ($TMPDIR/golangci-lint.lock) and by default
// gives up after 5 s when another run holds it. The pre-push hook's `make check` then blocked a good push because a
// `make check` or a commit in the checkout was linting (ADR-0023: the two don't collide). The repository's config makes
// a run wait for its turn. The test holds the lock for longer than that, in a TMPDIR of its own.
func TestLintWaitsForAnotherLint(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	lock, err := os.OpenFile(filepath.Join(tmp, "golangci-lint.lock"), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // in the test's temp dir
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	const held = 8 * time.Second
	release := time.AfterFunc(held, func() { _ = lock.Close() })
	defer release.Stop()

	cmd := exec.CommandContext(t.Context(), "go", "tool", "-modfile=tools/go.mod", "golangci-lint", "run", "./internal/version/...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("golangci-lint didn't wait for the other run: %v\n%s", err, out)
	}
	if took := time.Since(start); took < held-time.Second {
		t.Errorf("golangci-lint finished after %s, while the lock was held: the test's lock isn't the one it takes", took)
	}
}

// TestLintCoversTheWebPackage: web/embed.go is formatted, linted and vetted like the other Go files, and only the
// top-level local/ (gitignored) is left out, not every path with "local/" or "web/" in it. The repository's config runs
// on a module of its own, whose files are misformatted and hold a vet error.
func TestLintCoversTheWebPackage(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	find := exec.CommandContext(t.Context(), "go", "tool", "-modfile=tools/go.mod", "-n", "golangci-lint")
	find.Dir = root
	path, err := find.Output()
	if err != nil {
		t.Fatalf("go tool -n golangci-lint: %v", err)
	}
	config, err := os.ReadFile(filepath.Join(root, ".golangci.yml")) //nolint:gosec // the repository's config
	if err != nil {
		t.Fatal(err)
	}
	module := t.TempDir()
	files := map[string]string{".golangci.yml": string(config), "go.mod": "module github.com/tilnp/cassetta\n\ngo 1.27\n"}
	for _, dir := range []string{"web", "internal/web", "internal/local", "local"} {
		files[dir+"/bad.go"] = "// Package bad is misformatted and has a vet error.\npackage bad\n\nimport \"fmt\"\n\n" +
			"func init() {\nfmt.Printf(\"%d\\n\", \"x\")\n}\n"
	}
	for name, data := range files {
		writeIn(t, module, name, []byte(data))
	}
	golangci := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), strings.TrimSpace(string(path)), args...) //nolint:gosec // the pinned linter
		cmd.Dir = module
		cmd.Env = append(os.Environ(), "GOWORK=off")
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Errorf("golangci-lint %s passed:\n%s", strings.Join(args, " "), out)
		}
		return string(out)
	}
	formatted := golangci("fmt", "--diff")
	linted := golangci("run", "./web", "./internal/...", "./local")
	for _, dir := range []string{"web", "internal/web", "internal/local"} {
		if !strings.Contains(formatted, "+++ "+dir+"/bad.go") {
			t.Errorf("the format check skips %s:\n%s", dir, formatted)
		}
		if !strings.Contains(linted, "\n"+dir+"/bad.go:7:") && !strings.HasPrefix(linted, dir+"/bad.go:7:") {
			t.Errorf("the linters skip %s:\n%s", dir, linted)
		}
	}
	for what, out := range map[string]string{"format check": formatted, "linters": linted} {
		if strings.Contains(strings.ReplaceAll(out, "internal/local/", ""), "local/bad.go") {
			t.Errorf("the %s covers the gitignored local/:\n%s", what, out)
		}
	}

	out, code := makeIn(t, webFixture(t), "-n", "go-lint", "go-test")
	if code != 0 {
		t.Fatalf("make -n go-lint go-test: exit %d\n%s", code, out)
	}
	for _, want := range []string{"golangci-lint run ./cmd/... ./internal/... ./web\n", "-count=1 ./cmd/... ./internal/... ./web\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("make runs\n%s\nwant %q in it", out, want)
		}
	}
}
