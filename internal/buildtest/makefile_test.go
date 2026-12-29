// Package buildtest checks the build rules in the Makefile.
package buildtest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// makeBundle runs make with args for the bundle of web and returns its output and exit code.
func makeBundle(t *testing.T, web string, args ...string) (string, int) {
	t.Helper()
	return makeIn(t, web, append(args, filepath.Join(web, "dist", "index.html"))...)
}

// makeIn runs make with WEB=web and args and returns its output and exit code.
func makeIn(t *testing.T, web string, args ...string) (string, int) {
	t.Helper()
	makefile, err := filepath.Abs("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	args = append([]string{"-f", makefile, "WEB=" + web}, args...)
	cmd := exec.CommandContext(t.Context(), "make", args...)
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
		return string(out), 0
	case errors.As(err, &exit):
		return string(out), exit.ExitCode()
	default:
		t.Fatalf("make: %v\n%s", err, out)
		return "", -1
	}
}

// bundleUpToDate asks make (-q: run nothing) whether the bundle of web is up to date.
func bundleUpToDate(t *testing.T, web string) bool {
	t.Helper()
	out, code := makeBundle(t, web, "-q")
	switch code {
	case 0:
		return true
	case 1:
		return false
	default:
		t.Fatalf("make -q exited %d:\n%s", code, out)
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

// make splits prerequisites on whitespace, ends them at ':', ';', '|' or '=', reads "a(b)" as an archive member, and
// expands '%', '$', '#', globs and escapes in them, so a web input whose name has such a character can't be tracked. Building the bundle must stop with a message
// naming the cause; other targets (help) keep working.
func TestWebInputWithAMakeSpecialNameIsAClearError(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	for _, name := range []string{
		"src/my component.tsx", "public/a dir/x.txt", "src/tab\tname.ts",
		"public/a:b.png", "src/a;b.ts", "src/[id].tsx", "src/x*y.ts", "src/q?.ts",
		"src/100%.ts", "src/a#b.ts", "src/a$b.ts", "src/a\\b.ts", "src/a=b.ts", "src/a|b.ts", "src/(group)/page.tsx",
	} {
		web := webFixture(t)
		p := filepath.Join(web, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, code := makeBundle(t, web, "-n")
		if code == 0 || !strings.Contains(out, "make cannot track") {
			t.Errorf("%q: make exited %d with %q, want an error that names the cause", name, code, out)
		}
		if out, code := makeIn(t, web, "help"); code != 0 {
			t.Errorf("%q: make help exited %d: %s", name, code, out)
		}
	}
}

// Names make handles are not refused.
func TestWebInputWithAnOrdinaryUnusualNameIsTracked(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	for _, name := range []string{"src/@scope/a-b_c.d+e,f.ts", "public/ünïcode-ŽŠČ.svg"} {
		web := webFixture(t)
		p := filepath.Join(web, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, code := makeBundle(t, web, "-n"); code != 0 {
			t.Errorf("%q: make exited %d: %s", name, code, out)
		}
	}
}

// make follows symlinks for mtimes, and Vite follows them into the bundle: a linked file or directory is tracked
// through its target.
func TestWebBundleRebuildsWhenASymlinkTargetChanges(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	for _, link := range []string{"src/theme.css", "public/shared"} {
		t.Run(link, func(t *testing.T) {
			web := webFixture(t)
			outside := t.TempDir()
			edited, target := filepath.Join(outside, "theme.css"), filepath.Join(outside, "theme.css")
			if link == "public/shared" {
				target = outside // a linked directory
			}
			if err := os.WriteFile(edited, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(web, link)); err != nil {
				t.Fatal(err)
			}
			old := time.Now().Add(-2 * time.Hour)
			for _, p := range []string{edited, outside, filepath.Dir(filepath.Join(web, link))} {
				if err := os.Chtimes(p, old, old); err != nil {
					t.Fatal(err)
				}
			}
			if !bundleUpToDate(t, web) {
				t.Fatal("the fixture's bundle is not up to date before the change")
			}
			now := time.Now()
			if err := os.Chtimes(edited, now, now); err != nil {
				t.Fatal(err)
			}
			if bundleUpToDate(t, web) {
				t.Fatalf("editing the target of %s left the bundle up to date", link)
			}
		})
	}
}

// TestHooksBash32BuildsForTheContainer: make hooks-bash32 runs its test binary in a Linux container, so it is built for
// Linux and the Docker server's architecture, whatever the host (macOS is what the target is for) and the caller's
// GOOS and GOARCH. A stub go and docker stand in.
func TestHooksBash32BuildsForTheContainer(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	stubs := t.TempDir()
	log := filepath.Join(stubs, "target")
	for name, body := range map[string]string{
		"go":     `echo "$GOOS/$GOARCH $CGO_ENABLED" >> "$TARGET_LOG"`,
		"docker": `if [ "$1" = version ]; then echo riscv64; fi`,
	} {
		if err := os.WriteFile(filepath.Join(stubs, name), []byte("#!/usr/bin/env bash\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // an executable test stub
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TARGET_LOG", log)
	t.Setenv("GOOS", "darwin")
	t.Setenv("GOARCH", "arm64")
	if out, code := makeIn(t, webFixture(t), "hooks-bash32"); code != 0 {
		t.Fatalf("make hooks-bash32: exit code %d\n%s", code, out)
	}
	got, err := os.ReadFile(log) //nolint:gosec // a file in the test's temp dir
	if err != nil {
		t.Fatal(err)
	}
	if want := "linux/riscv64 0\n"; string(got) != want {
		t.Errorf("the test binary is built for %q, want %q", got, want)
	}
}

// `make check`, and so the pre-push hook, never runs a benchmark: the worst-case import alone writes many GB and takes
// minutes (owner, 2026-12-22). `make bench` does, with a timeout it fits in. -n prints the commands make would run.
func TestCheckRunsNoBench(t *testing.T) {
	tests := func(target string) []string {
		out, code := makeIn(t, webFixture(t), "-n", target)
		if code != 0 {
			t.Fatalf("make -n %s: exit %d\n%s", target, code, out)
		}
		var lines []string
		for line := range strings.Lines(strings.ReplaceAll(out, "\\\n", " ")) {
			if strings.Contains(line, "go test") {
				lines = append(lines, strings.TrimSpace(line))
			}
		}
		return lines
	}
	check := tests("check")
	if len(check) == 0 {
		t.Fatal("make check runs no Go tests")
	}
	for _, line := range check {
		if strings.Contains(line, "bench") {
			t.Errorf("make check runs a benchmark: %s", line)
		}
	}
	bench := tests("bench")
	if len(bench) != 1 || !strings.Contains(bench[0], "-tags bench") || !strings.Contains(bench[0], "-timeout 90m") {
		t.Errorf("make bench runs %q, want the bench tag and a 90 minute timeout", bench)
	}
	files, err := filepath.Glob("../bench/*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("the benchmarks: %q, %v", files, err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f) //nolint:gosec // the repository's files
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(data), "//go:build bench\n") {
			t.Errorf("%s compiles without the bench tag, so `go test ./internal/...` runs it", filepath.Base(f))
		}
	}
}

// TestE2EBrowsers: make e2e-browsers runs the Playwright suite in Firefox and in WebKit (owner, 2026-12-23), and installs them
// itself. make check runs it in Chromium only, also with an E2E_BROWSER exported by the caller: the gate would otherwise pass
// without Chromium. An exported SHARD changes nothing either: only make's own argument runs a part. -n prints the commands make
// would run.
func TestE2EBrowsers(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	t.Setenv("E2E_BROWSER", "firefox")
	t.Setenv("SHARD", "1/9")
	playwright := func(args string) []string {
		out, code := makeIn(t, webFixture(t), append([]string{"-n"}, strings.Fields(args)...)...)
		if code != 0 {
			t.Fatalf("make -n %s: exit %d\n%s", args, code, out)
		}
		var commands []string
		for line := range strings.Lines(out) {
			// The install of Chromium comes with node_modules, only when that is missing or stale.
			if strings.Contains(line, "playwright") && !strings.Contains(line, "install chromium") {
				commands = append(commands, strings.TrimSpace(line))
			}
		}
		return commands
	}
	for args, want := range map[string][]string{
		"check":     {"cd e2e && E2E_BROWSER=chromium npx playwright test"},
		"check-go":  nil,
		"check-web": {"cd e2e && E2E_BROWSER=chromium npx playwright test"},
		"e2e":       {"cd e2e && E2E_BROWSER=chromium npx playwright test"},
		"e2e-browsers": {
			"cd e2e && npx playwright install firefox",
			"cd e2e && E2E_BROWSER=firefox npx playwright test",
			"cd e2e && npx playwright install webkit",
			"cd e2e && E2E_BROWSER=webkit npx playwright test",
		},
		"e2e-firefox": {
			"cd e2e && npx playwright install firefox",
			"cd e2e && E2E_BROWSER=firefox npx playwright test",
		},
		"e2e-webkit SHARD=2/3": {
			"cd e2e && npx playwright install webkit",
			"cd e2e && E2E_BROWSER=webkit npx playwright test --shard=2/3",
		},
	} {
		if got := playwright(args); !slices.Equal(got, want) {
			t.Errorf("make %s runs %q, want %q", args, got, want)
		}
	}
}

// TestE2EBrowsersOneAfterTheOther: also with make -j (or a MAKEFLAGS=-j exported), Firefox and WebKit don't run at the same time:
// Playwright empties e2e/test-results at a run's start, with the other's traces, and two suites at once are too slow for some tests.
func TestE2EBrowsersOneAfterTheOther(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	stubs := t.TempDir()
	log := filepath.Join(stubs, "log")
	for name, body := range map[string]string{
		"go": "", "npm": "",
		"npx": `if [ "$2" = test ]; then echo "$E2E_BROWSER starts" >> "$RUN_LOG"; sleep 0.3; echo "$E2E_BROWSER ends" >> "$RUN_LOG"; fi`,
	} {
		if err := os.WriteFile(filepath.Join(stubs, name), []byte("#!/usr/bin/env bash\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // an executable test stub
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("RUN_LOG", log)
	if out, code := makeIn(t, webFixture(t), "-j8", "e2e-browsers"); code != 0 {
		t.Fatalf("make -j8 e2e-browsers: exit %d\n%s", code, out)
	}
	got, err := os.ReadFile(log) //nolint:gosec // a file in the test's temp dir
	if err != nil {
		t.Fatal(err)
	}
	if want := "firefox starts\nfirefox ends\nwebkit starts\nwebkit ends\n"; string(got) != want {
		t.Errorf("the runs overlap or change places:\n%swant\n%s", got, want)
	}
}

// TestMakeHelpListsEveryTarget: the README says that `make help` lists all targets, so each one with a ## text is there,
// also one with a digit in its name (e2e, hooks-bash32).
func TestMakeHelpListsEveryTarget(t *testing.T) {
	data, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	out, code := makeIn(t, webFixture(t), "help")
	if code != 0 {
		t.Fatalf("make help: exit %d\n%s", code, out)
	}
	targets := 0
	for line := range strings.Lines(string(data)) {
		target, _, ok := strings.Cut(line, ":")
		if !ok || !strings.Contains(line, " ## ") || strings.ContainsAny(target, "\t #") {
			continue
		}
		targets++
		if !strings.Contains(out, "\n  "+target+" ") && !strings.HasPrefix(out, "  "+target+" ") {
			t.Errorf("make help doesn't list %s", target)
		}
	}
	if targets < 20 {
		t.Errorf("%d targets with a ## text in the Makefile, want at least 20", targets)
	}
}

// TestActionlint: make check runs actionlint over the workflows, and it fails on a mistake that GitHub would show only after a
// push. The shellcheck and pyflakes a machine may have play no part: the result is the same everywhere (ADR-0032).
func TestActionlint(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	const command = "go tool -modfile=tools/actionlint/go.mod actionlint -shellcheck= -pyflakes="
	out, code := makeIn(t, webFixture(t), "-n", "check")
	if code != 0 || !strings.Contains(out, command) {
		t.Errorf("make -n check: exit %d, without %q", code, command)
	}
	for name, c := range map[string]struct {
		old, new string
		want     string // empty: it passes
	}{
		"good":                {},
		"an unknown need":     {"    timeout-minutes", "    needs: build\n    timeout-minutes", "needs job \"build\" which does not exist"},
		"an unknown property": {"event.pull_request.title", "evnet.pull_request.title", "property \"evnet\" is not defined"},
		"an unknown key":      {"    steps:", "    stpes:", "unexpected key \"stpes\""},
	} {
		file := filepath.Join(t.TempDir(), "ci.yml")
		if err := os.WriteFile(file, []byte(strings.Replace(goodCI, c.old, c.new, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		out, code := makeIn(t, webFixture(t), "actionlint", "WORKFLOWS="+file)
		if (code == 0) != (c.want == "") || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d, want %q in\n%s", name, code, c.want, out)
		}
	}
}
