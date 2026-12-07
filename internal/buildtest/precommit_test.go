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
		{"a renamed binary is added again", func(t *testing.T, repo string) {
			stage(t, repo, map[string][]byte{"old.bin": binary})
			gitIn(t, repo, "commit", "-q", "--no-verify", "-m", "x")
			gitIn(t, repo, "mv", "old.bin", "new.bin")
		}, []string{"new.bin: binary (a NUL byte)"}},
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
