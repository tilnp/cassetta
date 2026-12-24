# TODO

The plan: milestones, features and the slices of the current milestone. Everything still open has a
[GitHub issue](https://github.com/tilnp/cassetta/issues), which holds its details, handoffs and review results.
Updated in every change that starts, finishes or defers something.

- **Status:** `todo` · `in progress` · `done` · `deferred` · `blocked`.
- **Done** means all of: tests written (happy **and** error paths), implemented, the whole suite green
  (`make check`), and docs, README, OpenAPI and this file updated (ADR-0023).
- Each milestone is broken into **slices**, each one test → implement → green, usually one commit. Tick a slice
  (`- [x]`) in the commit that makes it green. Slices of later milestones are refined when the milestone starts.
- Each session ends with a **handoff**, a comment on its milestone's issue: what was done, the PR, what's next, open questions.

## Milestones

| # | Milestone | Iter. | Status | PR |
|---|---|---|---|---|
| M0 | Foundations: spikes, repo, docs, ADRs | 1 | done | #1 |
| M1 | Walking skeleton: config, server, errors, health, headers, SPA, Docker | 1 | done | #2 |
| M2 | Domain core: keys, credit splitting, resolution, local time | 1 | done | #3 |
| M3 | Persistence + ingest | 1 | done | #4 |
| M4 | Auth, first-run setup, settings | 1 | done | #5 |
| M5 | Export import | 1 | done | #6 |
| M6 | Sync with ListenBrainz | 1 | done | #7 |
| M7 | Stats API | 1 | done | #8 |
| M8a | Frontend: app shell, auth, setup, import, admin settings | 1 | done | #11 |
| M8b | Frontend: homepage (timeframes, heatmap, totals, top lists) | 1 | done | #13, #12 |
| I1R | Iteration 1 review: full-area bug review and security review (findings only) | 1 | done | #14 |
| I1F | Iteration 1 fix phase: 10 fix PRs | 1 | done | #15, #16, #17, #18, #19, #20, #21, #22, #24, #25 |
| R1 | Release readiness and repo cleanup, in six PRs | – | done | #115, #119, #120, #121, #124, #126 |
| M12 | Cover art proxy | 2 | todo | |
| M9 | Backup export/import | 2 | todo | |
| M10 | Rewind (planned from the owner's spec, `local/M10-rewind-spec.md`) | 2 | todo | |
| M11a | Changes engine, edit ops, Apply, `cassetta rebuild` (backend) | 2 | todo | |
| Search | Search (admin only, ADR-0027): the editing UI's entity picker | 2 | todo | |
| M11b | Editing UI (edit side panel, tray), admin panel (hidden items, merged items) | 2 | todo | |
| Iter. 3 | Merge suggestions, themes, keyboard shortcuts, polish animations, maintenance | 3 | todo | |
| M13 | Artist, album and track detail pages (admin only): an idea, not confirmed | – | idea | |

## Features

| Feature | Priority | Iter. | Milestones | Status | PR |
|---|---|---|---|---|---|
| First-run setup: admin login, LB username in the UI | P0 | 1 | M4, M8 | done | #5 (API), #11 (UI) |
| ListenBrainz export import (secure) | P0 | 1 | M5, M8 | done | #6 (API), #11 (UI) |
| Periodic sync + manual trigger + status | P0 | 1 | M6, M8 | done | #7 (API), #11 (UI) |
| Entity model, credit splitting, match keys | P0 | 1 | M2, M3 | done | #3, #4 |
| Homepage: heatmap, all-time stats, top tracks/artists/albums (expandable, paginated) | P0 | 1 | M7, M8 | done | #8 (API), #12, #13 (UI) |
| Timeframes + admin control of guest-visible timeframes | P0 | 1 | M4, M7, M8 | done | #5, #8, #11, #12, #13 |
| Guest read-only access, enforced server-side | P0 | 1 | M4, M7 | done | #5, #8 |
| Health checks (`/livez`, `/readyz`, `cassetta healthcheck`) | P0 | 1 | M1 | done | #2 |
| Accessibility baseline, view-state model, exact skeletons | P0 | 1 | M8 | done | #11, #12, #13 |
| Docker image | P0 | 1 | M1, M8 | done (published images: R1 part 5) | #2 |
| Backup export + import | P1 | 2 | M9 | todo | |
| Change LB user (keep / delete) | – | later | | idea (not planned) | |
| Rewind (any period) | P1 | 2 | M10 | todo | |
| Entity editing: rename, merge, hide, exclude, split off, set album artist, move track to release; staged tray | P1 | 2 | M11a, M11b | todo | |
| `cassetta rebuild` (edits survive key changes) | P1 | 2 | M11a | todo | |
| Cover art proxy | P2 | 2 | M12 | todo | |
| Admin panel: hidden items, merged items | P1 | 2 | M11b | todo | |
| Themes (built-in presets, custom editor, contrast check) | P2 | 3 | Iter. 3 | todo | |
| Keyboard shortcuts (central registry, help overlay) | P2 | 3 | Iter. 3 | todo | |
| Search (admin only, ADR-0027; the editing UI's entity picker) | P1 | 2 | Search | todo | |
| Merge suggestions (same-MBID tier, fuzzy; `credits.mb_match`) and never-split suggestions (`resolve.Resolved.NeverSplitSuggestions`, ADR-0008) | P3 | 3 | Iter. 3 | todo | |
| Artist, album and track detail pages (admin only) | P3 | later | M13 | idea (not confirmed) | |
| Other importers (Spotify, Last.fm, Maloja) | P4 | later | | deferred | |

## History

Finished milestones, reviews, the fix phase and all 50 questions with their answers: [docs/history/](history/README.md).

## R1 Release readiness and repo cleanup

Tracking issue: [#112](https://github.com/tilnp/cassetta/issues/112).
Six PRs titled "R1 (part N)", each from `main` after the previous one is merged, each under 80 commits, with a pause for
the owner's review in between. Planned and approved on 2026-12-23. A session does one part. If something doesn't match
the plan, stop and ask.

**Owner decisions (2026-12-23):**

- License: MIT. The repo goes public as it is, history included.
- The public `/readyz` body holds only `status` and `version`.
- M13 (detail pages) stays an idea.
- This file's history moves to `docs/history/`.
- `make e2e-browsers` (Firefox and WebKit) runs before every PR and in CI; `make check` stays Chromium only.
- The NBSP separator and the blank `release_artist_name` findings are verified and fixed before v0.1.0.
- A weakness that a guest or an unauthenticated visitor can exploit is never a public issue while unfixed: it is fixed
  before the repo goes public or goes into a private security advisory. Admin-only weaknesses are filed openly.
- Screenshots in `docs/images/` (PNG, at most 1 MiB) are allowed by the pre-commit hook. Docker, compose and proxy
  examples are documentation; only personal deploy setups stay uncommitted.
- Images for amd64 and arm64. CI runs on PRs only. The pre-push hook stays after CI exists.
- Background polls count as session activity; the 30-day absolute limit (ADR-0015) caps it. No change, no issue.

### Part 1: tracking (`chore/r1-tracking`), done, [PR #115](https://github.com/tilnp/cassetta/pull/115)

- [x] 1. Docs, one commit each, `make check` green:
  - [x] 1a. This plan; question 50 answered: ADR-0030, digest.
  - [x] 1b. The LB user change becomes an idea, not planned: out of iteration 2 and M9; ADR-0016 says so.
  - [x] 1c. M10's planning starts from the owner's spec.
  - [x] 1d. The old yes/no/later decision for M10 is replaced; what the spec leaves open is listed.
  - [x] 1e. Demo numbers replace real listen counts in docs and fixtures, in the real proportions; percentages, timings and
        the sizes of single listens stay as measured (ADR-0006 says so). Done when a search for every old number finds
        nothing in the tree.
  - [x] 1f. Koito: no adapted code, so no notice; the README claim goes, CLAUDE.md's rule covers the future.
- [x] 2. Secret scan of the full history (every branch and every PR's commits, dropped ones included) and of the PR texts.
      Done 2026-12-23 with gitleaks v8.30.1, before this part's own commits: 2,099 commits, no secret. Its five hits are lines of the
      compressed OpenAPI spec in `internal/api/gen/gen.go`. No commit message or PR text names the predecessor project.
- [x] 3. Archive: this file's history moves to `docs/history/`, stale status rows are fixed, references repointed. Done
      when every old line exists somewhere or is a listed status fix, links resolve, and this file is at most about 250
      lines.
- [x] 4. GitHub labels (`bug`, `security`, `feature`, `docs`, `chore`), milestones (`R1`, `Iteration 2`, `Iteration 3`) and
      one tracking issue per milestone.
- [x] 5. One issue per open finding, task or idea, after the owner has seen a dry run. Done when every listed item has
      exactly one issue. 89 issues: 26 tasks and ideas, 63 findings. Three findings of the review were already fixed.
- [x] 6. Workflow in CLAUDE.md, ADR-0023 and ADR-0026: handoffs go in the milestone's issue, slices stay here, review
      findings become issues, the rule for guest weaknesses. Done when every open item here links its issue.
- [x] 7. Repo setting: rebase merge only.

### Part 2: gate and pre-release fixes (`fix/r1-gate-health`)

Issue: [#26](https://github.com/tilnp/cassetta/issues/26). Done: PR [#119](https://github.com/tilnp/cassetta/pull/119).

Slices re-checked on 2026-12-23. The hook's test comes before the hook's change, which needs it reliable.

- [x] 1. `TestPrePushCleansUpAfterASignal/INT_then_INT` waits for a real signal instead of a time ([#59](https://github.com/tilnp/cassetta/issues/59)).
      Reproduced: under load the stand-in gate's shell lost the signal in one run of ten, not the hook. 200 of 200 runs under
      load are green. Test: `internal/buildtest/prepush_test.go`.
- [x] 2. The pre-push gate, tests in `prepush_test.go` and `make hooks-bash32`:
  - [x] 2a. It runs in a process group of its own; the hook ends what is left of it when `make check` has exited, or on a
        signal, and returns its status. Done when a leftover child is gone and the push ends within seconds.
  - [x] 2b. It keeps the full log of a failed run, the newest ten, and prints its path. Done when the log holds the whole output
        and no leftover process can hold the push up.
- [x] 3. The fixed sleeps in `services/auth` and `services/settings` ([#60](https://github.com/tilnp/cassetta/issues/60)) become a real signal
      (`testing/synctest`). Done when 200 of 200 runs under load are green. The same kind elsewhere: [#116](https://github.com/tilnp/cassetta/issues/116), in
      part 5 or 6.
- [x] 4. `/readyz` without `lastSync`, spec first (ADR-0021, ADR-0017). Test: the 200 and 503 bodies are exactly `status` and
      `version`.
- [x] 5. A blank `release_artist_name` ([#63](https://github.com/tilnp/cassetta/issues/63)): a failing test in `lbjson_test.go`, then the fix, or closed as a
      false positive.
- [x] 6. White space and invisible characters at artist separators (ADR-0008): a failing test in `credits/split_test.go`, then
      the fix. An invisible character with no space separates nothing (owner, 2026-12-23).
- [x] 7. The held-back weaknesses the owner chose to fix (`local/held-back.md`), failing test first; dropped if not
      reproducible. Items 1 and 2 are slices 6 and 4; 6 and 7 are accepted limits (ADR-0015).
  - [x] 7a. Item 3.
  - [x] 7b. Item 4, first half.
  - [x] 7c. Item 4, second half.
  - [x] 7d. Item 5.
- [x] 8. `/code-review`, `/security-review`, a fresh `bug-reviewer` pass per changed area, `make bench`, `make docker-test`, PR
      ([#119](https://github.com/tilnp/cassetta/pull/119)). The findings that aren't fixed are #117 and #118.

### Part 3: Firefox and WebKit (`test/r1-browsers`)

Issue: [#27](https://github.com/tilnp/cassetta/issues/27). Done: PR [#120](https://github.com/tilnp/cassetta/pull/120).

Slices re-checked on 2026-12-24. Both browsers start here, and `make check` is green on `main`.

**Rules for the failures (owner, 2026-12-24):**

- A product bug is fixed test-first. One that needs a design decision stops the work and is asked.
- A layout check that is off by 1 px or less in Firefox or WebKit may allow up to 1 px there; Chromium's value stays.
- No `test.skip` and no removed check without the owner's OK. No retries.
- `make e2e` always runs Chromium, whatever `E2E_BROWSER` says, so the gate can't pass without it. The Docker smoke stays
  Chromium only.

- [x] 1. `E2E_BROWSER` (`chromium`, the default, `firefox` or `webkit`) picks the browser for every project of the suite; an unknown
      value fails and names the allowed ones. Test: `e2e/config.test.ts`.
- [x] 2. `make e2e-browsers` installs Firefox and WebKit and runs the suite in each; `make check` runs Chromium only. Test:
      `internal/buildtest/makefile_test.go`.
- [x] 3. Firefox failures, one slice per cause. The first full run (2026-12-24): 1 of 146 failed. Done when the suite is green in
      Firefox.
  - [x] 3a. A line height of 13 px × 1.42857 is computed as 18.5667px (Firefox) or 18.571428px (WebKit), not Chromium's 18.5714px:
        rounding, so those two may differ by 0.01 px. Test: `home.spec.ts`, "the #1 tile's text is the overview's #1 tile's".
- [x] 4. WebKit failures, the same way: every axe check and 3a's. Done when the suite is green in WebKit.
  - [x] 4a. Product bug: the reduced-motion rule gives every element a 0.01 ms transition, also those that had none. A change of the
        color scheme then starts dozens, and WebKit's text follows about 100 ms late. Test: `a11y.spec.ts`, no transition runs, in
        every browser.
- [x] 5. README, CLAUDE.md, ADR-0023, architecture.md. Done when `make e2e-browsers` is green three times in a row.
- [x] 6. `/code-review` (`/security-review` only if auth, import or guest code changed), `make docker-test`, PR.

### Part 4: license and docs (`docs/r1-users`)

Issue: [#28](https://github.com/tilnp/cassetta/issues/28). Done: PR [#121](https://github.com/tilnp/cassetta/pull/121).

Slices re-checked on 2026-12-24; planned in detail and approved by the owner the same day.

**Owner decisions (2026-12-24):**

- The license allowlist: MIT, BSD-2-Clause, BSD-3-Clause, ISC, Apache-2.0, 0BSD, CC0-1.0, Unlicense, BlueOak-1.0.0 and SQLite's
  public-domain dedication. Anything else stops the work and is asked.
- The documented commands run in a throwaway Docker-in-Docker container, pinned by digest and removed afterwards.
- Screenshots show invented names from `internal/synth`. The README's reference text moves to `docs/usage.md`.
- `SECURITY.md` names GitHub's private reporting only.
- The quick start's sign-in over plain HTTP is checked at `localhost` and at a LAN address, in all three browsers. Where it fails
  without HTTPS, the docs say so before the first sign-in step.

- [x] 1. License:
  - [x] 1a. `LICENSE` (MIT), ADR-0031, digest, README section. Done when the text is SPDX's MIT text with the copyright line.
  - [x] 1b. Settings › Info shows the license (design.md). Test: `SettingsPage.test.tsx`, guest and admin.
  - [x] 1c. The deploy rule: examples are documentation, only personal setups stay in `local/`. Done when no tracked text
        outside `docs/history/` forbids examples.
- [x] 2. `THIRD_PARTY_NOTICES` (`internal/gen/notices`):
  - [x] 2a. A license is recognised from its text and checked against the allowlist. Test: each allowed one; GPL, MPL and
        unknown texts are refused.
  - [x] 2b. The Go modules in the binary, for amd64 and arm64, and the Go toolchain. Test: a module without a license fails.
  - [x] 2c. The npm packages in the bundle. Test: a package without a license text fails.
  - [x] 2d. `make notices` and the committed file. Test, in `make check`: it is what the generator writes now.
  - [x] 2e. `LICENSE` and the notices in the image, in `/licenses/`. Test: `docker-test.sh`, `dockertest_test.go`.
- [x] 3. Screenshots:
  - [x] 3a. The pre-commit hook allows PNG files in `docs/images/`, at most 1 MiB. Test: `precommit_test.go`.
  - [x] 3b. Invented names in `internal/synth`, and days that differ (evenly spaced listens make a heatmap of one color). Test:
        unique, the same for a seed; the benchmarks' listens don't change.
  - [x] 3c. `make screenshots`: a synth export in a fresh instance with the fake ListenBrainz. Test: it imports without rejects.
  - [x] 3d. The images. Done when each was looked at and shows only invented names.
- [x] 4. User docs:
  - [x] 4a. Test: every relative link and anchor in the tracked Markdown files resolves.
  - [x] 4b. `docs/usage.md`, from the README. Done when every moved paragraph has a new home.
  - [x] 4c. `docs/deploy.md`: Docker, compose, environment variables. Test: `config_test.go`. Done when every command was run.
  - [x] 4d. `docs/deploy.md`: Nginx Proxy Manager. Done when an import over 1 MiB, the sign-in limit and the trusted proxy were
        checked through a real container.
  - [x] 4e. `docs/deploy.md`: backups, upgrades, going back. Done when every command was run.
  - [x] 4f. README rewrite. Done when its quick start was followed on a clean clone.
- [x] 5. Project docs:
  - [x] 5a. `docs/testing.md`. Done when every target it names exists and was run.
  - [x] 5b. `CONTRIBUTING.md`. Done when its setup was followed on a clean clone.
  - [x] 5c. `SECURITY.md`: private reporting, scope, the limits the ADRs accept.
  - [x] 5d. `CHANGELOG.md`.
  - [x] 5e. Issue and PR templates. Test: the YAML parses and has the keys GitHub requires.
- [x] 6. `/code-review` (`/security-review` only if auth, import or guest code changed), `make docker-test`, `make e2e-browsers`, PR.

### Part 5: releases and CI (`feat/r1-release-ci`)

Issue: [#29](https://github.com/tilnp/cassetta/issues/29). Done: PR [#124](https://github.com/tilnp/cassetta/pull/124).

Slices re-checked on 2026-12-24; planned in detail and approved by the owner the same day.

**Owner decisions (2026-12-24):**

- `ci.yml` comes last. Its PR opens as a draft without `WIP:`, because only a PR can show CI green, and is marked ready once it is.
- An rc's notes are the CHANGELOG's `[X.Y.Z]` section, else a non-empty `[Unreleased]`. A release needs its own dated `[X.Y.Z]` section.
- Image tags of a release: `0.1.0`, `0.1` and `latest`. An rc gets only its own, `0.1.0-rc.1`.
- Base images are pinned by digest. Dependabot updates the pinned actions and base images only, monthly.
- Build attestation: not in R1.
- No tag is pushed without asking. A CI failure is never solved with a retry or a skip.

Tests are in `internal/buildtest` unless another place is named.

- [x] 1. ADR-0032 (releases, CI, supply-chain rules), digest; ADR-0026 and CLAUDE.md: the draft PR, tags are asked for. Done when every
      rule can be checked against the code.
- [x] 2. The image:
  - [x] 2a. Base images pinned by digest, no moving Dockerfile frontend. Test: `dockerfile_test.go`, also that the Go and Node versions are
        `go.mod`'s and `package.json`'s.
  - [x] 2b. amd64 and arm64, cross-compiled without emulation. Test: the same; done when a local arm64 build holds an arm64 binary.
  - [x] 2c. OCI labels. Test: the same.
- [x] 3. `docker-test.sh`, test `dockertest_test.go`:
  - [x] 3a. `DOCKER_TEST_IMAGE`, a tag or a digest, is tested instead of a new build.
  - [x] 3b. The image's architecture is the machine's and its binary's; the version label is what `cassetta version` prints.
- [x] 4. `scripts/release.sh`, test `release_test.go`, also on bash 3.2:
  - [x] 4a. `guard`: only `vX.Y.Z` and `vX.Y.Z-rc.N`; the version and the image tags that follow from it.
  - [x] 4b. `guard`: the tag is on `main`, higher than every other, has a CHANGELOG section and isn't published yet.
  - [x] 4c. `notes`: the section, its relative links made absolute.
  - [x] 4d. `tag`: the tested digest gets the image tags; an exact tag never moves.
  - [x] 4e. `publish`: the GitHub Release; an rc is a prerelease.
- [x] 5. Rules:
  - [x] 5a. For workflows: actions pinned by full SHA, read-only by default, never `pull_request_target`, no expression in a script, no
        stored credentials, hosted runners, timeouts. Test: `workflows_test.go`, each rule with an example it refuses.
  - [x] 5b. Dependabot for the actions and base images. Test: the same.
- [x] 6. `release.yml` on `v*` tags. It first runs in part 6.
  - [x] 6a. One job per privilege: guard, build and push by digest, test that digest on both architectures, tag, publish. Test:
        `workflows_test.go`.
  - [x] 6b. `actionlint` in `make check`, in a module file of its own (owner, 2026-12-24; [#123](https://github.com/tilnp/cassetta/issues/123)). Test: `makefile_test.go`.
  - [x] 6c. A rehearsal against a local registry. Done when the tags there have the digest that was built and tested.
- [x] 7. Docs: `docs/releasing.md`; ADR-0023 and ADR-0026: CI is the required gate, the hook the early check. Done when no current document
      says that there is no CI.
- [x] 8. `/code-review`, `/security-review`, `make docker-test`, `make e2e-browsers`.
- [x] 9. CI:
  - [x] 9a. `ci.yml`: `make check` and `make e2e-browsers` on PRs, `make docker-test` on PRs into `main`. Test: `workflows_test.go`. The PR
        opens as a draft.
  - [x] 9b. What the runners show. A fixed sleep in a test that flakes there ([#116](https://github.com/tilnp/cassetta/issues/116)) becomes a real signal. Done
        when the PR shows all three jobs green. They showed two other causes: the stats' skeleton was a line taller with a wide font
        (test: `home.spec.ts`), and axe scanned `/settings` while it was replaced (`a11y.spec.ts`). No fixed sleep flaked: #116 stays
        for part 6.

### Part 6: go public (`chore/r1-public`)

Issue: [#30](https://github.com/tilnp/cassetta/issues/30). Done: PR [#126](https://github.com/tilnp/cassetta/pull/126).

Slices re-checked on 2026-12-24; planned in detail and approved by the owner the same day.

**Owner decisions (2026-12-24):**

- Dependabot keeps ignoring new Node versions (ADR-0032).
- README and the deploy guide switch to the published image in this PR, which is merged right before v0.1.0.
- A second rc is needed if `release.yml`, `scripts/release.sh`, `scripts/docker-test.sh` or the `Dockerfile` differs between rc.1 and `main`
  after the merge.
- The settings page no longer promises that the account can be changed later ([#45](https://github.com/tilnp/cassetta/issues/45)).
- The ruleset "protect main" gets the missing rules; there is no classic branch protection next to it.
- `v0.1.0-rc.1` tags `main` as it is before this PR. What it shows is fixed here. No tag is pushed without asking.

- [x] 1. ADR-0032: Node is build-only and updated by hand. Done when the ADR, `dependabot.yml` and `releasing.md` say the same.
- [x] 2. Visibility checklist, over every branch, PR ref and dropped commit, the texts of issues and PRs with their old versions, and the Actions logs
      and artifacts: no secret, no personal data, no trace of the predecessor project; screenshots show demo data; every held-back weakness has a fix
      or a decision; no open finding describes a weakness that a guest can exploit. Done when each line has a result, in the issue.
- [x] 3. The sentence on the settings page goes ([#45](https://github.com/tilnp/cassetta/issues/45)). Test: `SettingsPage.test.tsx`.
- [x] 4. The fixed sleeps in tests become real signals ([#116](https://github.com/tilnp/cassetta/issues/116)). Done when each test passes 200 of 200 runs under load.
  - [x] 4a. The upload that waits for the job lock (`cmd/cassetta/import_test.go`).
  - [x] 4b. The body being received, and the sign-out that waits (`cmd/cassetta/session_test.go`).
  - [x] 4c. The stop during startup (`cmd/cassetta/startupstop_test.go`).
  - [x] 4d. The two in `internal/api/upload_test.go`.
  - [x] 4e. The write that is finished (`internal/persistence/sqlite/shortwrite_test.go`).
  - [x] 4f. The two lock waits in `internal/services/importexport/start_test.go`.
- [x] 5. `make bench`. Done when every budget is met and nothing was skipped. All met: 12,616 listens/s stored, 21 MiB of heap at most, p95 at most
      196 ms, totals 355 ms. A whole import is 10 % slower than when it was first measured: [#125](https://github.com/tilnp/cassetta/issues/125).
- [x] 6. Texts for v0.1.0:
  - [x] 6a. CHANGELOG `[0.1.0]`. Done when `scripts/release.sh notes v0.1.0` prints it.
  - [x] 6b. README and SECURITY.md. Done when no current text says that nothing is released.
  - [x] 6c. `docs/deploy.md` with the published image. Its commands are run in slice 11.
- [x] 7. `/graphify . --update`; `--force` only if the overwrite guard blocks and the dropped nodes come from rewritten docs. It blocked over six
      nodes, all from the rewritten README, so it was forced.
- [x] 7a. The separator right before a feat. part goes with it, in brackets and outside them ([#106](https://github.com/tilnp/cassetta/issues/106),
      owner decisions 2026-12-24, before v0.1.0 fixes the keys; ADR-0010 amendment). Tests: `TestSeparatorLeftAtABracketsEnd`,
      `TestCommaOrSlashBeforeAFeat`, `TestCommaOrSlashBeforeSeveralFeats`, `TestAPartTakesOneSeparator`, golden rows.
- [x] 8. The owner makes the repo public.
- [x] 9. The settings that ADR-0032 relies on. Done when GitHub's API shows each one, and a draft PR lists CI's three jobs as required.
  - [x] 9a. `main`: a PR is required, with CI's three jobs green, the branch up to date and a linear history; the admin is bound too.
  - [x] 9b. `v*` tags can't be changed or deleted. Immutable releases on.
  - [x] 9c. Actions: only the four we use, pinned by full SHA, a read-only token; runs of outside contributors need approval.
  - [x] 9d. Private vulnerability reporting, Dependabot alerts, secret scanning with push protection; description, topics, social preview.
- [x] 10. `v0.1.0-rc.1` on `main`, asked before it is pushed. Done when every job of the release run is green, the first test on arm64 included.
- [x] 11. What rc.1 published: a prerelease and only its own image tag, with the tested digest, for amd64 and arm64. The image package was
      public at once, like the repo it comes from. Done when both platforms can be pulled without signing in, `docker-test.sh` passes on the pulled
      image, and the commands of README and the deploy guide were run with it. All passed; nothing to fix.
- [x] 12. `/code-review` (`/security-review` only if the diff touches its areas), `make docker-test`, `make e2e-browsers`; the PR is marked ready. The
      reviews found five mistakes in 7a, all fixed. CI's first run showed a test with a stopwatch, which now counts instead.
- After the merge: a second rc if needed, then `v0.1.0`, each asked again. The result is in the issue, because this file is merged before it.

## Iterations 2 and 3

Sliced when they start (CLAUDE.md: the first step of every milestone re-checks its slices). The issues hold what is decided
and the tests already known.

**Iteration 2** ([#113](https://github.com/tilnp/cassetta/issues/113)), in this order (owner, 2026-12-18):

1. M12 cover art proxy: [#31](https://github.com/tilnp/cassetta/issues/31)
2. M9 backup export and import: [#32](https://github.com/tilnp/cassetta/issues/32)
3. M10 Rewind, planned from the owner's spec: [#33](https://github.com/tilnp/cassetta/issues/33)
4. M11a changes engine, edit operations, Apply, rebuild (backend): [#34](https://github.com/tilnp/cassetta/issues/34)
5. Search, the editing UI's entity picker: [#35](https://github.com/tilnp/cassetta/issues/35)
6. M11b editing UI and admin panel: [#36](https://github.com/tilnp/cassetta/issues/36)

**Iteration 3** ([#114](https://github.com/tilnp/cassetta/issues/114)):

- Merge and never-split suggestions: [#37](https://github.com/tilnp/cassetta/issues/37)
- Themes: [#38](https://github.com/tilnp/cassetta/issues/38)
- Keyboard shortcuts: [#39](https://github.com/tilnp/cassetta/issues/39)
- Polish animations: [#40](https://github.com/tilnp/cassetta/issues/40)
- PWA ([ADR-0030](adr/0030-pwa-app-shell-only.md)): [#41](https://github.com/tilnp/cassetta/issues/41)
- Maintenance: the timezone no-op [#42](https://github.com/tilnp/cassetta/issues/42), the suspected Playwright flake [#43](https://github.com/tilnp/cassetta/issues/43)

**Later, ideas, not confirmed:** detail pages (M13) [#46](https://github.com/tilnp/cassetta/issues/46), changing the ListenBrainz user [#47](https://github.com/tilnp/cassetta/issues/47), other
importers [#48](https://github.com/tilnp/cassetta/issues/48).

**Findings not fixed yet:** the open issues labelled
[`bug`](https://github.com/tilnp/cassetta/issues?q=is%3Aissue+is%3Aopen+label%3Abug) and
[`chore`](https://github.com/tilnp/cassetta/issues?q=is%3Aissue+is%3Aopen+label%3Achore).
