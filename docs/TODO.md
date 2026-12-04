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
| M0 | Foundations: spikes, repo, docs, ADRs | 1 | in review | #1 |
| M1 | Walking skeleton: config, server, errors, health, headers, SPA, Docker | 1 | todo | |
| M2 | Domain core: keys, credit splitting, resolution, local time | 1 | todo | |
| M3 | Persistence + ingest | 1 | todo | |
| M4 | Auth, first-run setup, settings | 1 | todo | |
| M5 | Export import | 1 | todo | |
| M6 | Sync with ListenBrainz | 1 | todo | |
| M7 | Stats API | 1 | todo | |
| M8 | Frontend, iteration 1 | 1 | todo | |
| M9 | Backup export/import, then LB user change | 2 | todo | |
| M10 | Rewind | 2 | todo | |
| M11 | Changes engine, editing UI, `cassetta rebuild` | 2 | todo | |
| M12 | Cover art proxy | 2 | todo | |
| M13+ | Themes, keyboard shortcuts, search, merge suggestions | 3 | todo | |

## Features

| Feature | Priority | Iter. | Milestones | Status | PR |
|---|---|---|---|---|---|
| First-run setup: admin login, LB username in the UI | P0 | 1 | M4, M8 | todo | |
| ListenBrainz export import (secure) | P0 | 1 | M5, M8 | todo | |
| Periodic sync + manual trigger + status | P0 | 1 | M6, M8 | todo | |
| Entity model, credit splitting, match keys | P0 | 1 | M2, M3 | todo | |
| Homepage: heatmap, all-time stats, top tracks/artists/albums (expandable, paginated) | P0 | 1 | M7, M8 | todo | |
| Timeframes + admin control of guest-visible timeframes | P0 | 1 | M4, M7, M8 | todo | |
| Guest read-only access, enforced server-side | P0 | 1 | M4, M7 | todo | |
| Health checks (`/livez`, `/readyz`, `cassetta healthcheck`) | P0 | 1 | M1 | todo | |
| Accessibility baseline, view-state model, exact skeletons | P0 | 1 | M8 | todo | |
| Docker image | P0 | 1 | M1, M8 | todo | |
| Backup export + import | P1 | 2 | M9 | todo | |
| Change LB user (keep / delete) | P1 | 2 | M9 | todo | |
| Rewind (any period) | P1 | 2 | M10 | todo | |
| Entity editing: rename, merge, hide, exclude, split off, set album artist, move track to release; staged tray | P1 | 2 | M11 | todo | |
| `cassetta rebuild` (edits survive key changes) | P1 | 2 | M11 | todo | |
| Cover art proxy | P2 | 2 | M12 | todo | |
| Themes (built-in presets, custom editor, contrast check) | P2 | 3 | M13+ | todo | |
| Keyboard shortcuts (central registry, help overlay) | P2 | 3 | M13+ | todo | |
| Search (+ guest toggle) | P2 | 3 | M13+ | todo | |
| Merge suggestions (same-MBID tier, fuzzy) | P3 | 3 | M13+ | todo | |
| Other importers (Spotify, Last.fm, Maloja) | P4 | later | | deferred | |

## M0 Foundations

- [x] Spike 1: 1M-listen benchmark on modernc (prototype schema, synthetic data) → ADR-0013
- [x] Spike 1b: modernc vs mattn, and covering entity indexes (all-time and ranged) → ADR-0013
- Spike 2: field coverage in a real ListenBrainz export → ADR-0006, 0009, 0010, 0018: **moved** to M2's first slice
  (the export is in `local/`)
