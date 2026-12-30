# 0032. Releases, CI and their supply chain

- **Status:** Accepted; amended 2026-12-29 (the checks of a pull request run in parts) and 2026-12-30 (see
  [Amendment](#amendment-2026-12-30-the-notes-on-the-about-page))
- **Date:** 2026-12-24

## Context

The repository goes public with v0.1.0, and with it a Docker image that others run on their servers. Until now nothing checked a pull request
but the author's own pre-push hook (ADR-0023), and nobody could install Cassetta without building it.

A release is worth attacking: whoever changes a build changes what every user runs. A pull request from a stranger runs its own code on the
runners. Actions and base images are other people's code too, and their tags can be moved to other code at any time.

## Decision

### Versions and tags

- **[SemVer](https://semver.org).** A git tag is `vX.Y.Z` for a release and `vX.Y.Z-rc.N` for a release candidate (rc), nothing else. Before 1.0.0 a
  new minor version may break something; the changelog says what.
- **A tag is on `main`** and higher than every tag before it, by SemVer's order. So an older line gets no patches: the fix is the next
  version. A tag is never moved or used again: after a failed release comes the next number.
- **Image tags** at `ghcr.io/tilnp/cassetta` have no `v`. A release `v0.1.0` gets `0.1.0`, which never moves, and `0.1` and `latest`, which follow
  the newest release. An rc gets only its own, `0.1.0-rc.1`.
- **The notes** of a release are its dated section in `CHANGELOG.md`, `## [X.Y.Z] - YYYY-MM-DD`. An rc uses that section if it is there, else
  `[Unreleased]`, which must not be empty. An rc is a GitHub prerelease and never "latest".
- **An rc comes first** if `release.yml`, `scripts/release.sh`, `scripts/docker-test.sh` or the `Dockerfile` changed since the last release (owner, 2026-12-27).
  Otherwise it is optional, to try the published image on real data.
- **The owner is asked before a tag is pushed**, each time.

### CI

- **`ci.yml` runs on pull requests only:** `make check`, `make e2e-browsers`, and `make docker-test` if the pull request goes into `main`. A new push
  cancels the older run of the same pull request. No retries: a flaky test is fixed.
- **`make check` and `make e2e-browsers` run in parts, at the same time** (owner, 2026-12-29, [#173](https://github.com/tilnp/cassetta/issues/173)):

  | Required check | Its parts |
  |---|---|
  | `make check` | `make check-go`; `make check-web` (web, and the browser tests in Chromium) |
  | `make e2e-browsers` | `make e2e-firefox`; `make e2e-webkit` in two shards |
  | `make docker-test` | none, one job |

  - The rules of `main` ask for a job by its name. So each of the two has a final job with that name, which waits for the parts and passes only if all of them succeeded.
  - **The final job always runs** (`if: always()`) and fails if a part failed, was canceled or was skipped. Otherwise GitHub would skip it after a failure, and it counts a skipped
    required check as passed.
  - A part is a target of the Makefile, so the workflow doesn't say itself what is checked.
  - The parts are chosen by measuring: as few as make a pull request clearly faster. Web has no job of its own, because Go takes longer than web and Chromium together.
  - One job fills the Go cache, `make check-go`, which builds the most.
- A pull request that is moved onto `main` later gets its `docker-test` with its next push. GitHub counts the skipped job as passed.
- The pre-push hook stays (ADR-0023): it is the early check, CI the required one.

### A release

`release.yml` runs on `v*` tags. **One job per privilege**, each only after the one before it:

| Job | May write | Does |
|---|---|---|
| guard | nothing | Checks the tag, its commit, its changelog section, and that it isn't published yet; writes the notes |
| build | packages | Builds amd64 and arm64 and pushes them by digest, without a tag |
| test | nothing | `scripts/docker-test.sh` on that digest, on an amd64 and on an arm64 machine |
| tag | packages | Gives the tested digest its tags |
| publish | contents | Creates the GitHub Release |

- What users get is therefore the very image that was tested. A failure before `tag` leaves an image without a tag, which nobody pulls.
- The logic is in `scripts/release.sh`, which has tests (bash 3.2, like every script). The workflow only calls it.
- Both architectures are built on one amd64 machine: the web bundle is the same for both, and Go cross-compiles. Nothing is emulated.
- `make check` doesn't run again. The commit passed it as a pull request, if that was up to date with `main`: branch protection must ask for that.
- A running release is never canceled.

### Supply chain

`internal/buildtest` checks these rules in `make check`, for every workflow:

- **Actions:** only GitHub's own `checkout`, `setup-go`, `setup-node` and `upload-artifact`, each by its full commit SHA, with the version in a comment.
  Docker and `gh` are called directly. Another action is the owner's decision, recorded here.
- **Triggers:** only `pull_request`, and `push` of `v*` tags. Never `pull_request_target` or `workflow_run`, which run with write access or secrets near
  a stranger's code.
- **Permissions:** `contents: read` by default; a job may write to at most one scope, a job in `ci.yml` to none.
- **No expression (`${{ }}`) in a script.** GitHub pastes its value into the script's text, so a branch name could be a command. Values come in through `env`.
  `shell: bash` everywhere, so that a failing pipe fails its step.
- **No stored credentials:** `checkout` with `persist-credentials: false`. `ci.yml` uses no secret, `release.yml` only its own job's token.
- **GitHub-hosted runners** of a fixed version, and a time limit for every job.
- **Nothing is skipped quietly:** no `continue-on-error`, no condition on a step (but to keep traces after a failure), nothing left out of a matrix. A skipped
  step leaves its job green.
- **Nothing is left out of a pull request's checks:** `ci.yml`'s jobs run every command of `make check` and `make e2e-browsers`, and every shard of one that is divided. The final
  jobs wait for all of them, and their script is tested with every result a part can have.
- **Fixed concurrency groups:** all workflows share the groups' names, so a pull request must not be able to pick that of a running release.
- **No cache in `release.yml`:** a cache is filled by other runs.
- `actionlint` checks the workflows' syntax. Its shellcheck integration is off: it depends on what a machine has installed.
  It is pinned in `tools/actionlint/go.mod`, apart from the other tools, until it compiles with their yaml version
  ([#123](https://github.com/tilnp/cassetta/issues/123)).

And for the image: **every base image is pinned by digest**, next to its tag, and so is the BuildKit image that builds a release. The Dockerfile names no
`# syntax` image, which would be one more moving download.

**Dependabot** proposes new actions and base images once a month. Go and npm dependencies stay manual: they need `make notices` (ADR-0031). So do new Go
versions, which change in several files together.

**It ignores every new Node version too,** also minor ones and patches (owner, 2026-12-24). Node only builds the web bundle and isn't in the image, so an old one is no
weakness of a running Cassetta. It is updated by hand: the `Dockerfile` together with `engines` in `web/package.json`.

## Consequences

- Building the image needs Docker 25 or newer: without a `# syntax` image, Docker's own frontend has to know `HEALTHCHECK --start-interval`.
- A release costs one tag, but nothing is published if any step before `tag` fails.
- Pins go stale: without the monthly updates the base images miss their fixes. [releasing.md](../releasing.md)
  says how to update them by hand.
- An image runs on arm64 for the first time in the release run, which tests it before it gets a tag. Where a failure is likely, after a change of how the image is
  built or tested, an rc is required.
- An image can't be traced to its build with a signature. A build attestation is an idea for after v0.1.0
  ([#122](https://github.com/tilnp/cassetta/issues/122)).

## Amendment (2026-12-30): the notes on the About page

Owner decision for the About page (#179). It shows what the running version changed: the section of `CHANGELOG.md` that the release's notes are made of, chosen the same way (an rc's own section, else
`[Unreleased]`).

- **Built in.** The image's build gives the web app its version and the changelog; the page carries the section as data. Nothing is fetched, from GitHub or from anywhere else (ADR-0020).
- **Without "Before you upgrade",** since guests read the page too.
- **Never as HTML.** Our own code reads the few forms of Markdown the changelog uses and fails the build on others, which `make check` tries for every section.
- **A development build** has no such section and shows none. `make docker-test` builds an rc's version, so that the page is checked in the image.
