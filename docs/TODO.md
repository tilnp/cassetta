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
| M9 | Backup export and restore | 2 | done | #137 |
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
| Backup export and restore | P1 | 2 | M9 | done | #137 |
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

M12 (cover art) done, v0.2.0 released 2026-12-25 → [docs/history/m12-cover-art.md](history/m12-cover-art.md), [#31](https://github.com/tilnp/cassetta/issues/31).

R1 done, v0.1.0 released 2026-12-24 → [docs/history/r1-release-readiness.md](history/r1-release-readiness.md), [#30](https://github.com/tilnp/cassetta/issues/30).

## M9 Backup export and restore

Issue: [#32](https://github.com/tilnp/cassetta/issues/32). Branch `feat/m9-backup`, one PR. Planned and approved on 2026-12-25; the
decisions are in [ADR-0019](adr/0019-backup-format.md#amendment-2026-12-25-the-design-for-m9). If something doesn't match the plan, stop and
ask. If the branch passes 65 commits before group E, stop and propose A to D as part 1.

**Start**

- [x] 0a. These slices, checked against the ADRs and the schema.
- [x] 0b. ADR-0003, 0015, 0016, 0017, 0018, 0019, 0025, 0028 and 0029 amended, digest, `schema.md`. Test: `TestDocLinksResolve`.

**A. The swap** (`internal/persistence/sqlite`, `internal/diskspace`)

- [x] 1. `Store.Replace` copies a database over the live one with SQLite's online backup, 1,024 pages at a time. `TestReplace`: the pools see
      the new rows without reopening; a reader with an open snapshot still sees the old ones.
- [x] 2. All or nothing. `TestReplaceCanceled`; `TestReplaceKilled`: a child process killed mid-copy leaves the old data, and every invariant holds.
- [x] 3. `db_generation` grows past the live one, `covers_generation` follows. `TestReplaceGeneration`.
- [x] 4. Sessions and `admin_credential` are carried over. `TestReplaceKeepsSessions`; one signed out before the swap stays signed out.
- [x] 5. The safety copy, mode 0600. `TestSafetyCopy`: opens with the old data; replaces the previous one only when complete; none without an account.
- [x] 6. Free space. `TestReplaceNeedsSpace`: with too little, nothing is written and the live data stays; what a swap really writes, measured,
      is less than what the check asks for.

**B. The format** (`internal/safezip`, `internal/backupfile`)

- [x] 7. The generic zip checks move from `lbexport` to `safezip`; the tests and fuzz targets of `lbexport` stay as they are. `TestOpenSelects`.
- [x] 8. The writer: NDJSON, listens split at 512 MiB, `manifest.json` last. `TestWriter`, `TestWriterRefusesOverLimit` per limit.
- [x] 9. The reader: strict JSON, only known files and members. `TestReader`: checksum, count, missing or extra file, truncated, zip bomb,
      no manifest.
- [x] 10. Versions. `TestNewerFormatRefused`, also when the rest of the manifest is unknown.
- [x] 11. `FuzzReadBackup`: no panic, the limits hold.

**C. Making a backup** (`services/backup`, `openapi.yaml`, `internal/api`, `cmd/cassetta`)

- [x] 12. The store streams accounts, settings, runs and listens in one snapshot. `TestBackupSnapshot`: writes during the read don't show;
      memory doesn't grow with the listens.
- [x] 13. `backup.Write` with a list of the settings it takes. `TestBackupLeavesOut`: no session, art key, fingerprint or running sync; a new
      setting fails the test until it is listed or excluded.
- [x] 14. `GET /api/backup`. Tests: guest 401; HEAD starts none; a second one 409; file name, `no-store`; an error before the first byte is a
      problem, after it the connection aborts.
- [x] 15. `TestBackupStalledClient`: cut off, the snapshot ends and a checkpoint completes; `TestBackupAtShutdown`: ends at once.
- [x] 16. `sqlite.OpenReadOnly`. Tests: a write fails; paths with `%`, `?` and `#`; the file's bytes unchanged, server running or stopped.
- [x] 17. `cassetta backup`. Tests: an older or a newer schema exits 1 and says why; a terminal refused; a broken or stalled pipe exits 1; extra
      arguments exit 2.

**D. Restoring** (`services/uploads`, `services/backup`, `services/lbsync`, `internal/api`, `cmd/cassetta`)

- [x] 18. The upload guard, rate limit and receiving move from `importexport` to `services/uploads`; the import's tests stay. `TestOneUploadAtATime`
      across both.
- [x] 19. The fresh database, made by the store behind an interface. `TestFreshDatabase`: the current schema; discarded on a failure.
- [x] 20. Settings and accounts, by the rules of the settings API. `TestRestoreSettings`: unknown key, kind, zone, interval; two current accounts;
      an invalid username.
- [x] 21. Listens and sync runs. `TestRoundTrip`: every raw column byte for byte; an invalid listen or one given twice fails the restore.
- [x] 22. The end: recount, covers, a new art key, `ANALYZE`, the invariants. `TestRestoreEqualsIngest`.
- [x] 23. `Start` and the order of its refusals, one test each, no file left; `TestRestoreAnotherUser`: nothing of the old account is left.
- [x] 24. The job: progress, fixed error classes, `last_restore`. One test per class; a panic; no content in the log.
- [x] 25. Shutdown in each phase leaves the old data; the next start removes `restore-*` and keeps the safety copy.
- [x] 26. Sync reads the account again under the job lock. `TestSyncAfterARestore`, manual and scheduled.
- [x] 27. `POST` and `GET /api/restore`, the problems `backup-too-new` and `not-enough-space`. Tests: CSRF, guest 401, 413, 415. The `job-running`
      text names every holder of the lock ([#58](https://github.com/tilnp/cassetta/issues/58)).
- [x] 28. Wired in `serve`. `TestServeRestores`: the scheduler follows, the totals are warm, old cover addresses are 404; on an empty
      installation too.
- [x] 29. `TestBackupCommandWhileImporting`: beside a `serve` that imports, and the result restores.

**E. Web app**

- [x] 30. The upload helper serves both uploads; the import's tests stay.
- [x] 31. Download in Settings › Data. Tests: signed out meanwhile, unreachable, another download running.
- [x] 32. The restore dialog with the typed word. Tests: wrong word, each refusal, another user's backup.
- [x] 33. Progress and outcome. Tests: every view state, a reload meanwhile, each error class.
- [x] 34. After a restore every query is refreshed. Test: overview, settings and setup status.
- [x] 35. Setup page: "Restore a backup". Tests: a guest gets the sign-in; success leads to the overview.

**F. End to end**

- [x] 36. `backup.spec.ts`: download, change, restore; on the setup page; axe; three browsers.
- [x] 37. `make docker-test`: `cassetta backup` in the container writes a complete zip.
- [x] 38. `make bench`: backup and restore at 1M listens, heap, how long the swap holds the writer (under 30 s), peak disk use. The numbers go into
      ADR-0013 and `deploy.md`.

**G. Finish**

- [x] 39. Docs: usage, deploy, README, SECURITY, CHANGELOG, architecture, design, testing.
- [x] 40. Reviews (`/code-review`, `/security-review`, `bug-reviewer` per area), fixes, `make docker-test`, `make e2e-browsers`.
- [x] 41. The PR ([#137](https://github.com/tilnp/cassetta/pull/137)), its link here, the handoff on the issue.

## Iterations 2 and 3

Sliced when they start (CLAUDE.md: the first step of every milestone re-checks its slices). The issues hold what is decided
and the tests already known.

**Iteration 2** ([#113](https://github.com/tilnp/cassetta/issues/113)), in this order (owner, 2026-12-18):

1. M12 cover art proxy (done, PR #129): [#31](https://github.com/tilnp/cassetta/issues/31)
2. M9 backup export and restore (done, PR #137): [#32](https://github.com/tilnp/cassetta/issues/32)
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
- E2e tests, in milestone Iteration 2: remove the WebKit exception for `Cross-Origin-Opener-Policy` [#134](https://github.com/tilnp/cassetta/issues/134)

**Later, ideas, not confirmed:** detail pages (M13) [#46](https://github.com/tilnp/cassetta/issues/46), changing the ListenBrainz user [#47](https://github.com/tilnp/cassetta/issues/47), other
importers [#48](https://github.com/tilnp/cassetta/issues/48).

**Findings not fixed yet:** the open issues labelled
[`bug`](https://github.com/tilnp/cassetta/issues?q=is%3Aissue+is%3Aopen+label%3Abug) and
[`chore`](https://github.com/tilnp/cassetta/issues?q=is%3Aissue+is%3Aopen+label%3Achore).