- [x] Spike 3: FTS5 trigram in modernc → ADR-0027
- [x] Repo: `.gitignore`, `go.mod`, `cmd/cassetta version`, `tools/go.mod` (golangci-lint, govulncheck)
- [x] Web scaffold: React 19, Vite, TS strict, Vitest, ESLint (strict, jsx-a11y), Prettier
- [x] Makefile (`make check`, `make refcheck`, `make hooks`), `.githooks/`, `.env.example`
- [x] README, `docs/architecture.md`, `docs/schema.md`, `docs/api/openapi.yaml` (error model)
- [x] ADRs 0001–0028, CLAUDE.md, this file
- [x] Private GitHub repo, branch `chore/m0-foundations`, PR #1
- [x] Handoff
- [x] Race detector in `make check`; Go checks limited to `./cmd/... ./internal/...` (not `web/node_modules`)
- [x] Bug and code review procedure in CLAUDE.md; read-only `bug-reviewer` agent (`.claude/agents/`)
- [x] ADR-0013 amendment accepted: covering per-entity indexes, modernc, warmed all-time totals (cold ≤ 1 s)
- [x] PR #1 review fixes: ADRs, schema.md and architecture.md made consistent; owner decisions recorded (listen
      column groups, release key source, credit lists, track release rules, session scope, WIP drafts); open
      questions settled; M1–M8 re-sliced test-first

### Handoff (M0, 2026-12-04)

- **Done:** repo and tooling, `make check`, git hooks, web scaffold, README, architecture, planned schema, API error
  model, ADRs 0001–0028, CLAUDE.md, this file. Spikes 1 (benchmark) and 3 (FTS5) ran; results are in ADR-0013 and
  ADR-0027.
