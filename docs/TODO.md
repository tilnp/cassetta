# TODO

Every feature and task, with its status. Updated in every change that starts, finishes or defers something.

- **Status:** `todo` · `in progress` · `done` · `deferred` · `blocked`.
- **Done** means all of: tests written (happy **and** error paths), implemented, the whole suite green
  (`make check`), and docs, README, OpenAPI and this file updated (ADR-0023).
- Each milestone is broken into **slices**, each one test → implement → green, usually one commit. Tick a slice
  (`- [x]`) in the commit that makes it green. Slices of later milestones are refined when the milestone starts.
- Each session ends with a **handoff** under its milestone: what was done, the PR, what's next, open questions.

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
| R1 | Release readiness and repo cleanup, in six PRs | – | in progress (part 1) | |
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

### Part 1: tracking (`chore/r1-tracking`)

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
      282 lines now; slice 6 moves the details of the later milestones into their issues.
- [ ] 4. GitHub labels (`bug`, `security`, `feature`, `docs`, `chore`), milestones (`R1`, `Iteration 2`, `Iteration 3`) and
      one tracking issue per milestone.
      Labels and milestones exist (2026-12-23); the tracking issues are created with slice 5's.
- [ ] 5. One issue per open finding, task or idea, after the owner has seen a dry run. Done when every listed item has
      exactly one issue.
- [ ] 6. Workflow in CLAUDE.md, ADR-0023 and ADR-0026: handoffs go in the milestone's issue, slices stay here, review
      findings become issues, the rule for guest weaknesses. Done when every open item here links its issue.
- [x] 7. Repo setting: rebase merge only.

### Part 2: gate and pre-release fixes (`fix/r1-gate-health`)

- [ ] 1. The pre-push gate keeps the full log of a failed run and prints its path. Tests: `internal/buildtest/prepush_test.go`,
      `make hooks-bash32`.
- [ ] 2. Two flaky tests get a real signal instead of timing: `TestPrePushCleansUpAfterASignal/INT_then_INT` and the fixed
      sleeps in `services/auth` and `services/settings`. Done when 200 runs under load are green.
- [ ] 3. `/readyz` without `lastSync`, spec first (ADR-0021, ADR-0017). Test: the 200 and 503 bodies are exactly `status` and
      `version`.
- [ ] 4. A blank `release_artist_name`: a failing test, then the fix, or closed as a false positive.
- [ ] 5. NBSP and invisible characters at artist separators (ADR-0008): the same way.
- [ ] 6. The held-back weaknesses the owner chose to fix, one slice each, failing test first; dropped if not reproducible.

### Part 3: Firefox and WebKit (`test/r1-browsers`)

Before it starts, the owner runs `sudo npx playwright install-deps firefox webkit` in `e2e/`.

- [ ] 1. `E2E_BROWSER` picks the browser for the whole suite; an unknown value fails. Test: `e2e/config.test.ts`.
- [ ] 2. `make e2e-browsers`. Test: `internal/buildtest/makefile_test.go`.
- [ ] 3. Firefox failures, one slice per cause.
- [ ] 4. WebKit failures, the same way. No `test.skip` without the owner's OK.
- [ ] 5. README, CLAUDE.md, ADR-0023. Done when it is green three times in a row.

### Part 4: license and docs (`docs/r1-users`)

- [ ] 1. `LICENSE` (MIT), its ADR and the README section.
- [ ] 2. `THIRD_PARTY_NOTICES`, generated, in the image with `LICENSE`. Test: it fails when a shipped dependency is missing or
      its license isn't allowed.
- [ ] 3. Screenshots from made-up data in a fresh instance; the hook's exception, tested in `precommit_test.go`.
- [ ] 4. README rewrite. Done when its quick start was followed on a clean clone.
- [ ] 5. `docs/deploy.md`: Docker, compose, Nginx Proxy Manager, environment variables, backups, upgrades. Done when every
      command was run.
- [ ] 6. `docs/testing.md`, `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md`, issue and PR templates.

### Part 5: releases and CI (`feat/r1-release-ci`)

- [ ] 1. ADR: SemVer, tags, image tags, what CI and a release run, supply-chain rules.
- [ ] 2. Multi-arch `Dockerfile` with OCI labels. Test: `internal/buildtest`.
- [ ] 3. `docker-test.sh` tests a given image. Test: `dockertest_test.go`.
- [ ] 4. The release guard and notes script: the tag is SemVer, on `main`, has a CHANGELOG section and isn't published yet.
- [ ] 5. Workflow rules enforced by a test: actions pinned by full SHA, read-only permissions by default, never
      `pull_request_target`, no PR text in scripts; `actionlint` in `make check`.
- [ ] 6. `ci.yml`: `make check` and `make e2e-browsers` on PRs, `make docker-test` on PRs into `main`. Done when a PR shows them
      green.
