package buildtest

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
			r.stub(t, "gh", c.gh)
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
		r.stub(t, "gh", `echo "$*" >> "`+log+`"; `+notPublished)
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

// registry is a docker that knows tags: a file per tag in $REGISTRY holds its digest. REGISTRY_DOWN: it can't be reached;
// REGISTRY_CHANGES: a tag gets another digest than the one asked for, as if the image were packed anew.
const registry = `
[ "$1 $2" = "buildx imagetools" ] || { echo "unexpected: $*" >&2; exit 1; }
[ -z "${REGISTRY_DOWN:-}" ] || { echo "ERROR: failed to do request: connection refused" >&2; exit 1; }
case "$3" in
  inspect)
    [ "$5 $6" = "--format {{.Manifest.Digest}}" ] || { echo "unexpected: $*" >&2; exit 1; }
    [ -e "$REGISTRY/${4##*:}" ] || { echo "ERROR: $4: not found" >&2; exit 1; }
    echo "WARN: a warning" >&2
    printf %s "$(cat "$REGISTRY/${4##*:}")" ;;
  create)
    [ "$4 $#" = "-t 6" ] || { echo "unexpected: $*" >&2; exit 1; }
    echo "$5 $6" >> "$REGISTRY.log"
    echo "${REGISTRY_CHANGES:-${6#*@}}" > "$REGISTRY/${5##*:}" ;;
esac
`

