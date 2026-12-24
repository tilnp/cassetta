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

// fakeGH puts a stand-in for gh first on the script's PATH.
func (r *release) fakeGH(t *testing.T, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.stubs, "gh"), []byte("#!/usr/bin/env bash\n"+body), 0o700); err != nil { //nolint:gosec // an executable test stub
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
		r.fakeGH(t, notPublished)
		if out, errs, ok := r.run(t, "guard", tag); !ok || out != want {
			t.Errorf("%s: %v, %q, want %q\n%s", tag, ok, out, want, errs)
		}
	}
	r := newRelease(t, changelog)
	r.fakeGH(t, notPublished)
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

// TestReleaseGuardRefuses: a tag that isn't on main, isn't the newest version, has no notes or is published already isn't
// released. What can't be checked isn't either.
func TestReleaseGuardRefuses(t *testing.T) {
	section := func(heading, text string) string { return "# Changelog\n\n## " + heading + "\n\n" + text + "\n" }
	for name, c := range map[string]struct {
		changelog, tag string
		other          []string // tags besides it
		gh             string
		prepare        func(*release)
		want           string
	}{
		"not on main": {tag: "v1.2.3", prepare: func(r *release) {
			gitIn(t, r.repo, "commit", "-q", "--allow-empty", "-m", "two")
			gitIn(t, r.repo, "tag", "v1.2.3")
		}, want: "v1.2.3 isn't on main"},
		"another commit": {tag: "v1.2.3", other: []string{"v1.2.3"}, prepare: func(r *release) {
			gitIn(t, r.repo, "commit", "-q", "--allow-empty", "-m", "two")
			gitIn(t, r.repo, "update-ref", "refs/remotes/origin/main", "HEAD")
		}, want: "v1.2.3 isn't the commit checked out"},
		"no such tag":    {tag: "v1.2.3", other: []string{"v1.2.2"}, want: "there is no tag v1.2.3"},
		"main not known": {tag: "v1.2.3", other: []string{"v1.2.3"}, prepare: func(r *release) { gitIn(t, r.repo, "update-ref", "-d", "refs/remotes/origin/main") }, want: "can't compare v1.2.3 with main"},

		"an older patch":           {tag: "v1.2.3", other: []string{"v1.2.3", "v1.2.10"}, want: "v1.2.3 isn't higher than v1.2.10"},
		"an older minor":           {tag: "v1.2.3", other: []string{"v1.2.3", "v1.10.0"}, want: "v1.2.3 isn't higher than v1.10.0"},
		"an older major":           {tag: "v1.2.3", other: []string{"v1.2.3", "v2.0.0-rc.1"}, want: "v1.2.3 isn't higher than v2.0.0-rc.1"},
		"an rc after the release":  {tag: "v1.2.3-rc.2", other: []string{"v1.2.3-rc.2", "v1.2.3"}, want: "v1.2.3-rc.2 isn't higher than v1.2.3"},
		"an rc after a newer one":  {tag: "v1.2.3-rc.9", other: []string{"v1.2.3-rc.9", "v1.2.3-rc.10"}, want: "v1.2.3-rc.9 isn't higher than v1.2.3-rc.10"},
		"no section":               {changelog: section("[Unreleased]", "- New."), tag: "v1.2.3", other: []string{"v1.2.3"}, want: "CHANGELOG.md has no section \"## [1.2.3] - YYYY-MM-DD\""},
		"no date":                  {changelog: section("[1.2.3]", "- New."), tag: "v1.2.3", other: []string{"v1.2.3"}, want: "CHANGELOG.md has no section"},
		"an empty section":         {changelog: section("[1.2.3] - 2026-12-24", "### Added\n\n[1.2.3]: https://example.invalid"), tag: "v1.2.3", other: []string{"v1.2.3"}, want: "the section 1.2.3 of CHANGELOG.md is empty"},
		"nothing unreleased":       {changelog: section("[Unreleased]", ""), tag: "v1.2.3-rc.1", other: []string{"v1.2.3-rc.1"}, want: "the section Unreleased of CHANGELOG.md is empty"},
		"an rc without any notes":  {changelog: section("[1.2.2] - 2026-12-01", "- Old."), tag: "v1.2.3-rc.1", other: []string{"v1.2.3-rc.1"}, want: "CHANGELOG.md has no section \"## [Unreleased]\""},
		"published":                {tag: "v1.2.3", other: []string{"v1.2.3"}, gh: "echo '{\"id\": 1}'", want: "v1.2.3 is published already"},
		"GitHub doesn't answer":    {tag: "v1.2.3", other: []string{"v1.2.3"}, gh: `echo "gh: Bad Gateway (HTTP 502)" >&2; exit 1`, want: "can't tell whether v1.2.3 is published: gh: Bad Gateway (HTTP 502)"},
		"404 only in another text": {tag: "v1.2.3", other: []string{"v1.2.3"}, gh: `echo "dial tcp: lookup 404.example: no such host" >&2; exit 1`, want: "can't tell whether"},
	} {
		t.Run(name, func(t *testing.T) {
			if c.changelog == "" {
				c.changelog = changelog
			}
			if c.gh == "" {
				c.gh = notPublished
			}
			r := newRelease(t, c.changelog, c.other...)
			r.fakeGH(t, c.gh)
			if c.prepare != nil {
				c.prepare(r)
			}
			if out, errs, ok := r.run(t, "guard", c.tag); ok || out != "" || !strings.Contains(errs, c.want) {
				t.Errorf("%v, %q, %q; want %q", ok, out, errs, c.want)
			}
		})
	}
}

