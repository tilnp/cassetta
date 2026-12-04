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
| Entity editing: rename, merge, hide, exclude, split off, set album artist; staged tray | P1 | 2 | M11 | todo | |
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
- [ ] Spike 2: field coverage in a real ListenBrainz export → ADR-0006, 0009, 0010 (**waiting for an export**)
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

### Handoff (M0, 2026-12-04)

- **Done:** repo and tooling, `make check`, git hooks, web scaffold, README, architecture, planned schema, API error
  model, ADRs 0001–0028, CLAUDE.md, this file. Spikes 1 (benchmark) and 3 (FTS5) ran; results are in ADR-0013 and
  ADR-0027.
- **PR:** https://github.com/tilnp/cassetta/pull/1 (waiting for the owner's review).
- **Changed from the plan:** Go 1.27 (not 1.25); plain `.githooks/` instead of lefthook (it didn't build with the
  other pinned tools); ESLint 9 (plugins don't support 10 yet).
- **Open:** question B (an export for spike 2): M2's first slice checks for it and stops if it's missing. Question A
  (ADR-0013) was settled on 2026-12-04. See [Open questions](#open-questions).
- **Next:** after PR #1 is merged, M1 (walking skeleton) in a new session opened in this repository, starting with
  the toolchain bump (GO-2026-6859).

## M1 Walking skeleton

- [ ] Go toolchain ≥ 1.27.4 (`toolchain` line in `go.mod`): GO-2026-6859, an HTTP/1 server crash via a
      `MaxBytesReader` race in `net/http`, fixed in go1.27.4; `govulncheck` will flag it once the server exists
- [ ] Config: env → typed `Config`, fail fast naming the variable; `*_FILE` variants; tests per variable and error
- [ ] `cassetta serve`: HTTP server with timeouts and graceful shutdown
- [ ] Request-id middleware + JSON `slog` logger (request id, route, status, duration; no PII)
- [ ] problem+json writer; error mapping in one place (ADR-0025)
- [ ] Recover middleware: a panic → generic 500 with `requestId`, detail only in the captured log
- [ ] Forced internal error → generic 500; log line has the error chain
- [ ] Security headers + CSP on every response (table test over all routes, incl. 404 and errors)
- [ ] OpenAPI: `/livez`, `/readyz`; `oapi-codegen` strict server; `make check` fails when generated code is stale
- [ ] Request validation (`kin-openapi`) → 400 lists fields and rules, never values; response validation in tests
- [ ] SQLite open: DSN pragmas, single writer, read pool; test `foreign_keys = 1` on every pooled connection
- [ ] goose runner with embedded migrations; version check helper (tested with a test-only migrations FS)
- [ ] `/livez` 200; `/readyz` 200 / 503 (DB down, migrations behind); ListenBrainz never consulted
- [ ] `cassetta healthcheck` (exit 0/1)
- [ ] Architecture test: layer boundaries (`go list -deps`)
- [ ] SPA serving: embedded `web/dist`, bootstrap JSON in `<script type="application/json">`, cache headers,
      unknown `/api/…` → problem 404
- [ ] Dockerfile: web stage, Go stage (static), distroless non-root runtime, `/data`, HEALTHCHECK; `docker build`
- [ ] Playwright + axe setup, smoke test against the built binary
- [ ] README (run, configure), architecture.md, TODO

## M2 Domain core (pure)

- [ ] Check that a ListenBrainz export exists in `local/` and run `local/spikes/exportscan`; if missing, stop and
      ask the owner. Record the counts as amendments to ADR-0006/0009/0010
- [ ] `keys.Fold`: NFC, lowercase, trim, collapse whitespace; golden table; property: idempotent
- [ ] Track title key: strip remaster tags
- [ ] Track title key: strip feat. parts and return the parsed names (never "with")
- [ ] Release title key: strip edition labels
- [ ] Fallback when stripping leaves nothing; `keys.Version = 1`; golden table file pins version 1
- [ ] `search.Fold` (diacritics removed), for search only
- [ ] Lint test: no `strings.ToLower` / `norm.*` outside `domain/keys` and `domain/search`
- [ ] `credits.Split`: separators (case-insensitive, trimmed, empties dropped, deduped)
- [ ] Never-split list, also inside longer strings
- [ ] Source precedence: override > MusicBrainz list > `artist_names` > separators
- [ ] Title feats appended after artist-field artists, deduped; property: never empty
- [ ] `resolve.Listen`: credit identity, primary artist, track key scope, release key with album artist
- [ ] Album artist order: submitted release artist > primary artist; "Various Artists" → compilation
- [ ] Property: resolution doesn't depend on input order
- [ ] `time.LocalTS`: DST spring/fall, New Year, ISO week 53, +5:45 zone

## M3 Persistence + ingest

- [ ] Migration `0001` (iteration-1 tables incl. the covering per-entity indexes, [schema.md](schema.md)); FK pragma test
- [ ] Partial unique indexes refuse a second current account and a second draft
- [ ] RESTRICT FKs refuse a dangling delete
- [ ] Insert listen + dedupe on `(account_id, listened_at, recording_msid)`; API and export copies dedupe
- [ ] Rejections counted: missing msid, fractional `listened_at`
- [ ] Credit upsert (identity, `credit_artists`, primary artist, display name)
- [ ] Artist keys: find or create
- [ ] Release keys (album artist, compilation) and track keys
- [ ] Display names: most-played spelling unless locked
- [ ] `local_ts` on insert; timezone change rebuilds it in one transaction and bumps the generation
- [ ] `RecomputeExcluded`; bit 2 matches visibility
- [ ] `IngestBatch`: re-ingest is a no-op; every listen has a track and a credit; keys unique
- [ ] `cassetta check` runs the invariants ([schema.md](schema.md#invariants-cassetta-check-from-m3))
- [ ] Ingest throughput at 1M listens with the covering per-entity indexes (ADR-0013); `ANALYZE` / `PRAGMA optimize` hooks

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
- [ ] Magic-byte type check
- [ ] Zip walker: entry cap, name validation, only expected entries, nothing extracted
- [ ] Bounded reader: uncompressed bytes counted while reading (per entry and total)
- [ ] JSONL reader: max line length, strict decode, bad-line count and cap
- [ ] `user.json` username vs. the account: mismatch needs confirmation
- [ ] Import job: progress, batches through `IngestBatch`, final report; `ANALYZE` afterwards
- [ ] Fuzz tests: zip walker, JSONL reader
- [ ] Malicious fixtures: zip bomb, nested zip, `../` and absolute names, huge line, wrong magic, oversize upload,
      truncated archive
- [ ] Bounded memory with a large synthetic export; re-import is idempotent

## M6 Sync

- [ ] Fake ListenBrainz server for tests
- [ ] `lbclient`: fetch a page by `max_ts`; timeouts; never `min_ts` + `max_ts` together
- [ ] Same-second listens across page boundaries
- [ ] 429 with `X-RateLimit-Reset-In`; bounded retries with backoff
- [ ] `listen-count`
- [ ] Incremental sync with a 7-day lookback (late listens caught; re-mapped listens keep their ids)
- [ ] Full / range sync through `staging_listens` + atomic swap; a failed sync leaves live data identical
- [ ] Vanished-listens guard
- [ ] Reconciliation with `listen-count`; duplicates or collapsed listens are reported
- [ ] Scheduler in the configured timezone; manual trigger (rate-limited); one sync at a time; `sync_runs` status

## M7 Stats API

- [ ] Timeframe → `local_ts` range: presets, calendar anchors (ISO weeks), custom, all time; DST
- [ ] Guest timeframe visibility enforced in the service
- [ ] Top artists (per credit first), `RANK() OVER`, total, `limit ≤ 500`, `offset`; hidden entities filtered
- [ ] Top tracks, top releases
- [ ] Heatmap (days)
- [ ] Totals and streaks
- [ ] Result cache keyed by `db_generation`
- [ ] Warm the all-time totals after every ingest (import) and sync (Apply joins in M11); test: a read right after
      ingest is a cache hit
- [ ] `tools/synth` + benchmarks at 1M listens with the ADR-0013 budgets (`make bench`): top lists and heatmap
      p95 ≤ 250 ms, cold totals p95 ≤ 1 s

## M8 Frontend, iteration 1

- [ ] App shell, theme tokens, generated API client, TanStack Query setup
- [ ] View-state components (idle, loading, success, empty, error, not-found, unauthorized, offline)
- [ ] Login; first-run setup wizard
- [ ] Admin settings: LB user, sync (status, trigger), timezone, guest timeframes; export import with progress
- [ ] Homepage: heatmap, stats, top lists with "show more" / pagination, timeframe picker
- [ ] Component tests for every view state
- [ ] Playwright: setup → import → homepage; guest vs admin; sync trigger; error / empty / not-found pages;
      keyboard navigation; axe; reduced motion
- [ ] Skeleton geometry: each skeleton's bounding boxes equal the loaded layout's, incl. the timeframe picker with
      its real number of buttons
- [ ] Iteration-1 wrap-up: README and docs pass, `docker build`, run with an empty `/data`

## Iterations 2 and 3

Sliced when they start. Order: M9 backup export/import, then the LB user change; M10 Rewind; M11 changes engine,
editing UI and `cassetta rebuild` (Apply re-warms the all-time totals; slices op by op, each op's constraint collisions first, then the random-merge
property test); M12 cover art; then themes, keyboard shortcuts, search with the guest toggle, merge suggestions.

## Open questions

Defaults are assumed until the owner says otherwise.

| # | Question | Default / answer | Status |
|---|---|---|---|
| A | ADR-0013 amendment: covering entity indexes, keep modernc, no rollup? | Accepted; totals warmed in the cache, cold ≤ 1 s | settled |
| B | A real ListenBrainz export in `local/` for spike 2 (msid coverage, release artist, title tags) | — | **waiting for the export** |
| 1 | Editing and search still in scope (iterations 2 and 3)? | Yes | assumed |
| 2 | "Keep" on user change: stats show only the current account; one shared catalog | Yes | settled |
| 3 | Admin password only as an env argon2id hash, no web setup | Yes | assumed |
| 4 | One admin-set IANA zone for everyone (default from env); ISO weeks (Monday) | Yes | assumed |
| 5 | Timeframes: last 7/30/365 days; any day/week/month/year; custom range; all time; each toggled for guests | As listed | assumed |
| 6 | Rewind periods: year and month (custom range in iteration 3) | Yes | assumed |
| 7 | Export format (zip, `user.json`, `listens/<year>/<month>.jsonl`) | Verified in LB docs and source | settled |
| 8 | Import limits: upload ≤ 1 GiB, uncompressed ≤ 4 GiB, ≤ 10k entries, line ≤ 1 MiB | As listed | assumed |
| 9 | Internet-facing behind a TLS reverse proxy | Yes | assumed |
| 10 | Backup contents: no sessions, no image cache, no admin credential | Yes | assumed |
| 11 | Credit defaults (ADR-0008); album title from release-group name over raw release name | As listed | assumed |
| 12 | Cover art in iteration 2, placeholders before | Yes | assumed |
| 13 | English only, no i18n | Yes | assumed |
| 14 | Repo `cassetta`, module `github.com/tilnp/cassetta`, env prefix `CASSETTA_`, `/data/cassetta.db` | Yes | settled |
| 15 | Pre-apply snapshots: keep 5 | Yes | assumed |
| 16 | GitHub repo private under `tilnp`; the owner merges | Yes | settled |
| 17 | PR size: one per milestone | Yes | assumed |
