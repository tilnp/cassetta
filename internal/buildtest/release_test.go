package buildtest

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// release is a repository with a copy of scripts/release.sh, and stand-ins for gh and docker. Its origin is a clone, as on a
// runner: origin/main is what is on GitHub.
type release struct {
	repo, stubs string
	env         []string
}

const changelog = `# Changelog

## [Unreleased]

- Not in a release yet, see [using](docs/usage.md#first-run).

## [1.2.3] - 2026-12-24

### Added

- A thing, see [running](docs/deploy.md) and [SemVer](https://semver.org/).

### Fixed

- Another, [below](#changelog).

## [1.2.2] - 2026-12-01

- Old.

[Unreleased]: https://github.com/tilnp/cassetta/compare/v1.2.3...main
[1.2.3]: https://github.com/tilnp/cassetta/releases/tag/v1.2.3
`

// newRelease makes the repository: one commit on main with the changelog, and the tags on it.
func newRelease(t *testing.T, changelog string, tags ...string) *release {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "release.sh"))
	if err != nil {
		t.Fatal(err)
	}
	r := &release{repo: t.TempDir(), stubs: t.TempDir()}
	gitIn(t, r.repo, "init", "-q", "-b", "main")
	stage(t, r.repo, map[string][]byte{"CHANGELOG.md": []byte(changelog), "scripts/release.sh": script})
	if err := os.Chmod(r.script(), 0o700); err != nil { //nolint:gosec // an executable copy of the script
		t.Fatal(err)
	}
	gitIn(t, r.repo, "commit", "-q", "-m", "one")
	gitIn(t, r.repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	for _, tag := range tags {
		gitIn(t, r.repo, "tag", tag)
	}
	return r
}

func (r *release) script() string { return filepath.Join(r.repo, "scripts", "release.sh") }

// stub puts a stand-in for a command first on the script's PATH.
func (r *release) stub(t *testing.T, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.stubs, name), []byte("#!/usr/bin/env bash\n"+body), 0o700); err != nil { //nolint:gosec // an executable test stub
		t.Fatal(err)
	}
}

// run runs the script and returns what it wrote and whether it succeeded.
func (r *release) run(t *testing.T, args ...string) (stdout, stderr string, ok bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.script(), args...)
	cmd.Dir = r.repo
	cmd.Env = append(append(isolatedEnv(), "PATH="+r.stubs+string(os.PathListSeparator)+os.Getenv("PATH")), r.env...)
	cmd.WaitDelay = time.Second
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("release.sh %s hung", strings.Join(args, " "))
	}
	return out.String(), errs.String(), err == nil
}

// notPublished is a gh that knows no release.
const notPublished = `echo "gh: Not Found (HTTP 404)" >&2; exit 1`

// TestReleaseGuardTag: only vX.Y.Z and vX.Y.Z-rc.N are versions (ADR-0032). A release's image also gets the minor version and
// latest, an rc's only its own tag.
func TestReleaseGuardTag(t *testing.T) {
	for tag, want := range map[string]string{
		"v1.2.3":       "version=1.2.3\nprerelease=false\nimage_tags=1.2.3 1.2 latest\n",
		"v1.2.3-rc.1":  "version=1.2.3-rc.1\nprerelease=true\nimage_tags=1.2.3-rc.1\n",
		"v1.2.3-rc.10": "version=1.2.3-rc.10\nprerelease=true\nimage_tags=1.2.3-rc.10\n",
	} {
		r := newRelease(t, changelog, tag)
		r.stub(t, "gh", notPublished)
		if out, errs, ok := r.run(t, "guard", tag); !ok || out != want {
			t.Errorf("%s: %v, %q, want %q\n%s", tag, ok, out, want, errs)
		}
	}
	r := newRelease(t, changelog)
	r.stub(t, "gh", notPublished)
	for _, tag := range []string{
		"", "1.2.3", "v1.2", "v1", "v1.2.3.4", "v01.2.3", "v1.02.3", "v1.2.03", "v1.2.3-rc", "v1.2.3-rc1", "v1.2.3-rc.0", "v1.2.3-rc.01",
		"v1.2.3-beta.1", "v1.2.3+build", "v1.2.3 ", " v1.2.3", "v1.2.3\n", "v1.2.3\nx=1", "V1.2.3", "v1.2.3-RC.1", "v1.2.1234567890",
		"v1.2.3;id", "--help",
	} {
		if out, errs, ok := r.run(t, "guard", tag); ok || out != "" || !strings.Contains(errs, "not a release tag") {
			t.Errorf("%q: %v, %q, %q; want it refused as a tag", tag, ok, out, errs)
		}
	}
}

func TestReleaseUsage(t *testing.T) {
	r := newRelease(t, changelog)
	for _, args := range [][]string{nil, {"guard"}, {"guard", "v1.2.3", "x"}, {"deploy", "v1.2.3"}} {
		if out, errs, ok := r.run(t, args...); ok || out != "" || !strings.Contains(errs, "usage: ") {
			t.Errorf("%q: %v, %q, %q; want the usage", args, ok, out, errs)
		}
	}
}
