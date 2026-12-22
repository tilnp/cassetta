//go:build unix

package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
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
