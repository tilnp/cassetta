package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// isolatedEnv is the environment of git in a temporary repository: no user or system config (signing, hooks,
// templates) and no repository variable inherited from a hook that runs the tests.
func isolatedEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
}

func gitIn(t *testing.T, repo string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo}, args...)...)
	cmd.Env = isolatedEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeIn(t *testing.T, repo, name string, data []byte) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// stage writes the files into repo and stages them.
func stage(t *testing.T, repo string, files map[string][]byte) {
	t.Helper()
	for name, data := range files {
		writeIn(t, repo, name, data)
		gitIn(t, repo, "add", "--", name)
	}
}

// TestPreCommitRejectsLargeOrBinaryFiles: .githooks/pre-commit rejects a staged file over 1 MiB or with a NUL byte
// (owner decision, 2026-12-07: build output was committed once). Only the binary rule has an allowlist, the
// tz database ADR-0014 embeds; a deletion always passes, so a stray file can be untracked.
func TestPreCommitRejectsLargeOrBinaryFiles(t *testing.T) {
	hook, err := filepath.Abs(filepath.Join("..", "..", ".githooks", "pre-commit"))
	if err != nil {
		t.Fatal(err)
	}
	const mib = 1 << 20
	text := func(n int) []byte { return []byte(strings.Repeat("a", n)) }
	binary := []byte("\x7fELF\x02\x01\x01\x00\x00")
	zoneinfo := "internal/domain/time/zoneinfo.zip"
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, repo string)
		want  []string // output lines that reject; none: the commit passes
	}{
		{"small text", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"a.txt": []byte("hello\n")})
		}, nil},
		{"exactly 1 MiB", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"a.txt": text(mib)})
		}, nil},
		{"over 1 MiB", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"a.txt": []byte("ok\n"), "big.txt": text(mib + 1)})
		}, []string{"big.txt: 1048577 bytes, over the 1 MiB limit"}},
		{"a NUL byte", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"cassetta": binary})
		}, []string{"cassetta: binary (a NUL byte)"}},
		{"a NUL byte past git's first 8000 bytes", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"late.txt": append(text(9000), 0)})
		}, []string{"late.txt: binary (a NUL byte)"}},
		{"a name with spaces", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"build out/my bin": binary})
		}, []string{"build out/my bin: binary (a NUL byte)"}},
		{"the staged blob counts, not the working tree", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"big.txt": text(mib + 1), "small.txt": []byte("ok\n")})
			writeIn(t, repo, "big.txt", []byte("small now\n"))
			writeIn(t, repo, "small.txt", append(text(mib+1), 0))
		}, []string{"big.txt: 1048577 bytes, over the 1 MiB limit"}},
		{"the allowlisted tz database", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{zoneinfo: binary})
		}, nil},
		{"the allowlist is one path", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"zoneinfo.zip": binary, "x/" + zoneinfo: binary})
		}, []string{"x/" + zoneinfo + ": binary (a NUL byte)", "zoneinfo.zip: binary (a NUL byte)"}}, // in path order
		{"the size limit has no allowlist", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{zoneinfo: append(binary, text(mib)...)})
		}, []string{zoneinfo + ": 1048585 bytes, over the 1 MiB limit"}},
		{"a screenshot in docs/images", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"docs/images/overview-dark.png": append(png, make([]byte, mib/2)...)})
		}, nil},
		{"a screenshot over 1 MiB", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"docs/images/big.png": append(png, make([]byte, mib)...)})
		}, []string{"docs/images/big.png: 1048592 bytes, over the 1 MiB limit"}},
		{"a binary that is only named .png", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"docs/images/tool.png": binary, "docs/images/late.png": append([]byte("x"), png...)})
		}, []string{"docs/images/late.png: binary (a NUL byte)", "docs/images/tool.png: binary (a NUL byte)"}},
		{"a PNG image elsewhere", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{
				"a.png": png, "docs/images/old/a.png": png, "docs/images/a.jpg": png, "x/docs/images/a.png": png,
			})
		}, []string{
			"a.png: binary (a NUL byte)", "docs/images/a.jpg: binary (a NUL byte)",
			"docs/images/old/a.png: binary (a NUL byte)", "x/docs/images/a.png: binary (a NUL byte)",
		}},
		{"a renamed binary is added again", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"old.bin": binary})
			gitIn(t, repo, "commit", "-q", "--no-verify", "-m", "x")
			gitIn(t, repo, "mv", "old.bin", "new.bin")
		}, []string{"new.bin: binary (a NUL byte)"}},
		{"a tracked symlink replaced by a large binary, staged alone (a type change)", func(t *testing.T, repo string) {
			if err := os.Symlink("target", filepath.Join(repo, "link")); err != nil {
				t.Fatal(err)
			}
			gitIn(t, repo, "add", "--", "link")
			gitIn(t, repo, "commit", "-q", "--no-verify", "-m", "x")
			if err := os.Remove(filepath.Join(repo, "link")); err != nil {
				t.Fatal(err)
			}
			stage(t, repo, map[string][]byte{"link": append(binary, text(2*mib)...)})
		}, []string{"link: 2097161 bytes, over the 1 MiB limit"}},
		{"untracking a committed binary", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"cassetta": binary, "big.txt": text(mib + 1)})
			gitIn(t, repo, "commit", "-q", "--no-verify", "-m", "x")
			gitIn(t, repo, "rm", "-q", "--cached", "cassetta", "big.txt")
		}, nil},
		{"untracking a binary in a commit that adds text", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"cassetta": binary})
			gitIn(t, repo, "commit", "-q", "--no-verify", "-m", "x")
			gitIn(t, repo, "rm", "-q", "--cached", "cassetta")
			stage(t, repo, map[string][]byte{".gitignore": []byte("/cassetta\n")})
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := t.TempDir()
			gitIn(t, repo, "init", "-q")
			c.setup(t, repo)
			cmd := exec.CommandContext(t.Context(), hook)
			cmd.Dir = repo
			cmd.Env = isolatedEnv()
			out, err := cmd.CombinedOutput()
			if (err != nil) != (len(c.want) > 0) {
				t.Fatalf("hook error = %v, want rejected %v\n%s", err, len(c.want) > 0, out)
			}
			var got []string
			for _, line := range strings.Split(string(out), "\n") {
				if rest, ok := strings.CutPrefix(line, "pre-commit: "); ok && strings.Contains(rest, ": ") {
					got = append(got, rest)
				}
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("rejected:\n%s\nwant:\n%s\noutput:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"), out)
			}
			if len(c.want) > 0 && !strings.Contains(string(out), "git rm --cached") {
				t.Errorf("a rejection doesn't say how to untrack the file:\n%s", out)
			}
		})
	}
}

