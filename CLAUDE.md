# Cassetta: instructions for Claude and other agents

## Working rhythm (very important)

**Work in small slices.** Pick one small piece of code: write its tests, implement it, and run the tests, plus the
whole suite for that layer. Only when everything is green, move on to the next piece. A regression then shows up
right after the change that caused it. Never write several pieces before running tests. Break every larger task or
TODO into small steps first, each one test → implement → green. Record the steps as sub-items in `local/TODO.md`.

## Session scope (very important)

- **Where the plan is:** `local/TODO.md`, and nowhere else. It is organized by version (v0.6.0, v0.7.0, …): each version is a
  list of PRs, and the PR being worked on has its slices there. `local/` is not in this repository (see Local-only files). On
  GitHub, a version is a milestone with its issues. What a task is about stays in its issue.
- One prompt = one unit of work. By default the unit is one PR of the plan. A prompt may name several, or a part of one; that
  work continues on the PR's branch (created by its first session). Nothing more.
- When that unit is done (all slices green, `make check` passes, pushed, the PR open), STOP and end the session. The PR opens
  when it is complete, not after a single slice. Do not start the next one, even if it seems small or obvious.
- Before stopping, write a short handoff to `local/handoff.md`: what was done, the PR link (if any), what's next, and any open
  question. It replaces the previous one, so the file only ever holds the latest. Update `local/TODO.md` (the ticks, the PR's
  link), then commit both in `local/`'s own repository. The next session marks a merged PR as done there.
- Handoffs and review results no longer go into GitHub issues. Review results are in the PR's description, except what
  `local/held-back.md` is for (see the review procedure).