- [ ] 7. `release.yml` on `v*` tags: build, push by digest, test that digest on both architectures, only then tag and
      publish. It first runs in part 6.
- [ ] 8. Docs, ADR-0023 and ADR-0026: CI is the required gate, the hook the early check.

### Part 6: go public (`chore/r1-public`)

- [ ] 1. Visibility checklist: part 1's scans again, plus the issues and the Actions logs; screenshots show demo data; no
      held-back weakness without a fix or the owner's decision.
- [ ] 2. `make bench` within its budgets; CHANGELOG 0.1.0; README status.
- [ ] 3. Full graphify rebuild (`/graphify . --update --force`).
- [ ] 4. The owner makes the repo public; branch protection, Actions settings and private vulnerability reporting right after.
- [ ] 5. `v0.1.0-rc.1` on `main`, asked before it is pushed. Done when its image and prerelease appear and pass.
- [ ] 6. After the merge: `v0.1.0`, asked again. Done when the published image passes `make docker-test`'s checks.

## Iterations 2 and 3

Sliced when they start (CLAUDE.md: the first step of every milestone re-checks its slices). Order (owner,
2026-12-18) and the tests already known:

### Iteration 2

1. **M12 cover art** (moved to the front, owner 2026-12-18; ADR-0022): the `e2e` build adds
   `CASSETTA_E2E_CAA_BASE_URL`.
2. **M9 backup export/import.** Backup format version 1 and a restore test; restore takes
   the job lock, runs `ANALYZE` and bumps `db_generation` above the replaced database's (it only grows: the stats
   cache treats an older generation as a stale read, M7). From M9 on, every milestone that adds or changes a table
   bumps the backup format version and adds a restore test from the previous version (ADR-0019). The docs
   describe restoring a backup made before the upgrade as the way back from one (ADR-0029): `docs/deploy.md`. To check when
   it is planned: whether restoring another user's backup during an upload reaches the problem `account-changed`, which only
   tests reach today.
3. **M10 Rewind.** Its planning starts from the owner's spec, `local/M10-rewind-spec.md` (2026-12-23, not committed). The spec
   says what Rewind shows, not how it is built: M10 still needs an implementation plan (slices, tests, ADRs), approved by the
   owner before any code.
   **The earlier rule is replaced** (owner, 2026-12-23): M10 no longer waits for yes, no or later marks in
   `local/rewind-ideas.md`. The spec decides all 24 ideas: #12 comes later; #11, #19, #23 and #24 are dropped; #22 is
   answered by the spec's periods; the rest are in.
   **Still in force unless the planning changes it:** a guest sees the Rewind item only when their access includes a Rewind
   period; `GET /api/viewer` gains a `rewind` field then, spec first with the Rewind endpoint (not before: nothing dead);
   whatever reveals daily habits is behind its own toggle, off by default, enforced in the service like `guest_heatmap`;
   credits and titles follow ADR-0012.
   **Open, for M10's planning to propose and the owner to decide:**
   - the six questions in the spec's section 8;
   - the spec's addresses assume a hash router; the app uses path routes (`BrowserRouter`, `web/src/App.tsx`);
   - the spec has no day Rewind; the guest setting and the API have a `day` kind today (ADR-0012, ADR-0014);
   - its stored snapshots and aggregates differ from ADR-0013, which has no counters;
   - its lookbacks and its two new guest toggles change ADR-0012 and ADR-0014;
   - it refers to a keyboard shortcut scheme, which doesn't exist before iteration 3, and to a change of the ListenBrainz
     user, which is only an idea now;
   - idea 1's average daily plays isn't among the numbers of its main card: left out on purpose?