// TestReleaseTag: the tested digest gets the image tags, the exact one first. An exact tag never moves: it may be there already
// only with this digest, from a run that stopped halfway. Each tag is read back.
func TestReleaseTag(t *testing.T) {
	const image = "ghcr.io/tilnp/cassetta"
	digest, other := "sha256:"+strings.Repeat("0a", 32), "sha256:"+strings.Repeat("0b", 32)
	created := func(tags ...string) string {
		out := ""
		for _, tag := range tags {
			out += image + ":" + tag + " " + image + "@" + digest + "\n"
		}
		return out
	}
	for name, c := range map[string]struct {
		tag, digest string
		there       map[string]string // the registry's tags before
		env         []string
		tags        []string // the repository's
		created     string
		want        string // in stderr; empty: it succeeds
	}{
		"a release":      {tag: "v1.2.3", there: map[string]string{"1.2": other, "latest": other}, created: created("1.2.3", "1.2", "latest")},
		"an rc":          {tag: "v1.2.3-rc.1", there: map[string]string{"1.2": other, "latest": other}, created: created("1.2.3-rc.1")},
		"again":          {tag: "v1.2.3", there: map[string]string{"1.2.3": digest, "1.2": other}, created: created("1.2", "latest")},
		"published":      {tag: "v1.2.3", there: map[string]string{"1.2.3": other}, want: image + ":1.2.3 is there already, with another digest: " + other},
		"registry down":  {tag: "v1.2.3", env: []string{"REGISTRY_DOWN=1"}, want: "can't read " + image + ":1.2.3: ERROR: failed to do request"},
		"another digest": {tag: "v1.2.3", env: []string{"REGISTRY_CHANGES=" + other}, created: created("1.2.3"), want: image + ":1.2.3 has the digest " + other + ", not " + digest},
		// A run that failed halfway is started again after newer tags: 1.2 and latest stay with the newest release.
		// "Newer" is a release whose image is out, not a tag whose run failed.
		"after a newer patch":                {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.2.4"}, there: map[string]string{"1.2.4": other}, created: created("1.2.3")},
		"after a newer minor":                {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.3.0"}, there: map[string]string{"1.3.0": other}, created: created("1.2.3", "1.2")},
		"after a newer major":                {tag: "v1.2.3", tags: []string{"v1.2.3", "v2.2.0"}, there: map[string]string{"2.2.0": other}, created: created("1.2.3", "1.2")},
		"after a newer tag without an image": {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.2.4"}, created: created("1.2.3", "1.2", "latest")},
		"after a newer rc":                   {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.3.0-rc.1"}, there: map[string]string{"1.3.0-rc.1": other}, created: created("1.2.3", "1.2", "latest")},
		"git fails":                          {tag: "v1.2.3", env: []string{"GIT_TAG_FAILS=1"}, want: "can't list the tags"},
		"after an older release":             {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.2.2", "v1.1.9"}, created: created("1.2.3", "1.2", "latest")},
		"an rc after its release":            {tag: "v1.2.3-rc.1", tags: []string{"v1.2.3-rc.1", "v1.2.3"}, created: created("1.2.3-rc.1")},
		"no digest":                          {tag: "v1.2.3", digest: "latest", want: "not a digest: latest"},
		"a digest and a tag":                 {tag: "v1.2.3", digest: digest + " x", want: "not a digest: "},
	} {
		t.Run(name, func(t *testing.T) {
			if c.digest == "" {
				c.digest = digest
			}
			r := newRelease(t, changelog, c.tags...)
			r.stub(t, "docker", registry)
			git, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			r.stub(t, "git", `[ "$1 ${GIT_TAG_FAILS:-}" = "tag 1" ] && exit 1; exec `+git+` "$@"`)
			tags := filepath.Join(t.TempDir(), "tags")
			r.env = append(c.env, "REGISTRY="+tags)
			for tag, d := range c.there {
				writeIn(t, tags, tag, []byte(d+"\n"))
			}
			if err := os.MkdirAll(tags, 0o750); err != nil {
				t.Fatal(err)
			}
			_, errs, ok := r.run(t, "tag", c.tag, c.digest)
			if ok != (c.want == "") || !strings.Contains(errs, c.want) {
				t.Errorf("%v, %q, want %q", ok, errs, c.want)
			}
			if log, _ := os.ReadFile(tags + ".log"); string(log) != c.created { //nolint:gosec // no file: nothing created
				t.Errorf("created\n%swant\n%s", log, c.created)
			}
		})
	}
}

// TestReleasePublish: the GitHub Release belongs to the tag that is there, and has its notes. An rc is a prerelease and never
// "latest". Without notes nothing is published.
func TestReleasePublish(t *testing.T) {
	for name, c := range map[string]struct {
		tag  string
		tags []string
		// released is the one release that GitHub knows; "?": it doesn't answer.
		released string
		gh       string
		args     string // gh's; empty: it isn't called
		notes    string // in gh's input
		want     string // in stderr; empty: it succeeds
	}{
		"a release": {tag: "v1.2.3", args: "--latest", notes: "### Added\n\n- A thing"},
		"an rc":     {tag: "v1.2.4-rc.1", args: "--prerelease --latest=false", notes: "- Not in a release yet"},
		"no notes":  {tag: "v1.2.4", want: "CHANGELOG.md has no section"},
		// The image is out already, so its release must still be possible after newer tags. It is "latest" only if it is the newest.
		"after a newer release":               {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.2.4"}, released: "v1.2.4", args: "--latest=false", notes: "### Added"},
		"after a newer tag without a release": {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.2.4"}, args: "--latest", notes: "### Added"},
		"after a newer rc":                    {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.3.0-rc.1"}, released: "v1.3.0-rc.1", args: "--latest", notes: "### Added"},
		"can't tell what is newer":            {tag: "v1.2.3", tags: []string{"v1.2.3", "v1.2.4"}, released: "?", want: "can't tell whether v1.2.4 is published"},
		"gh fails":                            {tag: "v1.2.3", gh: "exit 1", args: "--latest", notes: "### Added", want: "HTTP 500"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t, changelog, c.tags...)
			log := filepath.Join(r.stubs, "log")
			r.stub(t, "gh", `if [ "$1" = api ]; then
  [ "`+c.released+`" != "?" ] || { echo "gh: Bad Gateway (HTTP 502)" >&2; exit 1; }
  [ "${2##*/}" = "`+c.released+`" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
  exit
fi
echo "$*" >> "`+log+`"; cat >> "`+log+`.in"; [ -z "`+c.gh+`" ] || { echo "HTTP 500" >&2; exit 1; }`)
			_, errs, ok := r.run(t, "publish", c.tag)
			if ok != (c.want == "") || !strings.Contains(errs, c.want) {
				t.Errorf("%v, %q, want %q", ok, errs, c.want)
			}
			want := ""
			if c.args != "" {
				want = "release create " + c.tag + " --repo tilnp/cassetta --verify-tag --title " + c.tag + " --notes-file - " + c.args + "\n"
			}
			if args, _ := os.ReadFile(log); string(args) != want { //nolint:gosec // no file: gh wasn't called
				t.Errorf("gh got %q, want %q", args, want)
			}
			if notes, _ := os.ReadFile(log + ".in"); !strings.HasPrefix(string(notes), c.notes) { //nolint:gosec // as above
				t.Errorf("the notes are %q, want %q first", notes, c.notes)
			}
		})
	}
}

// TestReleaseBuild: both architectures are built by a BuildKit pinned by digest and pushed by digest only: no tag, so nobody
// gets the image before it is tested. The digest that BuildKit reports is the result.
func TestReleaseBuild(t *testing.T) {
	digest := "sha256:" + strings.Repeat("0a", 32)
	const docker = `
echo "$*" >> "$LOG"
case "$2" in
  build)
    [ -z "${BUILD_FAILS:-}" ] || { echo "ERROR: failed to solve" >&2; exit 1; }
    while [ $# -gt 0 ]; do [ "$1" = --metadata-file ] && printf '{\n  "containerimage.digest": "%s",\n  "image.name": "x"\n}\n' "$DIGEST" > "$2"; shift; done
    echo "built" ;;
  create) echo cassetta-release ;;
esac
`
	for name, c := range map[string]struct {
		env  []string
		out  string
		want string // in stderr; empty: it succeeds
	}{
		"built":     {env: []string{"DIGEST=" + digest}, out: "digest=" + digest + "\n"},
		"fails":     {env: []string{"DIGEST=" + digest, "BUILD_FAILS=1"}, want: "failed to solve"},
		"no digest": {env: []string{"DIGEST="}, want: "BuildKit reported no digest"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t, changelog)
			log := filepath.Join(r.stubs, "log")
			r.stub(t, "docker", docker)
			r.env = append(c.env, "LOG="+log)
			out, errs, ok := r.run(t, "build", "v1.2.3")
			if ok != (c.want == "") || out != c.out || !strings.Contains(errs, c.want) {
				t.Errorf("%v, %q, %q, want %q, %q", ok, out, errs, c.out, c.want)
			}
			data, err := os.ReadFile(log) //nolint:gosec // in the test's temp dir
			if err != nil {
				t.Fatal(err)
			}
			ran := strings.Split(strings.TrimSpace(string(data)), "\n")
			if last := ran[len(ran)-1]; last != "buildx rm cassetta-release" {
				t.Errorf("the last command is %q, want the builder's removal", last)
			}
			image := regexp.MustCompile(`--driver-opt image=(\S+)`).FindStringSubmatch(ran[0])
			if image == nil || !strings.HasPrefix(image[1], "moby/buildkit:v") || !pinnedImage.MatchString(image[1]) {
				t.Errorf("the builder isn't a BuildKit version pinned by digest: %s", ran[0])
			}
			for _, want := range []string{
				" --platform linux/amd64,linux/arm64 ", " --build-arg VERSION=1.2.3 ", " --build-arg REVISION=" + strings.TrimSpace(gitOut(t, r.repo, "rev-parse", "HEAD")) + " ",
				" --build-arg CREATED=" + strings.TrimSpace(gitOut(t, r.repo, "log", "-1", "--format=%cI")) + " ",
				" --output type=image,name=ghcr.io/tilnp/cassetta,push=true,push-by-digest=true,name-canonical=true ",
				" --annotation index:org.opencontainers.image.source=https://github.com/tilnp/cassetta ",
			} {
				if !strings.Contains(ran[1], want) {
					t.Errorf("the build lacks %q: %s", want, ran[1])
				}
			}
			if strings.Contains(ran[1], " -t ") || strings.Contains(ran[1], " --tag ") || strings.Contains(ran[1], "cache") {
				t.Errorf("the build has a tag or a cache: %s", ran[1])
			}
			if left := gitOut(t, r.repo, "ls-files", "--others"); left != "" {
				t.Errorf("files left: %s", left)
			}
		})
	}
}