// TestPreCommitChecksNamesAsPaths: .githooks/pre-commit reads the staged names with -z and passes each one on as
// a path: a name with a space, one with non-ASCII characters (which core.quotePath quotes in plain output), one that
// starts with ":(" (pathspec magic) and web/--write (an option, if it reached prettier bare) are each searched for
// the predecessor reference and reach the Go and web checks. Stub make, go, npx and npm record their arguments.
func TestPreCommitChecksNamesAsPaths(t *testing.T) {
	hook, err := filepath.Abs(filepath.Join("..", "..", ".githooks", "pre-commit"))
	if err != nil {
		t.Fatal(err)
	}
	ref := []byte("see lb-" + "wrapped\n")
	const nonASCII = "\u00fcber"
	stageLiteral := func(t *testing.T, repo string, files map[string][]byte) {
		t.Helper()
		for name, data := range files {
			writeIn(t, repo, name, data)
			gitIn(t, repo, "--literal-pathspecs", "add", "--", name)
		}
	}
	runIn := func(t *testing.T, repo string) (out string, calls []string, err error) {
		t.Helper()
		stubs := t.TempDir()
		log := filepath.Join(stubs, "calls")
		for _, name := range []string{"make", "go", "npx", "npm"} {
			stub := "#!/usr/bin/env bash\n{ printf '%s' " + name + "; printf ' [%s]' \"$@\"; echo; } >> '" + log + "'\n"
			if err := os.WriteFile(filepath.Join(stubs, name), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable test stub
				t.Fatal(err)
			}
		}
		cmd := exec.CommandContext(t.Context(), hook)
		cmd.Dir = repo
		cmd.Env = append(isolatedEnv(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
		b, err := cmd.CombinedOutput()
		data, readErr := os.ReadFile(log) //nolint:gosec // a file in the test's temp dir
		if readErr == nil {
			calls = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		}
		return string(b), calls, err
	}
	run := func(t *testing.T, files map[string][]byte) (out string, calls []string, err error) {
		t.Helper()
		repo := t.TempDir()
		gitIn(t, repo, "init", "-q")
		stageLiteral(t, repo, files)
		return runIn(t, repo)
	}

	for _, name := range []string{"a b.txt", nonASCII + ".txt", ":(boom).txt", "web/--write"} {
		t.Run("the reference in "+name, func(t *testing.T) {
			out, _, err := run(t, map[string][]byte{name: ref})
			if err == nil || !strings.Contains(out, "forbidden reference found") {
				t.Errorf("hook error = %v, want the reference found\n%s", err, out)
			}
		})
	}

	for _, name := range []string{"a b.go", nonASCII + ".go", ":(boom).go"} {
		t.Run("Go checks for "+name, func(t *testing.T) {
			out, calls, err := run(t, map[string][]byte{name: []byte("package x\n")})
			if err != nil {
				t.Fatalf("hook: %v\n%s", err, out)
			}
			want := []string{
				"make [-s] [web/dist/index.html]",
				"go [tool] [-modfile=tools/go.mod] [golangci-lint] [fmt] [--diff]",
				"go [tool] [-modfile=tools/go.mod] [golangci-lint] [run] [./cmd/...] [./internal/...] [./web]",
			}
			if strings.Join(calls, "\n") != strings.Join(want, "\n") {
				t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
			}
		})
	}

	t.Run("web checks", func(t *testing.T) {
		code := []byte("export {};\n")
		out, calls, err := run(t, map[string][]byte{
			"web/a b.ts": code, "web/" + nonASCII + ".ts": code, "web/:(boom).ts": code, "web/--write": code,
		})
		if err != nil {
			t.Fatalf("hook: %v\n%s", err, out)
		}
		// In git's path order: '-' < ':' < 'a' < non-ASCII.
		want := []string{
			"npx [prettier] [--check] [--ignore-unknown] [./--write] [./:(boom).ts] [./a b.ts] [./" + nonASCII + ".ts]",
			"npx [eslint] [--max-warnings=0] [--no-warn-ignored] [./:(boom).ts] [./a b.ts] [./" + nonASCII + ".ts]",
			"npm [run] [-s] [typecheck]",
		}
		if strings.Join(calls, "\n") != strings.Join(want, "\n") {
			t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
		}
	})

	// prettier exits 2 on a symlink named on its command line, though `make check`'s `prettier --check .` skips it, and
	// the Makefile supports linked sources: a staged symlink is left out, new or in place of a file (a type change).
	t.Run("a symlink under web", func(t *testing.T) {
		repo := t.TempDir()
		gitIn(t, repo, "init", "-q")
		stageLiteral(t, repo, map[string][]byte{"web/replaced.ts": []byte("export {};\n")})
		gitIn(t, repo, "commit", "-q", "--no-verify", "-m", "x")
		if err := os.Remove(filepath.Join(repo, "web", "replaced.ts")); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"replaced.ts", "new.ts"} {
			if err := os.Symlink("target.ts", filepath.Join(repo, "web", name)); err != nil {
				t.Fatal(err)
			}
		}
		stageLiteral(t, repo, map[string][]byte{"web/target.ts": []byte("export {};\n")})
		gitIn(t, repo, "add", "--", "web")
		out, calls, err := runIn(t, repo)
		if err != nil {
			t.Fatalf("hook: %v\n%s", err, out)
		}
		want := []string{
			"npx [prettier] [--check] [--ignore-unknown] [./target.ts]",
			"npx [eslint] [--max-warnings=0] [--no-warn-ignored] [./target.ts]",
			"npm [run] [-s] [typecheck]",
		}
		if strings.Join(calls, "\n") != strings.Join(want, "\n") {
			t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
		}
	})
}

// TestPreCommitFailsWhenGitFails: the hook reads its file lists from `git diff` and searches them with `git grep`; when
// one fails, the commit is refused, not passed with nothing checked. A stub git fails the Nth call of the two and runs
// the real git for the rest.
func TestPreCommitFailsWhenGitFails(t *testing.T) {
	hook, err := filepath.Abs(filepath.Join("..", "..", ".githooks", "pre-commit"))
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, failing string }{
		{"the list of names", "1"},
		{"the list of blobs", "2"},
		{"the reference search", "3"},
		{"no failure", "none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo, stubs, tmp := t.TempDir(), t.TempDir(), t.TempDir()
			gitIn(t, repo, "init", "-q")
			stage(t, repo, map[string][]byte{"a.txt": []byte("hello\n")})
			stub := "#!/usr/bin/env bash\nif [ \"$1\" = diff ] || [ \"$2\" = grep ]; then\n  echo x >> '" + stubs + "/calls'\n" +
				"  if [ $(($(wc -l < '" + stubs + "/calls'))) = " + c.failing + " ]; then echo 'fatal: stub' >&2; exit 128; fi\nfi\n" +
				"exec '" + git + "' \"$@\"\n"
			if err := os.WriteFile(filepath.Join(stubs, "git"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable test stub
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), hook)
			cmd.Dir = repo
			cmd.Env = append(isolatedEnv(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"), "TMPDIR="+tmp)
			out, err := cmd.CombinedOutput()
			if want := c.failing != "none"; (err != nil) != want {
				t.Errorf("hook error = %v, want refused %v\n%s", err, want, out)
			}
			if left, err := os.ReadDir(tmp); err != nil || len(left) > 0 {
				t.Errorf("left in TMPDIR: %v (%v)", left, err)
			}
		})
	}
}