4. **M11a changes engine, edit ops, Apply, `cassetta rebuild` (backend).** Its migration adds `changesets`,
   `changes` and `track_release_rules`. Apply takes the job lock and re-warms the all-time totals (M7's handoff:
   Apply's warm-up, like the import's and the sync's, runs after the job lock is released). Slices op by op
   (rename, merge, hide, exclude, split off, set album artist, move track to release), each op's constraint
   collisions first, then the random-merge property test. Collision tests for `track_release_rules` (ADR-0011): a
   primary-key clash keeps the target's rule and drops the source's; a rule that becomes A → A is deleted; creating a
   rule collapses chains to the final target; a move that would form a cycle is rejected when staged. Rebuild takes
   the job lock, runs `ANALYZE`, bumps `db_generation`; the incremental == rebuilt test includes re-mapped listens
   and the orphan cleanup. Split-off of a track must separate listens of one primary artist and title by co-artist
   (ADR-0009's known limitation: David Guetta's two "Together" songs); a test pins it.
   **Guest visibility, a requirement** (owner, 2026-12-23): a guest's tab can keep charts loaded while another tab of the same
   browser signed in and out between two of its viewer checks (PR 9's accepted limit). Before hidden items exist, tabs must
   learn of a sign-in or sign-out at once, e.g. via `BroadcastChannel`; test: two tabs, one signs in and out, the other
   drops its statistics without waiting for a check.
5. **Search** (needed as the editing UI's entity picker): admin only (ADR-0027 amendment 2026-12-13: no guest toggle,
   every operation admin-only and in `TestEveryOperationIsGuarded`'s admin set; incl. `search_keys` for short
   queries).
6. **M11b editing UI and admin panel.** The edit side panel and the staged tray (ADR-0011: preview in a SAVEPOINT,
   Apply final after a `VACUUM INTO` snapshot), on M11a's API and Search's picker; the admin panel lists hidden
   items and merged items.

### Iteration 3

- **Merge suggestions** (same-MBID tier, fuzzy; `credits.mb_match`) and never-split suggestions
  (`resolve.Resolved.NeverSplitSuggestions`, ADR-0008).
- **Themes** (built-in presets, custom editor, contrast check).
- **Keyboard shortcuts** (central registry, help overlay).
- **Polish animations** (owner, 2026-12-15):
  - Custom range inputs slide/fade in to the right of the Custom button when it's selected; skipped under
    prefers-reduced-motion.
  - Overview animations: all-time stat numbers count up from 0 on load; heatmap squares appear column by column from
    left to right. Both skipped under prefers-reduced-motion, and they must not break the skeleton-geometry or fit
    tests.
- **PWA** (owner, 2026-12-23): Cassetta as an app on the phone and the desktop. Not sliced yet.
  - [ ] (a) **Installable** on mobile and desktop: a web app manifest, icons, theme colour, standalone display, and a service worker
        as far as the browsers' install criteria ask for one (check them again when this starts). `index.html` has no icon,
        manifest or theme colour today.
  - [ ] (b) **Offline app shell:** the app opens without a network and shows a clear "server unreachable" state. This needs a
        service worker whatever the install criteria say.
  - **Decided** (owner, 2026-12-23, question 50; [ADR-0030](adr/0030-pwa-app-shell-only.md)): the service worker caches the app
    shell only (`index.html`, its hashed files, the manifest, the icons). No `/api` answer is ever stored, so no statistics are
    viewable offline.
  - **Install criteria and today's caching** (read and checked 2026-12-23): [findings](history/pwa-findings.md). Check the criteria again when
    this starts.
  - **Why no statistics:** the Cache API doesn't follow `no-store`, so whatever a service worker is told to store stays on
    the disk. Its cache belongs to the browser, not to a session: it outlives a sign-out, and the admin and a guest in the same
    browser share it, so stored statistics could show a guest hidden artists (ADR-0012, ADR-0015). The shell names the hashed
    files, so the two must be stored and updated together. The CSP (ADR-0020) needs no change for a manifest and a service worker from
    the same origin.
- **Maintenance:**
  - [ ] Timezone no-op (owner, 2026-12-15, moved from Maintenance): setting the timezone to the value it already
        has must not rebuild `local_ts`. Check both paths: the settings update (`PUT` timezone) is a no-op when the
        zone is unchanged, and startup, which already compares the rules' fingerprint, skips the rebuild when the
        zone and its rules are unchanged (verify). Test: saving the same zone twice causes no rebuild and no
        `db_generation` bump.
  - [ ] The suspected Playwright flake G5 (M8b owner review 2: one failure under `make check` on 2026-12-13, not
        reproduced in 2,078 repeated runs): if it shows again, keep the whole failing output, name the spec, fix it
        test first. Done when it has a named cause and fix, or a further `--repeat-each=30` run stays green.

### Later: ideas, not confirmed

- **M13 artist, album and track detail pages (admin only)** (owner, 2026-12-18): the last milestone of the plan,
  only if the owner confirms it. Admin only like every statistics page past the overview and Rewind (ADR-0012).
- **Changing the ListenBrainz user** (keep or delete the old one's listens; ADR-0016), moved out of iteration 2 and M9 by the
  owner on 2026-12-23. What is already settled, for when it is planned:
  - **Keep** (question 2): the statistics cover the one current account; the catalog is shared. A dormant account of the same
    name is reactivated instead of answering 409 for ever.
  - **Delete:** a typed confirmation, a backup offered first (needs M9), then the account's rows and the orphan cleanup, which
    also deletes home pins and suggestion dismissals that point at removed entities. Tests: none is left behind; a dormant
    account keeps its catalog.
  - **Sync** must read the account again under the job lock, as import does (`TestStartRechecksTheAccountUnderTheLock`).
  - `GET /api/syncs/{id}` reads a dormant account's runs too; decide whether it should.
  - Search hides a dormant account's catalog (ADR-0027).
  - The settings page says "Changing the account comes in a later version." (`web/src/features/settings/SettingsPage.tsx:70`):
    no longer a promise the plan keeps. The owner decides whether the sentence goes (R1 part 2).
