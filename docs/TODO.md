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
| M12 | Cover art proxy | 2 | done | #129 |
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
| Cover art proxy | P2 | 2 | M12 | done | #129 |
| Admin panel: hidden items, merged items | P1 | 2 | M11b | todo | |
| Themes (built-in presets, custom editor, contrast check) | P2 | 3 | Iter. 3 | todo | |
| Keyboard shortcuts (central registry, help overlay) | P2 | 3 | Iter. 3 | todo | |
| Search (admin only, ADR-0027; the editing UI's entity picker) | P1 | 2 | Search | todo | |
| Merge suggestions (same-MBID tier, fuzzy; `credits.mb_match`) and never-split suggestions (`resolve.Resolved.NeverSplitSuggestions`, ADR-0008) | P3 | 3 | Iter. 3 | todo | |
| Artist, album and track detail pages (admin only) | P3 | later | M13 | idea (not confirmed) | |
| Other importers (Spotify, Last.fm, Maloja) | P4 | later | | deferred | |

## History

Finished milestones, reviews, the fix phase and all 50 questions with their answers: [docs/history/](history/README.md).

R1 done, v0.1.0 released 2026-12-24 → [docs/history/r1-release-readiness.md](history/r1-release-readiness.md), [#30](https://github.com/tilnp/cassetta/issues/30).

## M12 Cover art

Issue: [#31](https://github.com/tilnp/cassetta/issues/31). Branch `feat/m12-cover-art`, one PR. Planned and approved on 2026-12-25; the
decisions are in [ADR-0022](adr/0022-cover-art.md#amendment-2026-12-25-the-design-for-m12). If something
doesn't match the plan, stop and ask. If it outgrows one PR (80 commits), part 1 opens
and the work goes on in a branch stacked on it, rebased once part 1 is merged (owner, 2026-12-25).

**Start**

- [x] 0a. These slices, checked against the ADRs and the schema.
- [x] 0b. ADR-0012, 0019, 0020, 0022 and 0028 amended, digest, `schema.md`. Test: `TestDocLinksResolve`.

**A. Reaching the archive** (`internal/outbound`, `internal/caaclient`, `internal/caafake`)

- [x] 1. `Policy.Subdomains`. `TestClientAllowsSubdomains`: `dn1.ca.archive.org` passes; `evilarchive.org`, `archive.org.evil.test`,
      http, another port and user info are refused before a dial.
- [x] 2. `TestRedirectToAPrivateAddressIsRefused`: a redirect to an allowed subdomain whose DNS answer is private, also one that
      changes between lookups. It pins the check in the dialler's `Control` hook, so it passes at once.
- [x] 3. `caafake`: the redirect chain, 404, 429, 503, slow and broken bodies. One test per behaviour.
- [x] 4. The endpoint by build. `TestDefaultBuildIgnoresTheE2EBaseURL`, and with `-tags e2e` that it is used (`E2E_GO_PKGS`).
- [x] 5. `Front`. Tests: address, User-Agent without the contact, 2 MiB cap, cut-off body; 404, 429 and 503 with `Retry-After`, another
      status and a refused redirect as typed errors; no error text quotes the address.
- [x] 6. `CheckJPEG`. Tests: a valid one; PNG, HTML and a truncated one refused; a header that claims 65,000 × 65,000 refused without
      allocating; more than 100 scans refused; `FuzzCheckJPEG`.

**B. Which cover belongs to what** (`persistence`, `services/art`, `importexport`, `lbsync`, `cmd`)

- [x] 7. Migration `00006_covers.sql`. `TestInitSchema`; the cascades; up and down on a filled database.
- [x] 8. `isMBID` moves from `ingest` to `internal/domain/mbid`, its test with it.
- [x] 9. The choice as a pure function. Table tests for the rules, ties, IDs that aren't canonical, hidden and excluded albums; a
      property test: the order of the listens doesn't matter.
- [x] 10. The store: grouped reads on the read pool, streamed (ADR-0018: memory never grows with the listens), only the
      differences written, in short transactions. `TestEachCover`, `TestReplaceCovers`.
- [x] 11. `Recompute`. Tests: a second run writes nothing and leaves `db_generation`; a re-mapped listen changes the cover;
      incremental equals from scratch.
- [x] 12. It runs at the end of an import and a sync, before the outcome is stored. Tests: called when listens changed; a failure is
      logged and leaves the outcome; a shutdown cancels it.
- [x] 13. It runs at startup, under the job lock, when `covers_generation` differs. `TestCoversAfterUpgrade` from a v5 schema. (Readiness
      isn't handed to it, so it can't wait for it.)
- [x] 14. `cassetta check`: a track's or an artist's cover comes from a shown album; IDs are canonical. One broken database per invariant.
- [x] 15. The charts carry the cover's MBID internally. Tests: per list; none when its album or album artist is hidden; the cached
      entry stays role-free.
- [x] 16. `make bench`: the recompute at 1M listens, the import floor, the charts' p95. The numbers go into ADR-0013.

**C. Serving covers** (`services/art`)

- [x] 17. The key, made once at startup. Tests: 32 random bytes, kept on a restart, in no log line and no answer.
- [x] 18. Sign and verify. Tests: the same address for the same cover; another kind, id, MBID or key fails; fields can't run into each
      other; a new key works without a restart.
- [x] 19. The file cache. Tests: round trip; a crash leaves no half file; a deleted or damaged file counts as not cached; serving sets
      the file's time.
- [x] 20. The 512 MiB cap. Tests: the least recently served goes first; the size is counted again at startup; leftover temporary files
      are removed.
- [x] 21. A 404 is remembered for 30 days, across restarts. Test with a fake clock.
- [x] 22. The fetcher: shared, 4 at once, 2 per second, 10 s, 32 waiting. One test per limit; a caller who leaves doesn't end the fetch.
- [x] 23. Pauses and the 10 min memory. Tests: 429 and 503 with and without `Retry-After`, over 1 h, 5 failures, recovery; stored covers
      are still served.
- [x] 24. `Cover`. Tests per step and role: hidden since is the same 404 for a guest as a wrong signature; the admin gets the cover;
      switched off, nothing is sent; a changed cover and a reused entity number make the old address a 404.
- [x] 25. Shutdown: waiting requests get a 503 at once, `Close` waits for running fetches. Test with `-race`.

**D. API and command** (`openapi.yaml`, `internal/api`, `services/settings`, `cmd/cassetta`)

- [x] 26. `GET /api/art/{kind}/{id}`. Tests: `Cache-Control`, `ETag` and 304, problems stay `no-store`, a 400 for a bad kind or size, no
      address in the log.
- [x] 27. The headers. `TestArtHeaders` over a real server: each header for 200, 304, 404, 400, 405, 503 and a panic; every other
      route keeps the app's CSP.
- [x] 28. `cover` in the three charts. Tests: the addresses work as a guest; HTML or SVG put into the cache by hand is never sent;
      null without a cover or switched off; a sync that changes the cover changes the address; no answer contains the MBID.
- [x] 29. `PUT /api/settings/cover-art`. Tests: guest 401, CSRF 403, missing field 400, writer busy 503.
- [x] 30. Wired in `serve`. Test: import → chart → cover from the fake; with a cache that can't be written, the server still runs.
- [x] 31. `cassetta rotate-art-key`. Tests: old addresses are 404 on a running server; no database, another schema and a busy database exit 1.

**E. Web app**

- [x] 32. Covers in the rows, over the initials. Tests: loaded, null, failed (initials), tried again after the next refresh.
- [x] 33. The lead tiles use the large size. Tests on the overview and in the dialog.
- [x] 34. Settings › Cover art, admin only, saying what is sent to whom. One test per view state; saving refreshes the lists.

**F. End to end**

- [x] 35. `cassetta-e2e fake-caa` and its port. Tests: `ports.test.ts`, the command in both builds.
- [x] 36. `covers.spec.ts`: admin and guest see covers in all three browsers; switched off; archive down; axe.
- [x] 37. `make screenshots` with generated covers.

**G. Finish**

- [x] 38. Docs: usage, deploy, README, SECURITY, CHANGELOG, architecture, design.
- [x] 38a. The server's own errors are logged in full; of a line in Go's standard log only the source position is kept.
- [x] 38b. A stored cover is checked once per start. `TestAStoredCoverIsCheckedOnce`, `TestOneCheckAtATime`.
- [x] 38c. A cover's address names its cover, and the signature is verified before the entity is looked up. `TestTheSignatureComesFirst`.
- [x] 38d. Found in their review: only the refused file is removed (`TestOnlyTheRefusedFileIsRemoved`); the wait for a check ends with
      the request, at a shutdown and after 10 s (`TestTheWaitForACheckEnds`).
- [x] 39. Reviews (`/code-review`, `/security-review`, two `bug-reviewer` passes), fixes, `make docker-test`, `make e2e-browsers`, PR #129.

## Iterations 2 and 3

Sliced when they start (CLAUDE.md: the first step of every milestone re-checks its slices). The issues hold what is decided
and the tests already known.

**Iteration 2** ([#113](https://github.com/tilnp/cassetta/issues/113)), in this order (owner, 2026-12-18):

1. M12 cover art proxy (done, PR #129): [#31](https://github.com/tilnp/cassetta/issues/31)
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
- E2e tests, in milestone Iteration 2: remove the WebKit exception for `Cross-Origin-Opener-Policy` [#134](https://github.com/tilnp/cassetta/issues/134), servers left running after a SIGTERM [#132](https://github.com/tilnp/cassetta/issues/132)

**Later, ideas, not confirmed:** detail pages (M13) [#46](https://github.com/tilnp/cassetta/issues/46), changing the ListenBrainz user [#47](https://github.com/tilnp/cassetta/issues/47), other
importers [#48](https://github.com/tilnp/cassetta/issues/48).

**Findings not fixed yet:** the open issues labelled
[`bug`](https://github.com/tilnp/cassetta/issues?q=is%3Aissue+is%3Aopen+label%3Abug) and
[`chore`](https://github.com/tilnp/cassetta/issues?q=is%3Aissue+is%3Aopen+label%3Achore).
