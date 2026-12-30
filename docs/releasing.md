# Releasing

How a version of Cassetta is published, for the maintainer. The rules behind it are in [ADR-0032](adr/0032-releases-and-ci.md).

- [Making a release](#making-a-release)
- [What the release run does](#what-the-release-run-does)
- [When a release fails](#when-a-release-fails)
- [Updating what is pinned](#updating-what-is-pinned)

## Making a release

1. **Choose the version.** [SemVer](https://semver.org): the last number for fixes, the middle one for new features and, before 1.0.0, for changes that
   break something. A release candidate (rc) first, such as `v0.2.0-rc.1`, is
   - **required** if `.github/workflows/release.yml`, `scripts/release.sh`, `scripts/docker-test.sh` or the `Dockerfile` changed since the last release:
     `git diff --stat v0.1.0 main -- .github/workflows/release.yml scripts/release.sh scripts/docker-test.sh Dockerfile`, with the last release's tag, lists them;
   - **optional** otherwise, to try the published image on real data.
2. **For a release, not an rc:** in [CHANGELOG.md](../CHANGELOG.md), give what is under `[Unreleased]` its own section
   `## [0.2.0] - YYYY-MM-DD`, with a link at the end of the file, and leave an empty `[Unreleased]` above it. This goes to `main` through a pull request.
   An rc takes its notes from `[Unreleased]`.
3. **Look at the notes** as they will be published: `scripts/release.sh notes v0.2.0`. The About page shows them too, to guests as well, without everything from the paragraph that starts with "**Before you upgrade" to the
   next `###` heading. It knows `###` headings, paragraphs, lists, bold, code and links; `make check` fails if a section has anything else, or says "before you upgrade" elsewhere.
4. **Tag the commit on `main`** and push the tag. This starts the release, and a tag is never moved or used twice. An AI agent asks the owner
   before it does this, each time.

   ```bash
   git switch main && git pull --ff-only
   git tag -a v0.2.0 -m "Cassetta 0.2.0"
   git push origin v0.2.0
   ```

5. **Watch the run** in the repository's Actions tab. When it is green, the image and the GitHub Release are there.

## What the release run does

`.github/workflows/release.yml` runs these jobs, each only if the one before it succeeded:

| Job | What it does |
|---|---|
| Check the tag | The tag is a version, on `main` and higher than every other, has its notes, and isn't published yet |
| Build, push by digest | The image for amd64 and arm64, in the registry but without a tag |
| Test the digest | `scripts/docker-test.sh` on that very image, on an amd64 and on an arm64 machine |
| Tag the tested digest | `0.2.0`, `0.2` and `latest`; an rc gets only `0.2.0-rc.1` |
| Create the GitHub Release | With the notes; an rc is marked as a prerelease |

It doesn't run `make check` again: the commit passed it as a pull request.

## When a release fails

| Where | What is published | What to do |
|---|---|---|
| Before the tagging | Nothing anybody would pull | If GitHub or the registry had a problem: "Re-run failed jobs". Otherwise fix the cause and release the **next** version or rc |
| While tagging | Perhaps some of the image tags | "Re-run failed jobs": it goes on with the same image |
| Creating the GitHub Release | The image, completely | "Re-run failed jobs" |

Once the tag has been checked, "Re-run failed jobs" also works after newer tags. `0.2` and `latest` then stay with a newer release that is out. If
the check itself failed and there is a newer tag by now, that version can't be released any more.

**Don't use "Re-run all jobs"** once the image is tagged. It builds another image, and the run refuses to move `0.2.0` to it, every time. If that has
happened and only the GitHub Release is missing, create it from your machine, signed in with `gh`:

```bash
git switch --detach v0.2.0
scripts/release.sh publish v0.2.0
```

Push one tag at a time: GitHub keeps only one waiting run, and cancels it when a third one comes.

A release with a serious bug isn't taken back: release a fixed version. Whoever upgraded and wants to go back follows
[the deploy guide](deploy.md#going-back-to-an-older-version).

## Updating what is pinned

Actions and base images are pinned to exact content, so they get fixes only when somebody updates the pins.

| What | Where | Who |
|---|---|---|
| GitHub's actions | `.github/workflows/` | Dependabot, once a month, all in one pull request |
| The runtime image (distroless) | `Dockerfile` | Dependabot, once a month |
| Go | `go.mod`, `tools/go.mod`, `tools/actionlint/go.mod`, `Dockerfile` | By hand, together; then `make tzdata notices` |
| Node.js, which only builds the web bundle | `Dockerfile`, together with `engines` in `web/package.json` and `e2e/package.json` | By hand |
| BuildKit | `scripts/release.sh` | By hand |
| actionlint | `tools/actionlint/go.mod` | By hand. Check whether it fits into `tools/go.mod` by now ([#123](https://github.com/tilnp/cassetta/issues/123)) |

Dependabot leaves new Go and Node versions alone. It may also skip a rebuilt image under the same version, so look at those two before a release.
**Change the tag and the digest together:** the digest alone decides what is downloaded. `make docker-test` notices an old Go behind a new tag, but not
an old Node.js. This prints the digest that a tag has now:

```bash
docker buildx imagetools inspect golang:1.27.5-trixie --format '{{.Manifest.Digest}}'
```

The tests in `make check` fail if a pin lacks its digest or SHA, or if the Go versions of `go.mod` and the `Dockerfile` differ.
