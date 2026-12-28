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
| M10 | Rewind, in two parts | 2 | done | #141, #147 |
| M11a | Edits, Apply, `cassetta rebuild` (backend), backups on the server, in seven parts | 2 | in progress | #172 |
| Search | Search (admin only, ADR-0027): the editing UI's entity picker | 2 | todo | |
| M11b | Editing UI (edit side panel), admin panel (the queue, hidden items, merged items) | 2 | todo | |
| Setup code | First-run setup without `CASSETTA_ADMIN_PASSWORD_HASH`: a one-time setup code | 2 | todo | |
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
| Rewind (a week, a month, a year, all time) | P1 | 2 | M10 | done | #141 (API), #147 (UI), #157 (choosing the cards), #158 (the running week or month) |
| Entity editing: rename, merge, hide, exclude, set album artist, move track to release; a queue with Apply and Cancel | P1 | 2 | M11a, M11b | in progress | |
| Backups on the server, with rules for deleting them | P1 | 2 | M11a | todo | |
| The admin's own cover for an album, a track or an artist ([#166](https://github.com/tilnp/cassetta/issues/166)) | P2 | 2 | after M11b | todo | |
| `cassetta rebuild` (edits survive key changes) | P1 | 2 | M11a | todo | |
| Cover art proxy | P2 | 2 | M12 | done | #129 |
| Admin panel: hidden items, merged items | P1 | 2 | M11b | todo | |
| First-run setup without `CASSETTA_ADMIN_PASSWORD_HASH` (a one-time setup code in the log) | P1 | 2 | Setup code | todo | |
| Themes (built-in presets, custom editor, contrast check) | P2 | 3 | Iter. 3 | todo | |
| Keyboard shortcuts (central registry, help overlay) | P2 | 3 | Iter. 3 | todo | |
| Search (admin only, ADR-0027; the editing UI's entity picker) | P1 | 2 | Search | todo | |
| Merge suggestions (same-MBID tier, fuzzy; `credits.mb_match`) and never-split suggestions (`resolve.Resolved.NeverSplitSuggestions`, ADR-0008) | P3 | 3 | Iter. 3 | todo | |
| Artist, album and track detail pages (admin only) | P3 | later | M13 | idea (not confirmed) | |
| Other importers (Spotify, Last.fm, Maloja) | P4 | later | | deferred | |

## History

Finished milestones, reviews, the fix phase and all 50 questions with their answers: [docs/history/](history/README.md).

M10 (Rewind) done, v0.4.0 released 2026-12-27, and v0.5.0 (choosing the cards, the page behind a modal) released 2026-12-28 →
[docs/history/m10-rewind.md](history/m10-rewind.md), [#33](https://github.com/tilnp/cassetta/issues/33).

M9 (backup and restore) done, v0.3.0 released 2026-12-25 → [docs/history/m9-backup.md](history/m9-backup.md), [#32](https://github.com/tilnp/cassetta/issues/32).

M12 (cover art) done, v0.2.0 released 2026-12-25 → [docs/history/m12-cover-art.md](history/m12-cover-art.md), [#31](https://github.com/tilnp/cassetta/issues/31).

R1 done, v0.1.0 released 2026-12-24 → [docs/history/r1-release-readiness.md](history/r1-release-readiness.md), [#30](https://github.com/tilnp/cassetta/issues/30).

## M11a: edits, Apply, rebuild and backups on the server

Issue: [#34](https://github.com/tilnp/cassetta/issues/34). Planned and approved by the owner on 2026-12-28; the decisions are in
[ADR-0011](adr/0011-staged-edits.md#amendment-2026-12-28-the-owners-decisions-for-m11a). If something doesn't match the plan, stop and ask.

Seven parts, each a PR of its own that is safe to merge and release alone. **No edit can be reached through the API before the last part,** when backup, restore, rebuild and Apply all handle it.

| Part | What | Slices | Status | PR |
|---|---|---|---|---|
| 1 | Tabs learn of a sign-in or sign-out at once | 1 to 5 | done | #172 |
| 2 | Backups on the server, API and page | 0 to 25 | todo | |
| 3 | The table computed from the edits (`internal/domain/edits`) | 0, E1 to E6 | todo | |
| 4 | Rebuild | 0 to 9 | todo | |
| 5 | The edit operations, not reachable | 0, E7 to E19 | todo | |
| 6 | Backup, restore and rebuild with edits; the visibility check | 0, E20 to E24 | todo | |
| 7 | Queue, trial run, Apply, API | 0 to 19 | todo | |

Beside part 1: faster tests of `internal/api`, in a session of its own.

- [ ] [#165](https://github.com/tilnp/cassetta/issues/165), with its result on the issue. Ticked by the session that has this file.

Each slice below names the failing test that comes first, when it is done and where the code is. New tests go into the service packages; `internal/api` gets only what needs HTTP: status codes, problem types,
roles, CSRF.

### Two sessions side by side

Owner, 2026-12-28. Each session has a git worktree of its own. The main folder keeps `local/` and `graphify-out/`.

| Round | Main folder | The other worktree |
|---|---|---|
| 1 | part 1 | #165 |
| 2 | part 2 | part 3 |
| 3 | part 4 | part 5 |
| 4 | part 6, then part 7 | nothing: part 6 needs parts 4 and 5 |

- Whoever merges second rebases onto `main` and runs the checks again. `--force-with-lease` is allowed for that, on the session's own unmerged branch only.
- `make docker-test` (both would use the same image tags) and `make bench` (the other's load would distort the numbers) run in one session at a time. A session
  asks the other one first, starts only when it says that it runs neither, and tells it at the start and the end. If it can't be reached, the owner is asked.
- The sessions also tell each other when a PR is open, and when one changes a file the other needs. Nothing else is settled between them: decisions about the plan, permissions and merges are the owner's.
- A test that fails on a time limit is run again alone before it counts as a bug. A limit is never raised because of the load.
- What belongs in `local/`, such as `held-back.md`, is always written to the main folder's.
- Within a session, subagents only search and review, several reviewers at once where the areas are separate. Only the session itself writes code.
- Both worktrees run the main folder's `.githooks`, so neither session changes the hooks while the other one is open. Only the main folder updates the graphify graph.

Files both would touch, and which part changes them:

| Round | File | Changed by |
|---|---|---|
| 1 | `docs/TODO.md` | part 1 |
| 1 | `Makefile`, `internal/api/*_test.go` | #165 |
| 2, 3 | `docs/TODO.md` | each part only its own list and its row above |
| 2, 3 | CLAUDE.md's digest | each part only the rows of its own ADRs |
| 2 | `schema.md`, CHANGELOG, ADR-0003, 0019, 0024 | part 2 |
| 2 | ADR-0028, `go.mod`, `go.sum` (`pgregory.net/rapid`, ADR-0023) | part 3 |
| 3 | `migrations/`, `queries/`, `ingest/`, `services/check`, `services/edits`, `schema.md`, ADR-0010, 0011, 0012 | part 5; part 4 only adds a paragraph of its own to `schema.md`, and stops and asks if it needs a migration |
| 3 | `replace.go`, `fresh.go`, `migrate.go`, `services/backup`, `services/rebuild`, `joblock`, `cmd/cassetta`, OpenAPI, `internal/api`, `web`, CHANGELOG, `architecture.md`, ADR-0013, 0017, 0021, 0025, 0028, 0029 | part 4 |
| 3 | generated sqlc code | generated again after the rebase by whoever is second, never merged by hand |
| 3 | part 4's list of what a swap does with each table | whoever is second adds part 5's tables; a test of part 4 fails until then |

### Part 1: tabs learn of a sign-in at once (branch `feat/m11a-tabs`)

A guest's tab can keep statistics it asked for while another tab of the same browser was signed in. Before anything can be hidden, that has to end.

- [x] 1. These slices; split off is out of M11a and M11b; the measurement; ADR-0009, 0011, 0013, 0022, 0028, `schema.md`, `design.md`, the digest, the issues. Test: `TestDocLinksResolve`.
- [x] 2. Another tab signs in and out: this one drops its statistics without a check of its own. `tabs.test.tsx`. **Done when:** role changes are sent over `BroadcastChannel`, without any data.
- [x] 3. A session that has ended (a 401) is announced too, and a browser without `BroadcastChannel` works as before. Same test file.
- [x] 4. Two real tabs, in three browsers. `auth.spec.ts`.
- [x] 4a. What `/code-review` and a `bug-reviewer` found: a role change empties every view, Rewind's too; the server is asked after every notice and after a 401; a check that was replaced changes nothing; a page still
      loading; a browser that refuses `BroadcastChannel`; `/login` keeps its `next`. `tabs.test.tsx`, `staleSession.test.tsx`, `LoginPage.test.tsx`.
- [x] 4b. What the re-review found: only the newest check decides, so a replaced one never ends a good session; what a stale 401 refused is asked for again, once; an end that other tabs told of isn't told again; no
      admin's request is sent after a check has found the end. The same test files.
- [x] 4c. What the second re-review found: a 401 waits for the check that is already running, so a check that is refused itself (a proxy's sign-in), or 401s faster than its answer, still come to an end; what was
      refused is asked for again once for every answer. `staleSession.test.tsx`, `tabs.test.tsx`.
- [x] 4d. What the third re-review found (minor only): a check that gets no answer within 15 s counts as failed; a 401 during a check that finds the session good is checked once more. `staleSession.test.tsx`.
- [x] 5. `/code-review`, `/security-review`, `bug-reviewer`, fixes, `make e2e-browsers`, `make docker-test`, CHANGELOG, the PR, the handoff on [#34](https://github.com/tilnp/cassetta/issues/34).

### Part 2: backups on the server

Migration `00007_server_backups.sql`: the table `server_backups` (file name made by the server, time, reason, size, checksum, still a good way back). The files are in `/data/backups`, mode 0600. The table isn't
part of a backup; a restore carries it over like the sessions. A file the table doesn't know is listed as the admin's own, so it is never deleted automatically. Backup format 4: the deletion rules.

- [ ] 0. ADR-0003, 0019, 0024, `schema.md`, their digest rows: what this part builds. Test: `TestDocLinksResolve`.
- [ ] 1. Migration up on a 0.5 database; format 3 restores with default rules. **Done when:** the test is green. *In:* `migrations/`, `internal/backupfile`.
- [ ] 2. Save on the server: complete, checked, listed; canceled, disk full, crash: no row, no file. **Done when:** the file is read back, counts and SHA-256 match. *In:* `internal/services/backup/save.go`.
- [ ] 3. List: total, free space, warning when free space is below what a restore needs. **Done when:** exact at the border. *In:* `internal/services/backup/save.go`, `internal/diskspace`.
- [ ] 3a. An existing `before-restore.db` is listed with date and size, counts in the total and can be deleted; a start after the upgrade leaves it. **Done when:** a complete copy that a crash left as `.new` is still put in place, so it is listed too. *In:* `backup/save.go`, `backup/cleanup.go`.
- [ ] 4. Delete one and several; one in use is refused. **Done when:** 409 for a pinned one, the others untouched. *In:* `backup/save.go`, `backup/cleanup.go`.
- [ ] 5. Download by id; unknown id 404; no path is ever taken from the request. **Done when:** guest 401, cut off like today's download. *In:* `backup/save.go`, `backup/cleanup.go`.
- [ ] 6. Restore by id: same checks as an upload. **Done when:** one shared path, tested for damaged, newer and another user's. *In:* `restore.go`.
- [ ] 7. "Save first" fails: the restore doesn't start. **Done when:** live database unchanged. *In:* `restore.go`.
- [ ] 8. No `before-restore.db`; crash before the commit leaves the old data. **Done when:** the disk estimate falls to about 2 times the database's size; the next successful restore deletes an old copy, and its dialog says so. *In:* `persistence/sqlite/replace.go`, `cmd/cassetta/main.go`.
- [ ] 9. Rules: each alone, both, none; the newest and pinned ones stay; own ones stay; months across year end. **Done when:** table test and property test. *In:* `internal/domain/retention` (pure).
- [ ] 10. Old ones go only after a new one is checked; daily run with a fake clock. **Done when:** the test is green. *In:* `backup/janitor.go`.
- [ ] 11. Preview of stricter rules; next to go, or when. **Done when:** numbers equal what is then deleted. *In:* `backup/janitor.go`.
- [ ] 12. Restore with stricter rules pauses deletion until confirmed. **Done when:** nothing deleted before. *In:* `backup/janitor.go`.
- [ ] 13. A normal sync brings back the listens since a restored backup. **Done when:** green against the fake ListenBrainz. *In:* `internal/services/lbsync`.
- [ ] 14. OpenAPI, then handlers. **Done when:** in the guard and declared tests. *In:* `docs/api/openapi.yaml`, `internal/api`.
- [ ] 15. The page: the list, with an old `before-restore.db` (Delete only: Cassetta never opens a SQLite file, ADR-0019). **Done when:** a Vitest per view state. *In:* `web/src/features/backup`.
- [ ] 16. The page: save a backup on the server. **Done when:** a Vitest per view state. *In:* `web/src/features/backup`.
- [ ] 17. The page: download. **Done when:** a Vitest per view state. *In:* `web/src/features/backup`.
- [ ] 18. The page: restore, with "Save a backup on the server first". **Done when:** a Vitest per view state. *In:* `web/src/features/backup`.
- [ ] 19. The page: delete one and several, with what goes. **Done when:** a Vitest per view state. *In:* `web/src/features/backup`.
- [ ] 20. The page: the deletion rules, with what stricter ones would delete now. **Done when:** a Vitest per view state. *In:* `web/src/features/backup`.
- [ ] 21. The page: the warning when the disk is nearly full. **Done when:** a Vitest per view state. *In:* `web/src/features/backup`.
- [ ] 22. The page: the notes: what a restore loses, what a sync brings back, that these backups are lost with the disk. **Done when:** a Vitest per view state. *In:* `web/src/features/backup`.
- [ ] 23. Whole flow, keyboard and axe. **Done when:** green in three browsers. *In:* `e2e/tests/backup.spec.ts`.
- [ ] 24. Bench: save with check. **Done when:** numbers in ADR-0013. *In:* `internal/bench/backup_test.go`.
- [ ] 25. Reviews; measured numbers and user docs only. **Done when:** PR open. *In:* ADR-0013, `deploy.md`, `usage.md`, SECURITY, CHANGELOG.

**API:** `GET`/`POST /api/backups`, `DELETE /api/backups/{id}`, `POST /api/backups/deletions`, `GET /api/backups/{id}/file`, `POST /api/backups/{id}/restore`,
`DELETE /api/backups/before-restore`, `PUT /api/settings/backup-rules` and its preview; `saveFirst` on `POST /api/restore`.

### Part 3: the table computed from the edits

Only `internal/domain/edits`, a pure package that nothing uses yet. The numbers of its slices go on in parts 5 and 6.

It computes the table `entity_edits` from the applied changes, in order. For each kind, scope key and key the table holds the key it leads to, its visibility, its fixed name and its album artist; the rules for
moved tracks are kept by key too. Ingest (part 5) reads it only when it creates an entity. Apply (part 7) updates the table and changes the rows to match, in one transaction. A rebuild and a restore (part 6)
compute the table first and then ingest every listen, so no change is replayed row by row.

- [ ] 0. ADR-0028 and its digest row: a table computed from the edits replaces "replay the applied changesets in order". Test: `TestDocLinksResolve`.
- [ ] E1. Payloads: strict JSON, size limit, fuzz. **Done when:** what is written reads back the same, and the fuzz test finds nothing. *In:* `internal/domain/edits`.
- [ ] E2. The table from names and visibility. **Done when:** table tests. *In:* `internal/domain/edits`.
- [ ] E3. The table from merges: the stricter visibility wins, the target's name stays. **Done when:** table tests. *In:* `internal/domain/edits`.
- [ ] E4. The table from album artists. **Done when:** table tests. *In:* `internal/domain/edits`.
- [ ] E5. The table from moves: a chain is collapsed, A → A dropped, a cycle refused. **Done when:** table tests. *In:* `internal/domain/edits`.
- [ ] E6. Property: any order of valid edits gives no chain, no cycle, no lost visibility. **Done when:** the property test (`rapid`) holds. *In:* `internal/domain/edits`.
- [ ] E6a. `/code-review`, `bug-reviewer`, fixes, `make e2e-browsers`, `make docker-test`, the PR.

### Part 4: rebuild

Reuses `FreshDatabase`, `filler` and `derive` (`internal/services/backup`) and `Store.Replace`.

- [ ] 0. ADR-0017, 0021, 0025 (the running job is named), 0028 (who runs a rebuild), 0029 (key version), `schema.md`, their digest rows: what this part builds. Test: `TestDocLinksResolve`.
- [ ] 1. `fill` from the live database equals `fill` from its backup. **Done when:** same catalog by natural references. *In:* `backup/fill.go` gets a source interface, new `internal/services/rebuild`.
- [ ] 2. A setting, sign-out and skipped sync during a rebuild survive. **Done when:** sessions, all settings that aren't derived, runs, jobs and server backups kept; a test fails when a new table isn't classified. *In:* `persistence/sqlite/replace.go` (`carryOver` with a list per use).
- [ ] 3. Failure, cancel, shutdown and full disk at each step. **Done when:** live database unchanged, no files left. *In:* `rebuild`.
- [ ] 4. An older key version starts it once; interrupted: again at the next start; failed: not again. **Done when:** the state is stored. *In:* `rebuild`, `cmd/cassetta/main.go`.
- [ ] 4a. A database with a newer key version: `serve` and `cassetta rebuild` refuse, before migrations and settings. **Done when:** exit 1; the error names both versions; the database is unchanged byte for byte. An older one rebuilds. *In:* `persistence/sqlite/migrate.go`, `cmd/cassetta/main.go`.
- [ ] 5. `/readyz` is 200 meanwhile; import, sync and restore answer which job runs. **Done when:** `job-running` gets a member `job` from a fixed list; today the lock knows no holder, and the text lists every kind. *In:* `internal/joblock` (whoever takes the lock names itself), `health`, `internal/api/problem.go`.
- [ ] 6. `cassetta rebuild` refuses while a server runs. **Done when:** exit 1, a clear message, nothing written. *In:* new lock file held by `serve`, `internal/joblock`, `cmd/cassetta/rebuild.go`.
- [ ] 7. Status and retry, admin only. **Done when:** a guest sees nothing. *In:* OpenAPI, `internal/api`, Settings › Data.
- [ ] 8. Bench at 1M: time, disk, heap, swap. **Done when:** within the limits in [ADR-0011](adr/0011-staged-edits.md#amendment-2026-12-28-the-owners-decisions-for-m11a). *In:* `internal/bench/rebuild_test.go`.
- [ ] 9. Reviews; measured numbers and user docs only. **Done when:** PR open. *In:* ADR-0013, `deploy.md`, `architecture.md`, CHANGELOG.

### Part 5: the edit operations, not reachable

Migration `00008_edits.sql`: `changesets`, `changes`, `change_names` (names of joined items, one row each, so no record of a backup passes 64 KiB), `entity_edits`, `track_release_rules` by key,
`server_backup_edits`, and the derived columns `listens.moved` and `releases.artist_locked`. The tables stay empty until part 7, so a backup without them loses nothing.

- [ ] 0. ADR-0010, 0011, 0012, `schema.md`, their digest rows: what this part builds. Test: `TestDocLinksResolve`.
- [ ] E7. An artist hidden by an edit loses all listens and returns: still hidden. **Done when:** the test is green and ingest stays above 10,000/s. *In:* `ingest/resolver.go`, `persistence/sqlite`.
- [ ] E8. Later listens follow a merge, a move and an album artist. **Done when:** the test is green. *In:* `ingest`.
- [ ] E9. Moved listens change neither title, cover, MBIDs nor compilation flag. **Done when:** the test is green. *In:* `queries/names.sql`, `covers.go`, `cleanup.sql`.
- [ ] E10. Rename, original name. **Done when:** the test is green. *In:* `internal/services/edits` (new).
- [ ] E11. Merge tracks; a test fails when a table that names an entity isn't in the merge's one list. **Done when:** the collision tests below pass. *In:* `internal/services/edits`.
- [ ] E12. Merge albums. **Done when:** the collision tests below pass. *In:* `internal/services/edits`.
- [ ] E13. Merge artists: their credits. **Done when:** the collision tests below pass. *In:* `internal/services/edits`.
- [ ] E14. Merge artists: the albums and tracks joined along. **Done when:** the collision tests below pass. *In:* `internal/services/edits`.
- [ ] E15. Hide, show again, exclude, count again. **Done when:** bit 2 of `excluded` is right, also for credited artists. *In:* `internal/services/edits`.
- [ ] E16. Set album artist, with and without the same album there. **Done when:** the collision tests below pass. *In:* `internal/services/edits`.
- [ ] E17. Move a track; an emptied album is deleted. **Done when:** rule kept, no orphan. *In:* `internal/services/edits`.
- [ ] E18. `cassetta check` on a transaction, new invariants. **Done when:** sees uncommitted rows. *In:* `services/check`, `queries/check.sql`.
- [ ] E19. Random merges over credits that share artists. **Done when:** never fails on a constraint. *In:* `edits/property_test.go`.
- [ ] E19a. `/code-review`, `/security-review`, `bug-reviewer`, fixes, `make bench`, `make e2e-browsers`, `make docker-test`, the PR.

**Collision tests, both sides holding a row:**

| Operation | Collisions |
|---|---|
| Merge tracks | `track_keys`, `entity_mbids`, `track_release_rules` (target's rule stays), cover rows |
| Merge albums | `release_keys`, `entity_mbids`, rules that become A → A, cover rows |
| Merge artists | `artist_keys`, both keys of `credit_artists` (first position's name stays), scopes of `track_keys` and `release_keys` with joins |
| Album artist | `release_keys` under the new artist |
| Move | the rule's key, chain, cycle |
| All | hidden or excluded with shown, renamed with renamed |

### Part 6: backup, restore and rebuild with edits

The backup format takes the applied changes, the queue and a note on each listen that is hidden or excluded: version 4 if part 2 isn't released yet, else 5.

- [ ] 0. ADR-0017, 0019, their digest rows: what this part builds. Test: `TestDocLinksResolve`.
- [ ] E20. Backup, restore and rebuild with edits and a queue; formats 1 to 3. **Done when:** the same names, visibility and rules. *In:* `backupfile`, `backup`, `rebuild`.
- [ ] E20a. An edit queued, and one canceled, during a rebuild is still so after it. **Done when:** the queue comes from the live database, with its keys made again under the new rules; the applied edits come from the rebuilt one, with the admin's decisions. After a restore the backup's queue is there. *In:* `replace.go` (`carryOver`).
- [ ] E21. Incremental equals rebuilt after random ingests, syncs, re-mapped listens, vanished listens and edits. **Done when:** catalog, keys, covers, statistics and Rewind equal. *In:* `ingest/property_test.go` extended.
- [ ] E22. A rebuild **and a restore** that would show something hidden or excluded stop before the swap; also when a name is split into artists differently. **Done when:** one check for both, listen by listen; the tests store keys and backups as an older version made them. *In:* `internal/services/visibility` (new), `rebuild`, `backup/restore.go`, `backupfile`.
- [ ] E22a. Keep, show, cancel a restore; a stop while waiting. **Done when:** after "Keep" the check finds nothing; the old data stays until then. *In:* `internal/services/visibility` (new), `rebuild`, `backup/restore.go`, `backupfile`.
- [ ] E22b. An applied edit that no longer fits, after a rebuild and a restore. **Done when:** listed and marked, never dropped. *In:* `internal/services/visibility` (new), `rebuild`, `backup/restore.go`, `backupfile`.
- [ ] E22c. API: read what waits, decide; a guest gets 401. **Done when:** at most 1,000 names with the full count; what isn't named individually is kept hidden. *In:* OpenAPI, `internal/api`.
- [ ] E22d. View in Settings › Data beside the rebuild's status: items, choices, edits that no longer fit, "imports and syncs are stopped until you decide". **Done when:** every view state; Playwright and axe. *In:* `web/src/features/backup`, `SyncCard.tsx`, `ImportSection.tsx`.
- [ ] E23. Bench: each operation. **Done when:** within the limits in [ADR-0011](adr/0011-staged-edits.md#amendment-2026-12-28-the-owners-decisions-for-m11a). *In:* `internal/bench/edits_test.go`.
- [ ] E24. Reviews; measured numbers and user docs only. **Done when:** PR open. *In:* ADR-0013, `architecture.md`, CHANGELOG.

**API:** `GET`/`POST /api/visibility-decision`, for the rebuild and the restore alike. It touches no edit operation, so those stay unreachable.

### Part 7: queue, trial run, Apply, API

- [ ] 0. ADR-0011 (trial, Apply, the 30 minutes), 0013, 0025, their digest rows: what this part builds. Test: `TestDocLinksResolve`.
- [ ] 1. Queue an edit: checked, stored by natural reference, one queue, a fixed maximum. **Done when:** survives a restart; catalog unchanged. *In:* `services/edits/queue.go`.
- [ ] 2. Which edits need which; an edit that would now hit another item is marked. **Done when:** table tests. *In:* `domain/edits`, `queue.go`.
- [ ] 3. Cancel one, all; one that others need names them. **Done when:** nothing canceled silently. *In:* `queue.go`.
- [ ] 4. After a sync, import or Apply the queue is checked again. **Done when:** marked, not dropped. *In:* `queue.go`.
- [ ] 5. After a trial, a canceled one and one past 15 s the database is unchanged, `db_generation` included. **Done when:** compared table by table. *In:* `persistence/sqlite/trial.go`.
- [ ] 6. Pages read the old data during a trial; a sign-in during the longest one succeeds; a second trial is refused; closing cancels. **Done when:** the test is green. *In:* `services/edits/preview.go`.
- [ ] 6a. A trial while an import, a sync, a restore, a timezone change or a rebuild runs. **Done when:** 409 `job-running` at once with `job` (part 4, slice 5), the job goes on undisturbed; queuing still works. *In:* `services/edits/preview.go`.
- [ ] 7. Numbers: joined artists, albums, tracks; names; shown items that go, with plays; dropped renames. **Done when:** equal to what Apply then does (property test). *In:* `services/edits/preview.go`.
- [ ] 8. 30 minutes: within, after, clock set back, deleted, damaged, import, restore, rebuild, full sync, normal sync. **Done when:** fake clock; the API gives the text's facts, with what a restore undoes by kind (only `edits` today). *In:* `services/edits/wayback.go`.
- [ ] 9. Backup due or chosen fails: nothing applied. **Done when:** the test is green. *In:* `services/edits/apply.go`.
- [ ] 10. Apply one, all; one that needs another; one that no longer fits blocks all. **Done when:** 409 names the edits; all or nothing. *In:* `services/edits/apply.go`.
- [ ] 11. The queue changed since the warning. **Done when:** 409, nothing applied. *In:* `services/edits/apply.go`.
- [ ] 12. Stop and kill at each step of Apply. **Done when:** what is left is what the table of steps in [ADR-0011](adr/0011-staged-edits.md#amendment-2026-12-28-the-owners-decisions-for-m11a) says. *In:* `services/edits/apply.go`, `cmd/cassetta`.
- [ ] 13. Names, covers, cache and Rewind after Apply; warm-up after the lock is released. **Done when:** the test is green. *In:* `services/edits/apply.go`, `cmd/cassetta`.
- [ ] 14. Edits applied after each automatic backup, also after a restore. **Done when:** listed. *In:* `server_backup_edits`, backup page.
- [ ] 14a. The restore warning says that the backup's queue replaces the current one, with the number of edits waiting. **Done when:** only here, since nothing can be queued before this PR. *In:* `web/src/features/backup/RestoreSection.tsx`.
- [ ] 15. Applied changes, hidden, excluded and merged items for M11b. **Done when:** paged, admin only. *In:* `services/edits/list.go`.
- [ ] 16. OpenAPI, handlers, problem types. **Done when:** guard tests; every operation refuses a guest. *In:* `openapi.yaml`, `internal/api`, `docs/api/problems.md`.
- [ ] 17. Guests: after hide, exclude and each kind of merge, no name, count or cover of it anywhere. **Done when:** overview, Rewind, covers. *In:* `internal/services` first, one test in `internal/api`.
- [ ] 18. Bench: trial and Apply (small, largest artist, 50 edits), rollback. **Done when:** numbers in ADR-0011 and 0013. *In:* `internal/bench/apply_test.go`.
- [ ] 19. Reviews, handoff on #34; measured numbers and user docs only. **Done when:** PR open. *In:* ADR-0011 and 0013 (numbers), `architecture.md`, `usage.md`, CHANGELOG.

**API:** `GET`/`POST`/`DELETE /api/edits`, `DELETE /api/edits/{id}`, `POST /api/edits/preview`, `POST`/`GET /api/edits/apply`, `GET /api/edits/applied`,
`GET /api/edits/in-force`. All admin only, with the CSRF header on every change.

## Iterations 2 and 3

Sliced when they start (CLAUDE.md: the first step of every milestone re-checks its slices). The issues hold what is decided
and the tests already known.

**Iteration 2** ([#113](https://github.com/tilnp/cassetta/issues/113)), in this order (owner, 2026-12-18):

1. M12 cover art proxy (done, PR #129): [#31](https://github.com/tilnp/cassetta/issues/31)
2. M9 backup export and restore (done, PR #137): [#32](https://github.com/tilnp/cassetta/issues/32)
3. M10 Rewind, in two parts (done, PRs #141 and #147): [#33](https://github.com/tilnp/cassetta/issues/33)
4. M11a edits, Apply, rebuild (backend) and backups on the server, in seven parts (above): [#34](https://github.com/tilnp/cassetta/issues/34)
5. Search, the editing UI's entity picker: [#35](https://github.com/tilnp/cassetta/issues/35)
6. M11b editing UI and admin panel: [#36](https://github.com/tilnp/cassetta/issues/36)
7. The admin's own cover, one PR after M11b (owner, 2026-12-28): [#166](https://github.com/tilnp/cassetta/issues/166)
8. **First-run setup without `CASSETTA_ADMIN_PASSWORD_HASH`** (added by the owner, 2026-12-27): on its first start Cassetta prints a one-time setup code in its log; whoever enters it creates the admin password,
   which proves the server is theirs. The environment variable stays as an option. Needs a security review and a change to [ADR-0015](adr/0015-auth-and-roles.md):
   [#154](https://github.com/tilnp/cassetta/issues/154)

**Iteration 3** ([#114](https://github.com/tilnp/cassetta/issues/114)):

- **Custom artist separators + never split names (rules), 2 settings** (added by the owner, 2026-12-27): the admin edits the separators that split an artist string into its artists ([ADR-0008](adr/0008-artist-credits.md)).
  Today the defaults are stored in the database and used, but no API or page changes them. A change splits all credits again, so it needs M11a's rebuild. To settle first:
  a word separator could cut an artist's name ([#105](https://github.com/tilnp/cassetta/issues/105)). Issue: [#159](https://github.com/tilnp/cassetta/issues/159)
- Merge and never-split suggestions: [#37](https://github.com/tilnp/cassetta/issues/37)
- Themes: [#38](https://github.com/tilnp/cassetta/issues/38)
- Keyboard shortcuts: [#39](https://github.com/tilnp/cassetta/issues/39)
- Polish animations: [#40](https://github.com/tilnp/cassetta/issues/40)
  - Numbers (like the overview's all-time stats, rewinds in numbers, ...) count up from 0 to their value; not under `prefers-reduced-motion`.
- PWA ([ADR-0030](adr/0030-pwa-app-shell-only.md)): [#41](https://github.com/tilnp/cassetta/issues/41)
- Maintenance: the timezone no-op [#42](https://github.com/tilnp/cassetta/issues/42), the suspected Playwright flake [#43](https://github.com/tilnp/cassetta/issues/43)
- Done (owner, 2026-12-27): the wide-font run has only the tests of what fits. `e2e/config.test.ts`.
- E2e tests, in milestone Iteration 2: remove the WebKit exception for `Cross-Origin-Opener-Policy` [#134](https://github.com/tilnp/cassetta/issues/134)

**Ideas for after iteration 3, not planned** (owner, 2026-12-26):

1. **Importing during setup,** not only restoring a backup (added 2026-12-27): the setup page also takes a listening export. For now that is the ListenBrainz export,
   which today is imported after the setup; other formats follow with more importers (point 7). Issue: [#160](https://github.com/tilnp/cassetta/issues/160)
2. **Reset Cassetta from the web app:** replaces all data with an empty database and leads to the setup page, for example to change the ListenBrainz user without the idea of
   switching while keeping the data ([#47](https://github.com/tilnp/cassetta/issues/47)). It reuses the restore's machinery ([ADR-0019](adr/0019-backup-format.md)): the swap, the safety copy, the new cover key. Admin only,
   with CSRF protection, a typed confirmation ("reset") and a prompt to download a backup first. Until then there is [the manual way](deploy.md#starting-over-with-an-empty-database).
   Depends on the first-run setup code (iteration 2, point 8): only once the admin password is stored in the database (not in `CASSETTA_ADMIN_PASSWORD_HASH`) can a reset also clear it, so the next start
   asks for a new setup code. With the environment variable, a reset keeps the password.
3. **Changing the ListenBrainz user,** the current data kept or deleted: [#47](https://github.com/tilnp/cassetta/issues/47)
4. **Detail pages** (M13) for artists, albums and tracks: [#46](https://github.com/tilnp/cassetta/issues/46)
5. **The image on Docker Hub too:** the release workflow needs a Docker Hub token for it, a change to the supply-chain rules of [ADR-0032](adr/0032-releases-and-ci.md).
6. **Connect:** compare statistics and Rewinds with friends' Cassetta instances, through their guest API only. The comparison covers what both instances open to guests; if a
   friend opens nothing, there is nothing to compare. No new permissions between instances. Needs outbound requests to hosts the user enters: the outbound policy and SSRF
   protection ([ADR-0020](adr/0020-security-baseline.md)). A custom port exists already (`CASSETTA_LISTEN_ADDR`), and several instances on one host work with Docker's port mapping.
   - **Optional keys per friend** for a dedicated Connect endpoint: for consent and revocation, not data protection, since the guest view stays public.
   - **The server fetches and caches friends' data,** not the browser, so visitors' addresses don't reach friends' servers, as with covers ([ADR-0022](adr/0022-cover-art.md)).
   - **A cap on friends,** for clarity and against abuse; the number is decided with the design (around 5 as a starting idea).
7. **More importers** ([#48](https://github.com/tilnp/cassetta/issues/48)): Spotify (the extended streaming history), Apple Music (the privacy data export), and others such as
   Last.fm. Their exports have no MusicBrainz IDs, so matching and covers rely on names. Consider whether importing into ListenBrainz first and syncing covers part of it.

### The page behind a modal stays where it is ([#153](https://github.com/tilnp/cassetta/issues/153))

Done: [#162](https://github.com/tilnp/cassetta/pull/162), branch `fix/modal-scroll`. Each slice's test failed first in Chromium, Firefox and WebKit. Not tested: touch on a real iPhone, [#163](https://github.com/tilnp/cassetta/issues/163).

- [x] S1. The page doesn't scroll while a modal is open. `modal-scroll.spec.ts`: wheel and keys on a long and a short modal in full, one of each on the others.
- [x] S2. The page is where it was after closing, however it is closed; giving the focus back doesn't scroll it. Same file.
- [x] S3. No shift sideways where the scrollbar takes up space: the page gets padding as wide as it (owner, 2026-12-27; a `scrollbar-gutter` shows as a bright strip beside the scrim).
      `modal-scrollbar.spec.ts`: long and short pages, a resized window, what is fixed or sticky, visible scrollbars. Playwright's headless Firefox hides them: run with a window (the file says how).
- [x] S4. The keys scroll a long modal: its scrolling part takes the focus while it scrolls (owner, 2026-12-27). `Dialog.test.tsx`, `modal-scroll.spec.ts`.
- [x] S5. Touch, in Chromium only (Playwright can't simulate it in the others). `modal-scroll.spec.ts`.
- [x] S6. Design and CHANGELOG. Test: `TestDocLinksResolve`.

**Findings not fixed yet:** the open issues labelled
[`bug`](https://github.com/tilnp/cassetta/issues?q=is%3Aissue+is%3Aopen+label%3Abug) and
[`chore`](https://github.com/tilnp/cassetta/issues?q=is%3Aissue+is%3Aopen+label%3Achore).
