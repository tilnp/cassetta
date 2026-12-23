package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMakefileGoBuildsWriteToBin: build output goes only to the gitignored bin/ (owner decision, 2026-12-07: a
// `go build ./cmd/...` at the root once wrote ./cassetta, and it was committed). Every `go build` of the Makefile
// names `-o bin/`, `make go-build` compiles every package that way, and ./cassetta stays ignored.
func TestMakefileGoBuildsWriteToBin(t *testing.T) {
	makefile, err := filepath.Abs("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(makefile) //nolint:gosec // the repository's Makefile
	if err != nil {
		t.Fatal(err)
	}
	builds := 0
	for i, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "\t") && strings.Contains(line, "go build") {
			builds++
			if !strings.Contains(line, " -o bin/") {
				t.Errorf("Makefile:%d: a go build without -o bin/: %s", i+1, strings.TrimSpace(line))
			}
		}
	}
	if builds < 3 { // build, e2e-bin, go-build
		t.Errorf("the Makefile has %d go build recipe lines, want at least 3", builds)
	}

	// What make runs: the targets that build Go, with the web bundle up to date.
	out, code := makeIn(t, webFixture(t), "-n", "go-build", "build", "e2e-bin")
	if code != 0 {
		t.Fatalf("make -n: exit %d\n%s", code, out)
	}
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "go build") {
			lines = append(lines, line)
			if !strings.Contains(line, " -o bin/") {
				t.Errorf("make runs a go build without -o bin/: %s", line)
			}
		}
	}
	if len(lines) != 3 || !strings.Contains(lines[0], "go build -o bin/ ./cmd/... ./internal/... ./web") {
		t.Errorf("make -n go-build build e2e-bin runs:\n%s\nwant go-build to compile ./cmd/... ./internal/... ./web into bin/",
			strings.Join(lines, "\n"))
	}

	// check-ignore prints the paths the repository's ignore rules match, tracked or not (--no-index).
	cmd := exec.CommandContext(t.Context(), "git", "check-ignore", "--no-index", "cassetta", "bin/cassetta")
	cmd.Dir = filepath.Dir(makefile)
	cmd.Env = isolatedEnv()
	if out, err := cmd.CombinedOutput(); string(out) != "cassetta\nbin/cassetta\n" {
		t.Errorf("git check-ignore cassetta bin/cassetta: %v %q; want both ignored", err, out)
	}
}