// TestReleaseGuardPasses: older versions, a release after its rcs, tags that are no versions, a commit behind main and an
// annotated tag are fine. gh is asked for this very tag.
func TestReleaseGuardPasses(t *testing.T) {
	for tag, older := range map[string][]string{
		"v1.2.3":      {"v1.2.2", "v1.1.10", "v0.9.9", "v1.2.3-rc.1", "v1.2.3-rc.12", "v9", "nightly", "v2.0.0-beta"},
		"v1.2.3-rc.2": {"v1.2.2", "v1.2.3-rc.1"},
	} {
		r := newRelease(t, changelog, older...)
		gitIn(t, r.repo, "tag", "-a", "-m", "release", tag)
		gitIn(t, r.repo, "commit", "-q", "--allow-empty", "-m", "two")
		gitIn(t, r.repo, "update-ref", "refs/remotes/origin/main", "HEAD")
		gitIn(t, r.repo, "checkout", "-q", tag)
		log := filepath.Join(r.stubs, "log")
		r.fakeGH(t, `echo "$*" >> "`+log+`"; `+notPublished)
		if out, errs, ok := r.run(t, "guard", tag); !ok || !strings.Contains(out, "version="+tag[1:]+"\n") {
			t.Errorf("%s: %v, %q, %q", tag, ok, out, errs)
		}
		if asked, _ := os.ReadFile(log); string(asked) != "api repos/tilnp/cassetta/releases/tags/"+tag+"\n" { //nolint:gosec // no file: nothing asked
			t.Errorf("%s: gh was asked %q", tag, asked)
		}
	}
}

// TestReleaseNotes: the notes are the version's section without its heading. A link into the repository would point nowhere on
// GitHub's release page, so it becomes one to the file at the tag; other links stay.
func TestReleaseNotes(t *testing.T) {
	unreleased := strings.Replace(changelog, "## [1.2.3] - 2026-12-24", "## [1.2.1] - 2026-11-01", 1)
	const file = "https://github.com/tilnp/cassetta/blob/"
	for name, c := range map[string]struct{ changelog, tag, want string }{
		"a release": {changelog, "v1.2.3", "### Added\n\n- A thing, see [running](" + file + "v1.2.3/docs/deploy.md) and [SemVer](https://semver.org/).\n\n" +
			"### Fixed\n\n- Another, [below](#changelog).\n"},
		"the last section":                 {changelog, "v1.2.2", "- Old.\n"},
		"an rc of a section that is there": {changelog, "v1.2.2-rc.1", "- Old.\n"},
		"an rc of what isn't released": {
			unreleased, "v1.2.3-rc.1",
			"- Not in a release yet, see [using](" + file + "v1.2.3-rc.1/docs/usage.md#first-run).\n",
		},
		"more links": {
			"## [1.2.3] - 2026-12-24\n\n[a](x.md), [b](./y/z.md), ![c](docs/images/c.png), [d](mailto:a@example.invalid), [e](//example.invalid/f).\n", "v1.2.3",
			"[a](" + file + "v1.2.3/x.md), [b](" + file + "v1.2.3/./y/z.md), ![c](" + file + "v1.2.3/docs/images/c.png), [d](mailto:a@example.invalid), [e](//example.invalid/f).\n",
		},
	} {
		r := newRelease(t, c.changelog)
		if out, errs, ok := r.run(t, "notes", c.tag); !ok || out != c.want {
			t.Errorf("%s: %v\n%s\nwant\n%s\n%s", name, ok, out, c.want, errs)
		}
	}
	r := newRelease(t, changelog)
	if out, errs, ok := r.run(t, "notes", "v1.2.4"); ok || out != "" || !strings.Contains(errs, "has no section") {
		t.Errorf("no section: %v, %q, %q", ok, out, errs)
	}
}

// TestReleaseNotesOfThisRepository: the changelog as it is gives the next rc its notes.
func TestReleaseNotesOfThisRepository(t *testing.T) {
	r := newRelease(t, readRepoFile(t, "CHANGELOG.md"))
	out, errs, ok := r.run(t, "notes", "v0.1.0-rc.1")
	if !ok || !strings.Contains(out, "### Added") || strings.Contains(out, "](docs/") {
		t.Errorf("%v, %q, %q", ok, out, errs)
	}
}
