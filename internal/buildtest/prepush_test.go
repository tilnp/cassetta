package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPrePushHook: .githooks/pre-push runs `make check` at the repository root and blocks the push when it fails
// (owner decision, 2026-12-06). A stub `make` on PATH stands in for the real gate.
func TestPrePushHook(t *testing.T) {
	hook, err := filepath.Abs(filepath.Join("..", "..", ".githooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(hook)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("%s is not executable", hook)
	}
	for _, c := range []struct {
		name     string
		makeExit string
		wantErr  bool
	}{
		{"a green check allows the push", "0", false},
		{"a red check blocks the push", "2", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo, stubs := t.TempDir(), t.TempDir()
			if out, err := exec.CommandContext(t.Context(), "git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
				t.Fatalf("git init: %v\n%s", err, out)
			}
			calls := filepath.Join(stubs, "calls")
			stub := "#!/usr/bin/env bash\necho \"$PWD $*\" >> " + calls + "\nexit " + c.makeExit + "\n"
			if err := os.WriteFile(filepath.Join(stubs, "make"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable test stub
				t.Fatal(err)
			}
			sub := filepath.Join(repo, "sub")
			if err := os.Mkdir(sub, 0o750); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), hook, "origin", "git@example.invalid:x.git")
			cmd.Dir = sub
			cmd.Env = append(os.Environ(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd.Stdin = strings.NewReader("refs/heads/b 1111 refs/heads/b 0000\n")
			out, err := cmd.CombinedOutput()
			if (err != nil) != c.wantErr {
				t.Fatalf("hook error = %v, want error %v\n%s", err, c.wantErr, out)
			}
			if c.wantErr && !strings.Contains(string(out), "make check failed") {
				t.Errorf("a blocked push doesn't say why:\n%s", out)
			}
			got, err := os.ReadFile(calls) //nolint:gosec // a file in the test's temp dir
			if err != nil {
				t.Fatalf("make was not run: %v", err)
			}
			root, err := filepath.EvalSymlinks(repo)
			if err != nil {
				t.Fatal(err)
			}
			if want := root + " check\n"; string(got) != want {
				t.Errorf("make calls = %q, want %q", got, want)
			}
		})
	}
}