- **PR:** https://github.com/tilnp/cassetta/pull/1 (waiting for the owner's review).
- **Changed from the plan:** Go 1.27 (not 1.25); plain `.githooks/` instead of lefthook (it didn't build with the
  other pinned tools); ESLint 9 (plugins don't support 10 yet).
- **Open:** none. The export for spike 2 is in `local/`; M2's first slice scans it. All open questions were settled
  on 2026-12-04 (the owner accepted the plan defaults). See [Open questions](#open-questions).
- **Next:** after PR #1 is merged, M1 (walking skeleton) in a new session opened in this repository, starting with
  the architecture test, then the toolchain bump (GO-2026-6859).

## M1 Walking skeleton

Each slice updates README, architecture.md and this file in the same commit (ADR-0026); there is no separate docs
slice.

- [ ] Architecture test (ADR-0002), before any feature code: layer rules over `go list -deps` (`api` → `services` →
      `persistence` interfaces ← `persistence/sqlite`; `domain` imports nothing outside `internal/domain`); a
      test-only fixture breaking each rule proves the test fails
- [ ] Go toolchain ≥ 1.27.4 (`toolchain` line in `go.mod`): GO-2026-6859, an HTTP/1 server crash via a
      `MaxBytesReader` race in `net/http`, fixed in go1.27.4; `govulncheck` will flag it once the server exists
- [ ] Config: env → typed `Config`, fail fast naming the variable; `*_FILE` variants; tests per variable and error
- [ ] `cassetta serve`: HTTP server with timeouts and graceful shutdown
- [ ] Request-id middleware + JSON `slog` logger (request id, route, status, duration; no PII)
- [ ] problem+json writer; error mapping in one place; the fixed 5xx set, 500 and 503 (ADR-0025)
- [ ] Recover middleware: a panic → generic 500 with `requestId`, detail only in the captured log
- [ ] Forced internal error → generic 500; log line has the error chain
- [ ] Security headers + CSP on every response (table test over all routes, incl. 404 and errors)
- [ ] OpenAPI: `/livez` and `/readyz` in the spec; `oapi-codegen` strict server generated and routed; test: both
      answer through the generated server
- [ ] `make check` fails when generated server code is stale; test: a hand-edited generated file fails the check
- [ ] Request validation (`kin-openapi`) → 400 lists fields and rules, never values; response validation in tests
- [ ] SQLite open: DSN pragmas, single writer, read pool; test `foreign_keys = 1` on every pooled connection
- [ ] goose runner with embedded migrations; version check helper (tested with a test-only migrations FS)
- [ ] `/livez` 200; `/readyz` 200 / 503 (DB down, migrations behind), both with the health body, not problem+json
      (ADR-0021); ListenBrainz never consulted
- [ ] `cassetta healthcheck` (exit 0/1)
- [ ] SPA: embedded `web/dist`; unknown non-API paths serve the shell; test: a deep link returns the shell
- [ ] SPA: bootstrap JSON in `<script type="application/json">` via `html/template`; test: a value containing
      `</script>` can't break out
- [ ] SPA: cache headers (hashed assets immutable, the shell `no-cache`); test per asset kind
- [ ] Unknown `/api/…` → problem 404, never the SPA shell
- [ ] Playwright + axe setup, smoke test against the built binary; `make e2e`, wired into `make check`
- [ ] Dockerfile: web stage, Go stage (static), distroless non-root runtime, `/data`, HEALTHCHECK. `make docker-test`
      builds the image and asserts: the image user is not root/0; the binary is static (`CGO_ENABLED=0` in
      `go version -m`); a HEALTHCHECK is defined and the container becomes healthy with an empty `/data`. It needs
      Docker, so it runs before every PR that touches the image rather than in `make check`

## M2 Domain core (pure)

- [ ] Export scan (spike 2, moved from M0) on `local/listenbrainz_tilnp_1796421579.zip`. First extend
      `local/spikes/exportscan` to also report the largest line, the entry count and per-entry and total
      uncompressed bytes, and to print 50 random examples per title-tag class. Then run it and apply these rules
      (shares are of all listens):
      - ADR-0006: missing `recording_msid` or fractional `listened_at` above 0.1 % → **stop and ask the owner**
        (rejecting them would drop real listens); otherwise record the counts.
      - ADR-0009: missing `release_name` above 10 % → stop and ask (that many listens would have no release). The
        `release_artist_name(s)` share is recorded only: it decides how often the primary-artist fallback runs.
      - ADR-0010: a reviewed example that the v1 rules strip wrongly, or a tag spelling they miss in more than
        0.1 % → stop and ask before the key slices; otherwise record the counts.
      - ADR-0018: the largest line, the entry count or the uncompressed total above half of its default limit →
        stop and ask (the default needs raising); otherwise record them.
- [ ] Record the results as amendments to ADR-0006/0009/0010/0018; remove their "pending" lines and statuses; update
      the ADR index and the CLAUDE.md digest; note the result on M0's spike 2 line and on question B
- [ ] `keys.Fold`: NFC, lowercase, trim, collapse whitespace; golden table; property: idempotent
- [ ] Track title key: strip remaster tags
- [ ] Track title key: strip feat. parts and return the parsed names (never "with")
- [ ] Release title key: strip edition labels
- [ ] Fallback when stripping leaves nothing; `keys.Version = 1`; golden table file pins version 1
- [ ] `search.Fold` (diacritics removed), for search only
- [ ] Lint test: no `strings.ToLower` / `norm.*` outside `domain/keys` and `domain/search`
- [ ] `credits.Split`: separators (case-insensitive, trimmed, empties dropped, deduped)
- [ ] Never-split list, also inside longer strings
- [ ] Source precedence: override > MusicBrainz list > `artist_names` > separators; both lists kept in the source
- [ ] Title feats appended after artist-field artists, deduped; property: never empty
- [ ] `resolve.Listen`: credit identity, primary artist, track key scope
- [ ] `resolve.Listen`: release key from the submitted `release_name` only (`release_group_name` never used); no
      release name → no release
- [ ] Album artist order: submitted release artist > primary artist; "Various Artists" → compilation
- [ ] Property: resolution doesn't depend on input order
- [ ] `time.LocalTS`: DST spring/fall, New Year, ISO week 53, +5:45 zone

## M3 Persistence + ingest

- [ ] Migration `0001` (iteration-1 tables incl. the covering per-entity indexes, [schema.md](schema.md)); FK pragma test
- [ ] Partial unique index refuses a second current account
- [ ] RESTRICT FKs refuse a dangling delete; CASCADE removes only owned rows (listens, sync runs and import jobs by
      account; staging listens by run)
- [ ] `sqlc` pinned in `tools/go.mod`, first queries; `make check` runs `sqlc diff` and fails when generated code is
      stale; test: a changed query without regenerating fails the check
- [ ] `db_generation`: the store bumps it once per committed write; test: every write path bumps it, a rolled-back
      write doesn't
- [ ] Insert listen + dedupe on `(account_id, listened_at, recording_msid)`; API and export copies dedupe
- [ ] Duplicate with a changed LB mapping: mapping columns updated and the listen re-resolved; the stored copy's
      submitted columns never change (ADR-0006, ADR-0017)
- [ ] Rejections counted: missing msid, fractional `listened_at`
- [ ] Credit upsert (identity incl. both artist lists, `credit_artists`, primary artist, display name)
- [ ] Artist keys: find or create
- [ ] Release keys (album artist, compilation) and track keys
- [ ] Display names: most-played spelling unless locked
- [ ] `local_ts` on insert; timezone change rebuilds it in one transaction and bumps `db_generation`
- [ ] `RecomputeExcluded`; bit 2 matches visibility
- [ ] `IngestBatch`: re-ingest of identical listens is a no-op; every listen has a track and a credit; keys unique
- [ ] `cassetta check` runs the invariants ([schema.md](schema.md#invariants-cassetta-check-from-m3))
- [ ] `tools/synth`: seeded synthetic listens shaped like the M0 benchmark (Zipf popularity, 30 % multi-artist
      credits); test: the same seed gives the same output
- [ ] Ingest throughput benchmark (`make bench`): 1M `tools/synth` listens through `IngestBatch` with the covering
      indexes, **≥ 10,000 listens/s** in batches of 1,000 (M0 measured 32.7k/s with the narrower indexes); below
      that → stop and ask (ADR-0013 amendment item 6)
- [ ] Statistics hooks: `ANALYZE` after an import, `PRAGMA optimize` after a sync (ADR-0003); test: each runs once
      per run

## M4 Auth, setup, settings

- [ ] `cassetta hash-password` (argon2id)
- [ ] Login: verify hash in constant time; one 401 for every failure
- [ ] Sessions: create, look up, idle and absolute expiry, logout
- [ ] Session cookie attributes (`HttpOnly`, `Secure`, `SameSite=Strict`)
- [ ] CSRF: required header + `Origin` / `Sec-Fetch-Site` check on mutations
- [ ] Login rate limit with backoff; client IP via trusted proxies only
- [ ] Spec-generated test: every admin operation refuses a guest (401/403)
- [ ] First-run setup: set the LB username (creates the current account)
- [ ] Settings: timezone (triggers the `local_ts` rebuild), guest-visible timeframe kinds
- [ ] Guest-hidden timeframes refused server-side

## M5 Export import

- [ ] Upload: admin only, streamed to `/data/tmp` under `MaxBytesReader`
- [ ] Import rate limit (ADR-0020): one import job at a time (a second upload while one runs → 409); uploads
      rate-limited (429 + `Retry-After`)
- [ ] Magic-byte type check
- [ ] Zip walker: entry cap, name validation, only expected entries, nothing extracted
- [ ] Bounded reader: uncompressed bytes counted while reading (per entry and total)
- [ ] JSONL reader: max line length, strict decode, bad-line count and cap
- [ ] `user.json` username vs. the account: mismatch needs confirmation
- [ ] Import job: progress, batches through `IngestBatch`, final report (rejections per reason); `ANALYZE` afterwards
- [ ] Fuzz tests: zip walker, JSONL reader
- [ ] Malicious fixtures: zip bomb, nested zip, `../` and absolute names, huge line, wrong magic, oversize upload,
      truncated archive
- [ ] Bounded memory with a large synthetic export; re-import is idempotent

## M6 Sync

- [ ] Fake ListenBrainz server for tests (reached through a test-only dialer, so the address checks below stay on)
- [ ] Outbound HTTP client (ADR-0020): host allowlist (ListenBrainz API); test: any other host refused
- [ ] Redirects re-checked against the allowlist; test: a redirect off the allowlist is refused
- [ ] Private, loopback and link-local addresses refused after DNS resolution; tests per range, incl. an allowlisted
      name resolving to `127.0.0.1`
- [ ] `lbclient`: fetch a page by `max_ts`; timeouts; never `min_ts` + `max_ts` together
- [ ] Same-second listens across page boundaries
- [ ] 429 with `X-RateLimit-Reset-In`; bounded retries with backoff
- [ ] `listen-count`
- [ ] Incremental sync with a 7-day lookback (late listens caught; re-mapped listens keep their ids, get the new
      mapping and are re-resolved; counted in `sync_runs.updated`)
- [ ] Full / range sync through `staging_listens` + atomic swap; a failed sync leaves live data identical
- [ ] Vanished-listens guard
- [ ] Reconciliation with `listen-count`: `lb_count` and `local_count` stored; duplicates or collapsed listens reported
- [ ] Rejections per reason in `sync_runs.rejected`
- [ ] `PRAGMA optimize` after every sync; test: runs once per finished sync
- [ ] Scheduler in the configured timezone; test with a fake clock, incl. a DST day
- [ ] Manual trigger: admin only, rate-limited (429 + `Retry-After`)
- [ ] One sync at a time: a trigger or scheduled run while one is running is refused and recorded
- [ ] `sync_runs` status: running → ok / failed, counts, error class only (no upstream text); test the failed path
- [ ] `/readyz` reports `lastSync {at, ok}` from the latest run (`null` before the first); a failed sync keeps 200

## M7 Stats API

- [ ] Timeframe → `local_ts` range: presets, calendar anchors (ISO weeks), custom, all time; DST
- [ ] Fuzz test for the timeframe parser (ADR-0023): no panic; every accepted input gives a range with start < end
- [ ] Guest timeframe visibility enforced in the service
- [ ] Top artists (per credit first), `RANK() OVER`, total, `limit ≤ 500`, `offset`; hidden entities filtered
- [ ] Top tracks
- [ ] Top releases (listens without a release left out)
- [ ] Heatmap (days)
- [ ] Totals for a timeframe: plays, listening time (sum of `duration_ms`), distinct artists, releases and tracks.
      Done when they match a hand-computed fixture: an artist in several credits counts once, hidden entities'
      listens still count, excluded listens don't (ADR-0012)
- [ ] Streaks. A **streak** is a run of consecutive local days (`local_ts / 86400`) each with at least one counted
      listen (`excluded = 0`). The API returns the longest streak inside the timeframe (first day, last day, length;
      the earliest on a tie; a run crossing the timeframe's edge is cut at the edge) and, when the timeframe includes
      today, the current streak (the run ending today, or yesterday if today has no listen yet; else 0). Done when a
      fixture covers: a gap day breaks a run, a DST day counts once, a run cut at the edge, a day with only excluded
      listens breaks a run, today without listens keeps yesterday's run
- [ ] Result cache keyed by `db_generation` (from M3)
- [ ] Warm the all-time totals after every ingest (import) and sync (Apply joins in M11); test: a read right after
      ingest is a cache hit
- [ ] Stats benchmarks at 1M listens (`tools/synth` from M3) with the ADR-0013 budgets (`make bench`): top lists and
      heatmap p95 ≤ 250 ms, cold totals p95 ≤ 1 s

## M8 Frontend, iteration 1

Every slice starts with its tests: component tests for each view state (Vitest + MSW), plus the skeleton geometry
check for a view and the named Playwright flow, then the implementation until green. README and docs change in the
same commit.

- [ ] Generated API client (`openapi-typescript` + `openapi-fetch`); `make check` fails when it is stale; test: a
      typed call against MSW
- [ ] TanStack Query setup: API errors → view states (401 unauthorized, 404 not-found, network offline, 5xx error
      with the request id); a test per mapping
- [ ] Theme tokens (CSS variables) and the app shell layout
- [ ] Router: routes; an unknown route → the not-found page
- [ ] View-state components (idle, loading, success, empty, error, not-found, unauthorized, offline)
- [ ] Skeleton geometry harness (Playwright): a view's skeleton bounding boxes equal its loaded layout; every view
      slice below adds its case
- [ ] Login page (success, 401, 429)
- [ ] First-run setup wizard (LB username); Playwright: fresh start → setup → empty homepage
- [ ] Admin settings: LB user
- [ ] Admin settings: sync status and manual trigger (incl. 429)
- [ ] Admin settings: timezone (rebuild running → done)
- [ ] Admin settings: guest-visible timeframes
- [ ] Export import: upload with progress, report, errors (oversize, wrong type); Playwright: setup → import →
      homepage
- [ ] Timeframe picker (guest-hidden kinds absent); its skeleton has the real number of buttons
- [ ] Homepage: heatmap
- [ ] Homepage: all-time stats (totals, streaks)
- [ ] Homepage: top artists, tracks and albums with "show more" / pagination
- [ ] Playwright: guest vs admin (admin controls absent for guests, guest-hidden timeframes refused)
- [ ] Playwright: sync trigger end to end against the fake ListenBrainz server
- [ ] Playwright: error, empty and not-found pages
- [ ] Playwright: keyboard navigation and axe on every page; reduced motion
- [ ] Iteration-1 wrap-up: `make docker-test` also runs the Playwright smoke (setup → import → homepage) against the
      container started with an empty `/data`

## Iterations 2 and 3

Sliced when they start. Order: M9 backup export/import, then the LB user change; M10 Rewind; M11 changes engine,
editing UI and `cassetta rebuild` (its migration adds `changesets`, `changes` and `track_release_rules`; Apply
re-warms the all-time totals; slices op by op, incl. move track to release, each op's constraint collisions first,
then the random-merge property test); M12 cover art; then themes, keyboard shortcuts, search with the guest toggle
(incl. `search_keys` for short queries), merge suggestions.

## Open questions

All settled: on 2026-12-04 the owner accepted the plan defaults (PR #1 review) and answered B and 11.

| # | Question | Default / answer | Status |
|---|---|---|---|
| A | ADR-0013 amendment: covering entity indexes, keep modernc, no rollup? | Accepted; totals warmed in the cache, cold ≤ 1 s | settled |
| B | A real ListenBrainz export in `local/` for spike 2 (msid coverage, release artist, title tags) | Supplied (`local/`); M2's first slice scans it | settled |
| 1 | Editing and search still in scope (iterations 2 and 3)? | Yes | settled |
| 2 | "Keep" on user change: stats show only the current account; one shared catalog | Yes | settled |
| 3 | Admin password only as an env argon2id hash, no web setup | Yes | settled |
| 4 | One admin-set IANA zone for everyone (default from env); ISO weeks (Monday) | Yes | settled |
| 5 | Timeframes: last 7/30/365 days; any day/week/month/year; custom range; all time; each toggled for guests | As listed | settled |
| 6 | Rewind periods: year and month (custom range in iteration 3) | Yes | settled |
| 7 | Export format (zip, `user.json`, `listens/<year>/<month>.jsonl`) | Verified in LB docs and source | settled |
| 8 | Import limits: upload ≤ 1 GiB, uncompressed ≤ 4 GiB, ≤ 10k entries, line ≤ 1 MiB | As listed | settled |
| 9 | Internet-facing behind a TLS reverse proxy | Yes | settled |
| 10 | Backup contents: no sessions, no image cache, no admin credential | Yes | settled |
| 11 | Credit defaults (ADR-0008); album title from release-group name over raw release name | Credit defaults as listed, both artist lists stored. Release key from the submitted `release_name`, not the release-group name (LB mapping can be wrong); release-group name and MBID are attributes and suggestion signals (ADR-0009) | settled |
| 12 | Cover art in iteration 2, placeholders before | Yes | settled |
| 13 | English only, no i18n | Yes | settled |
| 14 | Repo `cassetta`, module `github.com/tilnp/cassetta`, env prefix `CASSETTA_`, `/data/cassetta.db` | Yes | settled |
| 15 | Pre-apply snapshots: keep 5 | Yes | settled |
| 16 | GitHub repo private under `tilnp`; the owner merges | Yes | settled |
| 17 | PR size: one per milestone | Yes, opened when the milestone is complete; a draft `WIP:` PR when blocked | settled |