- If blocked (a failing test you can't fix, an unclear requirement, a decision that needs the owner): commit the work
  in progress, write the blocker in the handoff, push the branch, open a **draft** PR whose title starts with `WIP:`,
  and stop. Only such a draft WIP PR may be pushed with `make check` failing (its description names the failing check); a
  PR marked ready always needs a green `make check`. Never guess on a decision that belongs in an ADR.
- Once a PR is open (ready for review), never start work on its branch unless the prompt says to address
  review comments on it. A PR may first open as a draft without `WIP:` when only CI can prove its work (a workflow change); it
  is marked ready once CI is green. Before that, sessions continue on its branch; a draft WIP PR doesn't block the
  session that resumes after the owner has resolved the blocker, and the same PR is then marked ready.
- First step of every PR of the plan: write or re-check its slices in `local/TODO.md` against the ADRs and schema. Every slice
  must name its test and a checkable done criterion, and be small. Do that before any code.
- After every green slice: commit, push the branch, and tick the slice in `local/TODO.md`. Never leave more
  than one slice of work unpushed.
- When starting or resuming: read `local/handoff.md`, check the branch and `git status`, run
  `make check`, and only then continue with the first unticked slice. If there are uncommitted changes, finish that slice or discard it.
  Never build on top of work you haven't verified.

## Bug and code review procedure

Goal: find real defects systematically, not a sample. A review is done when its coverage manifest is complete, not
when "enough" bugs were found.

### When

- Before every PR: run `/code-review` on the branch diff. Run `/security-review` too when the diff touches auth,
  sessions, import/upload, backup/restore, outbound HTTP, SQL, or guest visibility.
- Run `make docker-test` and `make e2e-browsers` before opening every PR (not only when the image or the frontend changes).
- On request ("review area X") and before v1.0.0: a full-area review using the steps below.

### Steps (full-area review)

1. Scope: split the code into areas (one package or one feature each, max ~1,500 lines). Never review "the whole
   repo" in one pass.
2. Find (read-only): for each area, launch a fresh `bug-reviewer` subagent (`.claude/agents/bug-reviewer.md`). Give
   it: the area's file list, the relevant ADR numbers, docs/schema.md, and the checklist below. It must not edit code.
   The reviewer opens every relevant ADR itself, in full; this file's ADR digest is not a substitute.
3. Coverage manifest: each subagent returns every file it read, and for each file which checklist items it checked.
   Files not read = review not done; re-run for them.
4. Findings format (one per finding): area, file:line, checklist item, triggering input or sequence, who can trigger it
   (unauthenticated / guest / admin / nobody from outside), expected vs actual behaviour, severity (critical / major /
   minor), confidence 0–100. No style or naming opinions.
5. Verify: for every finding with confidence ≥ 50, write a failing test that reproduces it. If no test can be made
   to fail, drop the finding as a false positive and note why. Unverified findings are never fixed.
6. Fix: one finding = one slice: failing test → fix → whole suite + `make check` green → commit. Then search the
   codebase for the same pattern ("where else does this occur?") and fix every instance, each with its own test.
7. Re-review: After fixes, a fresh re-review is needed only if the fix commits addressed a critical, major or security
   finding; fixes for minor findings need only `make check`. When it is needed, launch a new `bug-reviewer` subagent
   (fresh context, never the one that found or fixed it) on the changed areas only.
8. Repeat steps 4–7 on what the re-review finds, until step 7 asks for no further re-review (ADR-0023 defines when a
   finding is accepted). Record the result (areas, passes, findings, fixed, dropped) in the PR's description, without
   anything step 9 keeps out of public.
9. Every finding that is neither fixed nor dropped becomes a GitHub issue of its own (one per finding; search for an
   existing one first): labels (`bug`, plus `security`, `chore` or `docs` where it fits), file:line, trigger, expected vs
   actual, severity, confidence, and "unverified" until a test reproduces it.
   **Exception: a weakness that a guest or an unauthenticated visitor can exploit is never described in public while
   unfixed**: not in an issue, comment, PR or tracked file. Write it to `local/held-back.md` and tell the owner, who decides:
   fix it now, or a private security advisory. A weakness only the admin can trigger is filed openly.

### Checklist (every area)

- Correctness against the ADRs and docs/schema.md: identity keys only via `internal/domain/keys`; invariants from
  `cassetta check`; credit, track and album rules (ADR-0008/0009/0010).
- Error paths: every error is handled, wrapped and mapped to problem+json; no partial writes on failure
  (transactions and rollbacks); generic 5xx bodies (ADR-0025).
  No error body written by a library (`http.Error`, `ServeFile*`, `ServeContent`, the `ServeMux`) bypasses the
  ErrorWriter; a problem never keeps the failed body's headers; a failure after the response started aborts the
  connection.
- Input: validation at the boundary, size limits, malicious files (ADR-0018), unicode/NFC, empty, huge, duplicate,
  out-of-order input.
  Escaping: a value put into a URI, DSN, path or other syntax is escaped for it (`url.URL`, not concatenation):
  `%`, `?`, `#` and IPv6 zones in paths and hosts.
- Logs: no submitted values, secrets or PII in any log line, debug included; library error texts (validation, JSON,
  parsing) often quote their input, so they are not logged as they are; nor are file system errors, which name a
  path taken from the request.
- Auth and visibility: every admin path enforced server-side; guests never see hidden or excluded data, counts or
  totals, nor a hidden artist in a credit list, credit string or track title (ADR-0012/0015).
- Time: DST, New Year, ISO week 53, timezone change rebuild (ADR-0014); zone rules only from `domain/time.LoadZone`
  (embedded toolchain tzdata), never `time.LoadLocation` or the host's zoneinfo (lint `zones-only-in-domain-time`).
- Concurrency: single writer, sync vs. import vs. restore overlap, cancellation, goroutine leaks, data races.
  What a job read before it took the job lock (the account, a setting) is read again under it: a restore may have replaced
  everything.
- Derivation: incremental ingest and a restore give the same catalog, covers included (ADR-0028).
- Resources: bounded memory, closed files/rows/bodies, timeouts on outbound HTTP.
  Deadlines: the one for a final write (a job's outcome) starts right before it, never before follow-up work that can
  use it up.
- Frontend: every view state handled; no unescaped HTML; API errors surfaced, not swallowed.

### Rules

- Finding and fixing never happen in the same context. The reviewer is read-only.
- Don't stop after the first findings; finish the manifest.
- A bug without a regression test is not fixed.
- Recurring bug patterns become a new checklist item or a lint/test rule, in the same change (here, in the
  `bug-reviewer` agent's checklist, and in ADR-0023 if it changes how we test).

## What this is

Cassetta is a self-hosted listening-statistics app for one ListenBrainz user: it imports a ListenBrainz export,
syncs new listens from the ListenBrainz API, and shows dashboards and Rewind for any period, with an admin who
controls what guests see. Go backend (api → services → persistence),
SQLite, React frontend, one Docker image. Start with [README.md](README.md), [docs/architecture.md](docs/architecture.md),
[docs/schema.md](docs/schema.md) and, for what comes next, `local/TODO.md`.

## Commands

```bash
make check        # the gate before every push, and in CI on every PR: refcheck, actionlint, cfcheck (no raw format characters in tracked or untracked, not ignored files; no raw combining marks or format characters in Go string or rune literals), Go fmt/lint/tests (-race)/govulncheck, web format/lint/types/tests/audit
make test         # Go + web tests
make e2e          # Playwright + axe against bin/cassetta-e2e (-tags e2e), in Chromium; part of make check
make e2e-browsers # the same tests in Firefox and WebKit (installs both): before opening every PR
make check-go, check-web, e2e-firefox, e2e-webkit SHARD=1/2   # the parts of make check and make e2e-browsers that CI runs at the same time; a new check goes into check-go or check-web
make docker-test  # build the image and check it, run the hook and script tests on bash 3.2 (make hooks-bash32) (needs Docker): before opening every PR; DOCKER_TEST_IMAGE=<tag or digest>: check that image
make bench        # 1M synthetic listens (internal/bench, tag bench): ingest floor 10,000/s, bulk-op timings, import heap ≤ 64 MiB (also a crafted 4 GiB export: 12 GiB of free disk or it skips), a backup and a restore (heap, disk, the swap under 30 s), stats and Rewind p95 budgets (CASSETTA_BENCH_EXPORT=<zip>: also a real export); minutes, never in `make check`
make fmt          # format Go and web files in place
make notices      # rewrite THIRD_PARTY_NOTICES: after every dependency change (a test fails while it is stale)
make screenshots  # rewrite docs/images from made-up listens: after a change to a page they show
make build        # web bundle + static binary in bin/
make go-build     # compile every Go package, executables into bin/ (a bare `go build ./cmd/...` writes ./cassetta)
make hooks        # once per clone: use .githooks (pre-commit checks, no file over 1 MiB or binary; Conventional Commits; pre-push runs make check on a clean worktree of each pushed ref's tip)
go test ./internal/version -run TestStringDefaultsToDev      # one Go test
(cd web && npx vitest run src/App.test.tsx)                    # one web test file
go tool -modfile=tools/go.mod golangci-lint run ./cmd/... ./internal/... ./web   # pinned Go tools (tools/go.mod); not ./... or ./web/..., which reach web/node_modules
```

Go 1.27 (`go.mod`; `toolchain go1.27.5` for GO-2026-6859 and GO-2026-7037 to -7052), Node 24 (`web/package.json` engines).

Use graphify queries for codebase questions where they help, instead of reading many files. **Refresh the graph only when the
owner asks for it** (about once per version), never on your own, not even at the start of a PR: the last refresh cost 836,000
tokens. So it can be older than the code: check what it says there. (graphify is a local tool; its output, `graphify-out/`, is gitignored and
its input exclusions are in `.graphifyignore`.)

## Rules

- **Workflow** (ADR-0026): one branch per PR (`feat/password-setup`, …), never commit on `main`.
  Conventional Commits, one concern each. `make check` passes before every push; the pre-push hook runs it on a
  clean checkout (a temporary `git worktree`) of each pushed ref's tip, not on the working tree, and blocks a failing
  push (the only exception is a draft `WIP:` PR for blocked work, pushed with
  `git push --no-verify`, see Session scope). A PR is one unit of the plan, opened with `gh` when it is
  complete; then **pause** for the owner's review. One that would exceed 80 commits is split by slice into
  several PRs titled "<title> (part 1)", "(part 2)", … (no total), each opened when its slices are complete. The
  owner merges with rebase merge (keeps the green slice commits for bisect); no squash, no merge commits. Never merge
  a PR. **Never push a tag without asking the owner first**, each time: a `v*` tag publishes a release (ADR-0032).
  `main` is never rewritten; an unmerged feature branch may be rewritten (force-push with
  `--force-with-lease`) only on the owner's explicit instruction, never otherwise.
  GitHub rebase-merge is limited to 100 commits per PR. Before opening or extending a PR, check
  `git rev-list --count main..HEAD`; keep PRs under 80 commits and split work into several PRs instead. The
  findings of a full-area review are fixed in separate PRs grouped by area, not on the review branch; the
  commit limit applies to them too.
- **Staging:** never `git add -A` or `git add .`; stage explicit paths only, and check `git status` before every
  commit.
- **Definition of done** (ADR-0023): tests written (happy **and** error paths), implemented, the whole suite green,
  and docs, README and OpenAPI updated in the same change.
- **Spec first** (ADR-0004): a new endpoint goes into `docs/api/openapi.yaml` before its handler.
- **Error disclosure** (ADR-0025): a 5xx is one of a fixed set of generic problem+json responses (500 by default, 503
  "Service temporarily unavailable") with a `requestId`: no stack traces, SQL, paths, upstream or library messages.
  `/livez` and `/readyz` are the exception: their 503 carries the health JSON body (ADR-0021). 4xx are generic per
  status; 400 lists field paths and rules, never values; every login failure is the same 401. Details go only to the
  server log. Test both the body and the log line.
- **Assume users are malicious** (ADR-0020): validate all input, enforce authorization and guest visibility in
  services, parameterized SQL only, outbound HTTP only to the allowlist, no secrets or PII in logs.
- **Identity keys** come only from `internal/domain/keys` (ADR-0010). Case changes (`strings`/`bytes`/`unicode`
  `ToLower`, `ToUpper`, `ToTitle`…) and `x/text` `norm`, `cases`, `runes`, `transform`, `secure/precis`, `width` appear only in
  `internal/domain/keys` and `internal/domain/search` (SearchFold), and `norm` also in `internal/domain/password` (NFC
  before hashing, ADR-0015); a lint test (`internal/archtest`) forbids them
  elsewhere, tests included.
- **Decisions** that are expensive to change are ADRs (`docs/adr/`, template `0000-template.md`). Update the digest
  below in the same change. Never guess a decision that belongs in an ADR: ask the owner.
- **No references to the private predecessor project** in tracked files, code, tests, commits or PRs. Justify
  decisions on their own terms. `make refcheck` and the pre-commit hook enforce it.
- **Local-only files** go in the gitignored `local/` folder: the plan (`local/TODO.md`), the latest handoff
  (`local/handoff.md`), weaknesses not fixed yet (`local/held-back.md`), how the finished parts were built
  (`local/history/`), what is parked (`local/m11/`), machine notes (`local/notes.md`), your own deploy scripts and setups.
  Nothing in it is ever committed here. It is a git repository of its own, for text files only (its `.gitignore` lists what it
  takes; never exports, databases, secrets or `.env`): commit there at the end of every unit of work, and never push it to
  GitHub. A document here names such a file in code style, never as a link. Docker, compose and proxy examples are documentation and
  go in `docs/deploy.md`, with placeholders only. Secrets
  only in `.env` (gitignored); `.env.example` holds placeholders.
- Third-party code keeps its license notice. None is adapted from Koito today; if Koito code is ever adapted, keep its MIT
  notice and list the files in a NOTICE section.

## ADR digest

| # | Decision |
|---|---|
| 0001 | Decisions are ADRs; this digest is updated with them; never guess an ADR-level decision. |
| 0002 | Go 1.27; api → services → persistence (interfaces) ← sqlite; domain is pure; an architecture test enforces it. |
| 0003 | SQLite (modernc, pure Go), WAL, single writer; pragmas via DSN; CASCADE only for owned rows; goose; sqlc; `ANALYZE` after bulk operations; a restore's swap is SQLite's online backup into the live database, one transaction on the writer; the WAL file is cut back to 64 MiB; `cassetta backup` opens it with `mode=ro`. |
| 0004 | OpenAPI 3.1 spec first; oapi-codegen strict server; kin-openapi validation; RFC 9457 problem+json. |
| 0005 | React 19/Vite/TS strict/Tailwind/TanStack Query; eight view states; skeletons are the real layout; Rewind's bar charts are our own (no Recharts); colours only in the tokens and `web/src/theme/` (ADR-0035); React Router's data router (one route around the app's own, no loaders), with a crash page without details; one guard (`web/src/unsaved/`, the only `useBlocker` and `beforeunload`) asks before a settings form with unsaved changes is left by a link, a shortcut, Back, Forward or signing out, or the theme editor is closed; forms report through `useChoices`; a redirect of the app (always `replace`) and an ended session never ask; during a save it waits 300 ms, then asks and goes on by itself once saved; one such form per page; nothing adds a history entry outside the router. |
| 0006 | Listen identity `UNIQUE(account_id, listened_at, recording_msid)`; no msid, fractional time, a `listened_at` absent, not a number or outside [0, 9999-12-31), blank artist/track name, or a submitted part over 10,240 bytes (LB's limit; `mbid_mapping` not counted; reason `malformed`) → rejected and counted (`N.0` is integral); submitted columns never rewritten; only sync updates LB mapping columns. |
| 0007 | Write-time entities; folded match keys decide identity; MBIDs are never match keys. |
| 0008 | Credits: override > MB list > `artist_names` > separators, + title feats; a feat. part in an artist name is split off too ("Alpha (feat. Hush)" → Alpha, Hush); a separator's space is any white space, invisible characters inside it are skipped but are no space themselves; both lists stored, canonical JSON; a play counts for every credited artist. |
| 0009 | Track = primary artist + title key (song across releases); release = album artist (first artist of `release_artist_name`, else primary) + submitted release-name key; Various Artists. |
| 0010 | Key version 1: fold = lower(NFC(trim)), canonically equivalent spellings key alike even past x/text's 30-mark stream-safe limit; track key strips remaster/bonus/feat. (with the comma, spaced slash or dash right before a feat. part); one feat. parser for keys, credits and display (well-formed forms guaranteed to hide an artist from guests, malformed ones best effort: known limits); album key strips edition labels, any "… Edition", EP/Single; display name = most-played spelling, recounted at the end of a job. Before v0.1.0 a key change may keep version 1 (no database to keep); from v0.1.0 on it bumps the version: imports and syncs are refused until a backup is restored with the new version, which derives the catalog again (ADR-0028). |
| 0011 | Editing the catalog: parked 2026-12-29, not built; nothing in the app can hide, exclude, merge or rename. |
| 0012 | Hidden: out of charts, still in play totals (guests' distinct counts leave it out); so is a track or release filed under a hidden artist. Guests never see a hidden artist in a credit (credit lists filtered, track and release titles without feat. parts, a leading unbracketed "feat."/"featuring" one too but not "ft.", "Untitled track"/"Untitled release" if nothing is left); a top track shows its most-played credit in the timeframe (a tie: heard first in local time, then identity). Excluded: counts nowhere (display names still count it). `excluded` bits kept by one function. Guests see statistics only on the overview (its top lists capped at 10 entries, 25 with `guest_show_more`, off by default) and Rewind, within the guest access periods and revealing-detail toggles; any later statistics page is admin-only; a guest deriving a single day's activity (totals or top-list items) by differencing overlapping periods, within one visit or across visits, or the first listen's day from plays ÷ the all-time average, is an accepted limit. A guest gets no cover of anything hidden (404), a hidden album never stands in for a track or artist, and what is printed on a visible cover is an accepted limit. Guests see the heatmap and streak dates only with `guest_heatmap` (on by default; streak lengths always); the overview's "Day" timeframe (`last-24-hours`) is off by default, and turning it off doesn't stop that differencing; the kind `day` is never for guests; the UI shows a 5xx's `requestId` only to the admin. A guest's pages are Home, Rewind (if allowed), Settings and About; the ListenBrainz username is in no page and no answer a guest gets (`TestNoAnswerToAGuestHasTheUsername`). Rewind: hidden entities in no ranked card, for the admin either; a period's first and last track admin-only; a play milestone without its track for guests (ADR-0034). |
| 0013 | No counters: GROUP BY over covering per-entity indexes on modernc; 250 ms p95 at 1M; all-time totals warmed after ingest/sync, cold ≤ 1 s; cache keyed by `db_generation` (DB row, stats-changing writes); a request's statistic gets at most 55 s, waiting included, then a 503, at a shutdown at once; equal requests share one read (different pages of one top list don't: at most 55 per list, timeframe and generation for a guest, 325 with the cap of 25, accepted), the cache holds at most 1,024 entries of 32 MiB together; `stale_entities` is a work queue, not a counter; Rewind adds no counter either (ADR-0033). |
| 0014 | Raw UTC `listened_at` + derived `local_ts` (one writer); periods are integer ranges; never SQLite `'localtime'`; zone rules only from the toolchain's embedded tzdata, their fingerprint stored, a change rebuilds at startup before ready; setting the same zone again changes nothing while the rules are the same; presets include `last-24-hours` (local wall-clock hours; on a DST fall-back night it can miss the repeated hour's first pass, accepted); average daily plays divide a rolling window by its length (1, 7, 30, 365 days), a current calendar period by its days so far; the overview uses the rolling presets, all time and custom, Rewind the calendar kinds; guests use only the kinds in `guest_timeframes` (default all-time, last 365 and 30 days), never a calendar kind (400 in the settings API, 403 in `/api/stats/*`; those stored by 0.5 or older open nothing, stay until the next save and fill `guest_rewind` after an upgrade from 0.3), a guest's custom range is whole calendar months, however far back, the heatmap and streak dates only with `guest_heatmap` (default on; streak lengths always), all enforced in `services/period`; `GET /api/viewer` tells the viewer what it may use. Rewind has year, month, ISO week and all time, no day; its guest access is `guest_rewind`, separate from `guest_timeframes`. |
| 0015 | One admin (argon2id 64 MiB/t3/p4 hash in the setting `admin_password_hash`, read at every sign-in; the password in NFC, unassigned code points refused, 15–1,024 code points). A new installation (no account, no `admin_credential`, no hash) logs a one-time setup code (120 bits, in memory, new per start); `POST /api/setup/password` (public, limited like a sign-in, the right code also during a wait) stores the first password in one transaction; not new and no hash or a damaged one: `serve` refuses to start and names `docker run … set-password`; `CASSETTA_ADMIN_PASSWORD_HASH` is no setting, only a 0.6 database takes its hash over once, if it matches `admin_credential` (removable in v1.0.0); `cassetta set-password` changes it under the job lock, repairs a damaged one and ends all sessions; `PUT /api/settings/password` (admin) changes it with the current one, checked with the sign-in's limiter and slots: a wrong one is a 400 at `/currentPassword`, never a 401, one transaction ends every session and starts this browser's new one, no job lock; database files 0600, a warning where that fails. DB sessions (SHA-256 of 256-bit tokens; idle 7 d, absolute 30 d; stored only if the verified hash is still the stored one), `__Host-` cookie HttpOnly Secure SameSite=Strict, CSRF header + `CrossOriginProtection` on every mutation, login backoff per IP or /64 (no lockout; accepted limits: a full table of 10,000 clients is scanned, 24 h count from the last admitted attempt), 2 verification slots shared by all clients (accepted risk: rate-limit at the proxy), a login still queued at a shutdown gets the 503 at once; a sign-out, a sign-in's new session (which replaces the previous one, or the sign-in fails; deleting expired sessions afterwards only warns) and the saves of the sync schedule, guest access and Rewind's cards wait at most 30 s for the database's writer (import batches hold it 13–17 s), then a 503, at a shutdown at once; an IPv4-mapped trusted proxy is refused at startup; spec default security is admin, enforced before validation and again in services; setup is admin-only; guest access (kinds, custom span, heatmap, top-list cap) decided in `services/period`, set in one write (`PUT /api/settings/guest-access`), exposed by `GET /api/viewer`; a restore keeps the current password and sessions. |
| 0016 | LB username only in `accounts` (one current); shared catalog; user change = keep (dormant) or delete (+ cleanup), or the same account under a new name, which keeps everything: planned for v1.0.0, not built, so only tests reach `account-changed`; restoring another user's backup (second confirmation) replaces the account with everything else, on purpose, and is not that user change. |
| 0017 | Sync: User-Agent `cassetta/<version>` (+ ` (<contact>)` from the optional `CASSETTA_CONTACT`, never logged); backward `max_ts` paging (the boundary second refetched and deduplicated), ≥ 1 s apart, 5 attempts (429 waits `X-RateLimit-Reset-In`; any status but 200 and 404 is retried), 10 in all when a 200 isn't what was asked for (LB's "Verifying your browser" page; 2, 4, 8, 16, then 30 s; never passed or avoided: no browser User-Agent, cookies or script), an `upstream` failure logged with a `reason` of our own words, 7-day lookback, re-mapped listens re-resolved, an undecodable listen is skipped, logged without its content and counted as `malformed`, never failing its page (a stored listen whose LB copy is malformed is removed by a full or range sync, within the guard: accepted); orphans cleaned, staging + atomic swap, a skipped second (> 1,000 listens) keeps its stored listens (a malformed LB copy of one is not a rejection), vanished guard max(10, 1 %); full sync manual only, its swap checked against the listens fetched (`count_mismatch` rolls back), then against LB's listen-count one way only (lower here = mismatch, higher = `lbBehind`), both derived; fixed error classes; queued names are recounted before the outcome (leftovers at the next start); the outcome is stored under its own deadline, the only step that outlives a shutdown (follow-up work is canceled, leftover staging cleared at the next start); the account read again under the job lock (a restore can replace it); manual trigger 5 then 1/10 min; scheduler at local midnight + k × interval, planned from the clock as it is (a clock set back is caught within the hour; only the time that already ran is skipped); one global job lock. |
| 0018 | Import: the raw zip streamed to `/data/tmp` (1 GiB, read deadline per read) under a one-upload guard, the job lock taken only once it is checked (waited for up to 20 s; a busy 409 refunds the rate-limit token); magic bytes; central directory scanned before `archive/zip` (no zip64 or comment, ≤ 10,000 entries); every name validated; bounded streams (1 GiB per entry, 4 GiB total), nothing extracted; a listen's submitted part at most 10,240 bytes (import and sync); a verify pass before any write; another user's export is the problem type `username-mismatch` until confirmed; limits are fixed constants; memory never grows with the listens: names are picked in SQL (sorts spill to `SQLITE_TMPDIR`), queued by the batches (`stale_entities`) and recounted once at the job's end, on its context (leftovers at the next start, under the job lock); the outcome is stored under its own deadline, a shutdown cancels `ANALYZE` and the recount and ends an upload with a 503; fuzzed. |
| 0019 | Backup: a logical zip (NDJSON, `manifest.json` last with counts and SHA-256) of raw data only: accounts, listens (submitted, LB mapping, origin), the admin's settings, finished sync runs; never sessions, the password hash or its fingerprint, the cover key or covers; the catalog is derived again on restore. Format version 4 (2: `guest_rewind`, 3: `rewind_cards`, released with v0.5.0, still 3 in v0.6.0, 4: `themes` and `keyboard_shortcuts`, in v0.7.0): older converted, newer refused (`backup-too-new`); a new table or setting in it bumps the version, with a restore test of the previous one. Made while Cassetta runs from one read snapshot, streamed, no job lock, cut off after 60 s without progress or 1 h: `GET /api/backup` (one at a time) and `cassetta backup` (stdout, read-only, exact schema, no terminal). Restore: admin only, `confirmReplace=true` (typed "replace"), 1 GiB zip, 8 GiB unpacked, 512 MiB per file, 32 MiB per line (the writer keeps the same limits); into a fresh DB, every invariant checked, then swapped in one transaction with the password and the sessions kept, `db_generation` above the live one and a new cover key; the replaced database stays as `/data/before-restore.db` (newest only; a failed restore keeps the previous one); too little disk space (up to about 4× the database free is asked for, 3× used) is refused before anything changes (`not-enough-space`); without an account from the setup page, admin only; no `cassetta restore`; an uploaded SQLite file is never opened. |
| 0020 | Strict CSP and headers; parameterized SQL; rate limits; outbound only through `internal/outbound` (https, allowlisted host, default port, public address checked after DNS, no env proxy, redirects re-checked; `*.archive.org` by whole labels, for covers only); covers: JPEG only, ≤ 2 MiB, ≤ 1,024 px per side and ≤ 100 scans checked before a full decode, and again the first time a stored file is served after a start or a change (one at a time), every `/api/art/` answer with `nosniff`, `default-src 'none'; sandbox` and `inline`; fake servers only in `e2e` builds; no secrets/PII in logs, the setup code's one line (past the level filter) excepted, the method only as a known token (else `other`); a body still being received at a shutdown gets an immediate 503, and an answer whose request body wasn't read to its end closes the connection (read on for at most 0.5 s), and writes still stuck 6 s into a shutdown are cut off; `OPTIONS *` is 200, any other `*` 400; vuln checks. |
| 0021 | `/livez` (process), `/readyz` (DB + migration version + startup jobs done, never LB), both only `status` and `version`; `cassetta healthcheck` for Docker. |
| 0022 | Cover art (M12): only the Cover Art Archive, only by a listen's `caa_release_mbid`, only through Cassetta. Album = the cover most of its counted listens name; track and artist = their most-played shown album with one (ties: heard first, then the MBID's bytes); recomputed as a whole after an import, a sync or a timezone change and at startup when `covers_generation` ≠ `db_generation`. `/api/art/{kind}/{id}` with an opaque `cover` (an HMAC over kind, id and the cover's MBID, which itself is never sent) and a `sig` over kind, id and `cover` (no nonce, no expiry), verified before the entity is looked up; then `cover` must match its cover now, visibility checked on every request (a guest gets none while neither a timeframe nor a kind of Rewind is open to guests), every "no cover now" a 404 (503 only at a shutdown); the key is new on a restore and `cassetta rotate-art-key`. Files in `/data/cache/art`, 512 MiB, evicting the least recently served first (an mtime Cassetta sets itself, never atime), not in the backup; no `image_cache`. Fetched when first shown: 10 s wait, 32 waiting, 4 at once, 2 starts/s, no retry; 429/503 pause all (≤ 1 h), 5 failures pause 5 min, a 404 is kept 30 days. `private, max-age=86400` + ETag. Setting `cover_art` on by default; no `CASSETTA_CONTACT` to the archive; the admin can't choose a cover (#166, parked). |
| 0023 | TDD in small slices; error paths tested; `make check` (Go tests with `-race`) before every push, enforced by the pre-push hook on a clean worktree of each pushed ref's tip, not every commit in the range; CI on the PR (ADR-0032) is the required gate, the hook the early one, no retries; CI runs `make check` and `make e2e-browsers` in parts, a test fails if a command or a shard is in no job, locally each stays one command; no e2e project may depend on the browser's projects (Playwright wouldn't divide them), so `backup` is a teardown; `make check` runs Playwright in Chromium, `make e2e-browsers` in Firefox and WebKit before every PR (a layout check may allow them up to 1 px; two groups of tests a browser can't run are skipped there with the owner's OK: sideways shift in headless Firefox, touch outside Chromium; the tests of what fits, tag `LAYOUT`, also in a bundled wide font), in WebKit without `Cross-Origin-Opener-Policy` (its bug, #134; the switch only in `e2e` builds, a default-build test asserts the header); plain `.githooks`, compatible with bash 3.2 (macOS) and without GNU coreutils; `cfcheck`: no raw Cf in any file, no raw combining mark or Cf in a Go literal; a finding is accepted at confidence ≥ 50 + a failing test; a fresh re-review only after fixes for a critical, major or security finding; a finding not fixed becomes a GitHub issue, but a weakness a guest or unauthenticated visitor can exploit is never described in public while unfixed. |
| 0024 | Config from `CASSETTA_*` env (+ `_FILE`), validated at startup, none required; runtime settings and the password in the DB. |
| 0025 | Fixed generic 5xx set (500, 503) with `requestId`; generic 4xx, a 400 lists at most 100 failures; problem types of their own, with fixed texts, only where the client can act on them (`username-mismatch`, `backup-too-new`; the 409s `job-running`, `setup-required`, `account-changed`, `not-enough-space`); details only in logs; a client's hang-up (its request's context canceled) is an aborted request at info, not a 500. |
| 0026 | Conventional Commits, one branch and one PR per unit of the plan (over 80 commits: split by slice into "(part 1)", "(part 2)", …), opened when complete, then pause; planned by version, a GitHub milestone per version, one GitHub issue per finding, task or idea; the plan and its slices in `local/TODO.md`, the latest handoff in `local/handoff.md`, review results in the PR's description; the owner rebase-merges (no squash, no merge commits); draft WIP PR when blocked; `main` never rewritten, an unmerged feature branch only on the owner's explicit instruction; `local/` for plan/handoff/history/notes/deploy, a git repository of its own that never goes to GitHub; pre-commit rejects files over 1 MiB or binary, except PNG screenshots of made-up data in `docs/images/` (at most 1 MiB); Docker, compose and proxy examples are documentation, personal setups stay in `local/`. |
| 0027 | Search: parked 2026-12-29, not built; guests never search, and `GET /api/viewer` has no field for it. |
| 0028 | The catalog is derived from the listens, `key_version` stored, ingest refuses another one; a restore derives everything again (new ids, new cover key), the only way to do so: there is no `cassetta rebuild`; incremental == derived from scratch once the recount queue is empty. |
| 0029 | `serve` refuses to start on a database with a newer schema than the binary's: checked before any write, the error names both versions, no override; rollback = without a migration in between just the older version on the current database, else the database copied before the upgrade and put back, or (between versions from M9 on) a backup restored on the older version's setup page, on an emptied volume. |
| 0030 | PWA (planned for v0.7.0, not built yet): the service worker caches the app shell only (`index.html`, its hashed files, manifest, icons), never an `/api` answer; offline the app opens and says the server can't be reached, no statistics. |
| 0031 | MIT (`LICENSE`); `THIRD_PARTY_NOTICES` is generated (`make notices`) from what is shipped: the Go modules in the binary, the Go toolchain, the npm packages in the bundle; `make check` fails while it is stale; allowed licenses: MIT, BSD-2/3-Clause, ISC, Apache-2.0, 0BSD, CC0-1.0, Unlicense, BlueOak-1.0.0, SQLite's public domain, recognised by their text; another one is the owner's decision; both files are in the image, in `/licenses/`. |
| 0032 | SemVer; a git tag `vX.Y.Z` or `vX.Y.Z-rc.N`, on `main`, higher than every other, never moved, the owner asked before each push; image tags `0.1.0` (never moves), `0.1`, `latest`, an rc only its own; an rc is required if `release.yml`, `scripts/release.sh`, `scripts/docker-test.sh` or the `Dockerfile` changed since the last release, else optional; notes from the CHANGELOG (`[X.Y.Z]`, an rc else `[Unreleased]`), also built into the About page as data, without "Before you upgrade", none in a development build; `ci.yml` on PRs only (`make check`, `make e2e-browsers`, `make docker-test` into `main`), no retries, the first two in parallel parts (`check-go`, `check-web`; `e2e-firefox`, `e2e-webkit` in 2 shards) with a final job each that has the required check's name, always runs and passes only if every part succeeded; `release.yml` has one job per privilege (guard → build, push by digest → test that digest on amd64 and arm64 → tag → publish), its logic in `scripts/release.sh`; workflow rules enforced by `internal/buildtest`: only four GitHub actions, pinned by full SHA, `contents: read` by default, at most one write scope per job, never `pull_request_target`, no expression in a script, no stored credentials, hosted runners, timeouts, no cache in a release; base images and BuildKit pinned by digest; Dependabot monthly, actions and base images only, never a new Go or Node version: Node is build-only, updated by hand with `engines` in `web/package.json`. |
| 0033 | Rewind (`2025`, `2025-03`, `2025-W14`, `all`): no snapshot table, no migration; two cached parts per `db_generation`: the history (one pass over all counted listens: first listens, long gaps, milestones) and the period (one pass plus the top lists and totals); order = `local_ts`, `listened_at`, `recording_msid`; only periods that are over can be opened (a week from the Monday after it, a month from the next 1st), a running one is like a future one; a year from 25 December as a preview up to today (`preview`, `until`), compared with the same dates of the year before, final from 1 January; compared with the whole previous period otherwise; `GET /api/rewind` names the running period of each open kind as `upcoming` with the day it opens, never any data of it; 64 MiB of live memory per computation, one at a time, else a 503; cards without enough data are left out, thresholds in the ADR; warmed after an import, sync, restore, timezone change and at a start; budgets p95 at 1M: warm 50 ms, week/month/year 1 s, all time 2.5 s, history 2.5 s; setting `rewind_cards`: the cards switched off, for everyone and every period, all but the main one; left out after the cache (nothing computed again, no `db_generation`), and the answer and the page never say why a card is absent; one definition of the cards and their periods in `domain/rewind`; reading ignores unknown cards, saving refuses them. |
| 0034 | Guests in Rewind: setting `guest_rewind` (year on/5 back, month on/12, week off/4, all time off, single days off, listening habits off; how far back counts from the newest available period), a default of its own on a new installation, filled once from the calendar kinds stored in `guest_timeframes` after an upgrade from 0.3 or a restore of its backup, enforced in `services/period`, fails closed; one 403 for off, too far back and not available yet; every date through one function (day, else week, else month, else none, by what the guest may open; the running week is named too where weeks are open, else the running month where months are, never both, though their Rewind stays closed; this can narrow a date down to a few days or one, accepted), never a time of day; bookends admin-only; cover wall 9 covers, 18 with `guest_show_more`; `/api/stats/*` has no calendar periods for guests, but Rewind's limits don't apply to a custom range (accepted); applies on top of `rewind_cards` (ADR-0033); one function says what keeps a card, or a part of it, from guests; a later card that shows guests a new kind of data gets a guest setting that starts off. |
| 0035 | A theme is one palette, light or dark by its background, no mode switch: Automatic (default, follows the system), Default light, Default dark, 9 more built-in ones (never removable), at most 20 own ones; six colours (background, surface, border, text, muted text, accent), the rest calculated in `web/src/theme/`; built-in themes meet every pair of `docs/design.md` (test), an own one warns below 4.5 : 1, a text colour below 3 : 1 on background or surface is refused (browser and server); the admin's in the setting `themes` (no migration, no `db_generation`, in the backup), a guest's in `localStorage`; guests start with Automatic and are never sent anything about the admin's; `active` empty until the admin first chooses, until then each browser's own choice; a hashed classic script in the head sets the colours before the first paint from the browser's storage only (CSP unchanged, the page the same for everyone); accepted: one load with the previous colours after a change on another device or a session that ended meanwhile; theme files: JSON, format and version, 8 KiB, exact members, only `#rrggbb`, only fill the editor; a theme change loads no statistics. |
| 0036 | Keyboard shortcuts: one registry in `web/src/shortcuts/` that the only key listener and the list both read, no key twice on a page (test); a letter per page of the navigation (`o`, `r`, `s`, `a`), `?` opens the list, left and right the overview's time frame (never Custom), Rewind's period and the section of Settings, Shift with left and right Rewind's kind (right is longer), up and down never; by the character typed; none fires while typing, with Ctrl, Alt or Meta, under a dialog, during an upload (leaving the page cancels it), on the setup page, on a held key, or until the setting is known, and the arrow keys stay with a focused control that uses them; no listener ever confirms on Enter; letters and tabs focus and click their link, the others leave the focus and a status line says the choice; the switch in Settings › Appearance is on by default: the admin's in the setting `keyboard_shortcuts` (no migration, no `db_generation`, in the backup), a guest's in `localStorage`, and a guest is never sent anything about the admin's; an area that scrolls sideways where left and right are shortcuts must keep them (test), except the row of sections in Settings, which brings the section they open into view. |
