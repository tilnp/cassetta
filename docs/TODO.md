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
| I1R | Iteration 1 review: full-area bug review and security review (findings only) | 1 | review complete, fix phase planned | |
| I1F | Iteration 1 fix phase: 10 fix PRs (planned under "Iteration 1 review") | 1 | PRs 1 to 9 merged, 10 in review | #15, #16, #17, #18, #19, #20, #21, #22, #24, #25 |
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
| First-run setup: admin login, LB username in the UI | P0 | 1 | M4, M8 | in progress (API done in M4, UI in M8) | #5 (API) |
| ListenBrainz export import (secure) | P0 | 1 | M5, M8 | in progress (API done in M5, UI in M8) | #6 (API) |
| Periodic sync + manual trigger + status | P0 | 1 | M6, M8 | in progress (API in M6, UI in M8) | |
| Entity model, credit splitting, match keys | P0 | 1 | M2, M3 | in progress | |
| Homepage: heatmap, all-time stats, top tracks/artists/albums (expandable, paginated) | P0 | 1 | M7, M8 | in progress (API in M7, UI in M8) | #8 (API) |
| Timeframes + admin control of guest-visible timeframes | P0 | 1 | M4, M7, M8 | in progress (setting and enforcement done in M4, timeframes in the stats API in M7) | #5 (M4 part), #8 (M7 part) |
| Guest read-only access, enforced server-side | P0 | 1 | M4, M7 | done (the gate and roles in M4, the stats operations in M7) | #5, #8 |
| Health checks (`/livez`, `/readyz`, `cassetta healthcheck`) | P0 | 1 | M1 | done | #2 |
| Accessibility baseline, view-state model, exact skeletons | P0 | 1 | M8 | todo | |
| Docker image | P0 | 1 | M1, M8 | in progress (M1 part done) | |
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

## M0 Foundations (done, PR #1 merged 2026-12-04)

- [x] Spike 1: 1M-listen benchmark on modernc (prototype schema, synthetic data) → ADR-0013
- [x] Spike 1b: modernc vs mattn, and covering entity indexes (all-time and ranged) → ADR-0013
- [x] Spike 2: field coverage in a real ListenBrainz export → ADR-0006, 0009, 0010, 0018: **moved** to M2's first
  slice and run there (2026-12-05); results in the ADRs' amendments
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
- [x] Second review fixes: only sync updates LB mapping columns; one global job lock; `e2e` build for the fake
      servers; track release rule merges; orphan cleanup; `db_generation` in the DB; credit lists split and
      canonical; MBID column sources checked against the real export; slices given tests and done criteria

### Handoff (M0, 2026-12-04)

- **Done:** repo and tooling, `make check`, git hooks, web scaffold, README, architecture, planned schema, API error
  model, ADRs 0001–0028, CLAUDE.md, this file. Spikes 1 (benchmark) and 3 (FTS5) ran; results are in ADR-0013 and
  ADR-0027.
- **PR:** https://github.com/tilnp/cassetta/pull/1 (merged 2026-12-04).
- **Changed from the plan:** Go 1.27 (not 1.25); plain `.githooks/` instead of lefthook (it didn't build with the
  other pinned tools); ESLint 9 (plugins don't support 10 yet).
- **Open:** none. The export for spike 2 is in `local/`; M2's first slice scans it. All open questions were settled
  on 2026-12-04 (the owner accepted the plan defaults). See [Open questions](#open-questions).
- **Next:** after PR #1 is merged, M1 (walking skeleton) in a new session opened in this repository, starting with
  the architecture test, then the toolchain bump (GO-2026-6859).

## M1 Walking skeleton (done, PR #2 merged 2026-12-05)

Each slice updates README, architecture.md and this file in the same commit (ADR-0026); there is no separate docs
slice. Re-checked against the ADRs on 2026-12-05 (see the notes at the end of this section).

- [x] Architecture test (ADR-0002), before any feature code: the layer rules run over a package → imports map built
      from `go list -json` (`api` → `services` → `persistence` interfaces ← `persistence/sqlite`; only `cmd/…`
      imports `persistence/sqlite`; `domain` imports no module package outside `internal/domain`). Done when a
      test-only fixture map breaking each rule makes the check report it, and the real module passes
- [x] Go toolchain ≥ 1.27.4 (`toolchain` line in `go.mod`) for GO-2026-6859 (an HTTP/1 server crash via a
      `MaxBytesReader` race in `net/http`). Done when `govulncheck` reports no standard-library finding with
      `net/http` in use
- [x] Config (ADR-0024): env → typed `Config` for `CASSETTA_DATA_DIR`, `_LISTEN_ADDR`, `_TIMEZONE` (IANA, tzdata
      embedded), `_TRUSTED_PROXIES` (CIDRs), `_SECURE_COOKIES`, `_LOG_LEVEL`; `CASSETTA_ADMIN_PASSWORD_HASH` joins in
      M4. Fail fast naming the variable (never its value); `*_FILE` variants (both set → error). Tests per variable
      and error; a test fails when a variable `Config` reads is missing from `.env.example` or the README table
- [x] `cassetta serve`. Test: the `http.Server` has read-header, read, write and idle timeouts; on SIGTERM an
      in-flight request completes and `serve` returns exit code 0 within the shutdown timeout
- [x] Request id: generated per request (an incoming header is ignored), sent as `X-Request-Id`. Test: present on
      every response, incl. 404 and 400 (a panic's 500 is asserted in the recover slice)
- [x] JSON `slog` request log: one line per request with request id, method, route pattern, status, duration. Test:
      the line never contains the query string, body, cookies or a username
- [x] problem+json writer; typed errors (`internal/domain/errs`) mapped in one place; the fixed 5xx set, 500 and
      503 (ADR-0025). Test: each typed error → its status and generic body; an unknown error → 500
- [x] Recover middleware: a panic → generic 500 with `requestId`; test: detail (panic value, stack) only in the
      captured log
- [x] Forced internal error → generic 500; test: the log line has the error chain, the body doesn't
- [x] Security headers + CSP on every response, HSTS when secure cookies are on (ADR-0020). Table test over all
      routes (`allRoutes`, extended by every later route slice), incl. 404, 405, errors and panics
- [x] OpenAPI: `/livez` and `/readyz` in the spec (health body, ADR-0021); `oapi-codegen` (pinned in `tools/go.mod`)
      generates the strict `net/http` server into `internal/api/gen`, routed on the standard `ServeMux`. Test: both
      answer through the generated server (health service stubbed); a wrong method → 405 problem with `Allow`
- [x] Generated code freshness: a Go test regenerates the server from the spec and fails when the committed file
      differs, so `make check` fails when it is stale. Test: a hand-edited copy of the generated file is reported
- [x] Request validation (`kin-openapi`, routed by a `ServeMux` built from the spec) → 400 lists fields and rules,
      never values. Tests with a test-only spec: a bad parameter and a bad body each give their path and rule, the
      submitted value appears nowhere in the body. Response validation helper for API tests
- [x] Strict JSON request bodies (ADR-0020): a middleware caps the body (over the cap → 413) and rejects invalid
      JSON or trailing data (400); unknown fields → 400 because every request-body object schema sets
      `additionalProperties: false`, which a spec lint test enforces. Tests per case, the lint test with a fixture
      spec that breaks the rule
- [x] SQLite open with DSN pragmas (`internal/persistence/sqlite`). Test: `foreign_keys = 1`, `journal_mode = wal` and
      `busy_timeout` on every pooled connection
- [x] Single writer. Test: 50 concurrent write transactions all commit; none gets `SQLITE_BUSY`
- [x] Read pool. Test: a read completes while a write transaction is open (WAL)
- [x] goose runner with embedded migrations (none until M3's `0001`); version check helper. Tests with a test-only
      migrations FS: up, "behind" and "ahead" detected, an empty FS is current at version 0
- [x] `/livez` 200; `/readyz` 200 / 503 (DB down, migrations behind), both with the health body, not problem+json
      (ADR-0021); `lastSync` is `null` until M6. `serve` opens the DB and migrates up at startup. Test per case; a
      test asserts no outbound request is made
- [x] `cassetta healthcheck`. Test: exit 0 against a ready server, 1 against a 503 and against no server
- [x] SPA: `web/dist` embedded through a Go package in `web/` (the Go make targets build the bundle first); unknown
      non-API `GET` paths serve the shell, a missing `/assets/…` file is a 404. Test: a deep link returns the shell
- [x] SPA: bootstrap JSON in `<script type="application/json">` via `html/template`. Test: a value containing
      `</script>` can't break out
- [x] SPA: cache headers (hashed assets immutable, the shell `no-cache`). Test per asset kind
- [x] Unknown `/api/…` → problem 404, never the SPA shell. Test per method
- [x] Playwright + axe in `e2e/` (own `package.json`); `make e2e` builds the binary with `-tags e2e` (ADR-0020) and
      runs a smoke test against it (shell renders, no axe violations, `/readyz` ok); `make e2e` is wired into
      `make check`. Done when `make check` fails if the smoke test fails
- [x] Dockerfile: web stage, Go stage (static), distroless non-root runtime, `/data`, HEALTHCHECK. `make docker-test`
      builds the image and asserts: the image user is not root/0; the binary is static (`CGO_ENABLED=0` in
      `go version -m`); a HEALTHCHECK is defined and the container becomes healthy with an empty `/data`. It needs
      Docker, so it runs before every PR that touches the image rather than in `make check`

Re-check notes (2026-12-05):

- Strict JSON moved after request validation: unknown fields are rejected by the validator, so it must exist first.
  `oapi-codegen`'s strict server decodes bodies itself (not strictly), hence the middleware + spec rule.
- `CASSETTA_ADMIN_PASSWORD_HASH` is read from M4 (login), not M1: until then nothing would use it.
- The generated-code check is a Go test (it runs `oapi-codegen` from `tools/go.mod`), so `make check` covers it
  without a separate target; the same pattern serves `sqlc` (M3) and the TS client (M8).
- Server timeouts are fixed constants; M5's upload route extends its own deadlines with `http.ResponseController`.

### Review (2026-12-05)

Branch review (`/code-review`) before the PR: 9 findings (2 important, 7 nits), all verified with a failing test and
fixed, one commit each:

- [x] A panic after the response started aborts the connection (no truncated 200)
- [x] SQLite opens the path literally (no `file:` URI); `CASSETTA_DATA_DIR` rejects `%`, `?`, `#`
- [x] SPA file errors are generic problems: `http.ServeContent`, Range/preconditions ignored
- [x] A parameter's 400 path never echoes a submitted key
- [x] A problem drops the failed body's representation headers
- [x] `Retry-After` ≥ 1
- [x] The access log marks aborted requests (`aborted: true`, status actually sent)
- [x] Deleting a web source file rebuilds the bundle
- [x] SPA file system errors never log the request path
- [x] Same pattern elsewhere: the healthcheck URL escapes an IPv6 zone's `%`
- [x] Recurring patterns added to the checklist (CLAUDE.md, `bug-reviewer`): library error bodies, escaping into
      URIs/DSNs, file system errors in logs

Re-review (`bug-reviewer`, fresh contexts):

- Pass 1, area "M1 error handling, file serving, DB path, build" (recover, accesslog, problem, spa, validate,
  handler, sqlite/open, config, healthcheck, Makefile): no critical/major. 3 minor: two fixed (a deleted top-level
  web input rebuilds the bundle; a name with whitespace stops with a clear error), one dropped at confidence 20
  (a `ResponseController.Flush` before any write isn't seen as "started"; no handler does that yet).
- Pass 2, area "web bundle build rules" (Makefile, buildtest): no critical/major. 3 minor: two fixed (every name make
  treats specially stops with a clear error; inputs tracked through symlinks), one dropped at confidence 35 (other
  top-level Vite inputs such as `web/.env*` or a future `postcss`/`tailwind` config aren't prerequisites; none
  exist yet; add them to `WEB_SRC` when one is added).
- The loop ended because both passes had no critical or major finding. The last two Makefile fixes had no third
  reviewer pass; each has its own tests.

`/security-review` of the branch: no findings. `make docker-test` green.

### Handoff (M1, 2026-12-05)

- **Done:** every M1 slice; the branch review's 9 findings and the re-review's 4 fixed with regression tests;
  `/security-review` clean; `make check` and `make docker-test` green.
- **PR:** https://github.com/tilnp/cassetta/pull/2 (merged 2026-12-05).
- **Open:** none blocking. Two dropped minor findings are noted above (a `Flush` before the first write; other
  top-level Vite inputs) for when streaming endpoints or new web config files arrive.
- **Next:** the owner reviews PR #2. After it is merged, M2 (domain core) starts in a new session with the export
  scan (its first slice).

## M2 Domain core (pure) (done, PR #3 merged 2026-12-05)

Re-checked against ADR-0006/0008/0009/0010/0014/0018/0028 and schema.md on 2026-12-05. Changes from the plan:

- The export scan triggered ADR-0010's "stop and ask": four tag spellings the v1 rules missed were each above 0.1 %
  of listens, and ADR-0009 left the album artist of a multi-artist `release_artist_name` (34 % of listens) open. The
  owner decided on 2026-12-05 (recorded in the ADR amendments): the release key also strips Complete and Ultimate,
  a leading "The", a year or ordinal before the label, any trailing group whose last word is "Edition", and
  "- EP"/"- Single"; the track key strips "Bonus"/"Bonus Track" groups; the album artist is the first artist of
  the release artist string split by the credit rules. Nothing was derived yet, so this is still key version 1.
- Packages: `domain/keys` (folds, title keys, version, golden table), `domain/search` (SearchFold),
  `domain/credits` (split, precedence, canonical JSON), `domain/resolve` (one listen → keys), `domain/time`
  (LocalTS). The lint test lives in `internal/archtest`.
- `keys` matches tags case-insensitively on the NFC, trimmed, whitespace-collapsed text and lower-cases only the
  remainder, so the parsed feat. names keep their spelling for credits. It returns the raw feat. parts; `credits`
  splits them into names (never-split applies there).
- The album artist uses only the stored `release_artist_name` (a rebuild has nothing else, ADR-0028); "Various
  Artists" by MBID can only come from the primary-artist fallback (no source sends a release-artist MBID).

Slices:

- [x] Export scan (spike 2, moved from M0) on `local/listenbrainz_tilnp_1796421579.zip`: `local/spikes/exportscan`
      fixed (release MBID and the submitter's release-group MBID), extended (limits, 50 random examples per
      title-tag class, a tally of bracketed and dashed suffixes) and run. Done when the counts are recorded and each
      rule below is applied:
      - ADR-0006: missing `recording_msid` or fractional `listened_at` above 0.1 % → stop and ask; else record.
      - ADR-0009: missing `release_name` above 10 % → stop and ask; record the `release_artist_name(s)` share.
      - ADR-0010: a reviewed example the v1 rules strip wrongly, or a missed tag spelling above 0.1 % → stop and
        ask (it did; answered, see above).
      - ADR-0018: the largest line, the entry count or the uncompressed total above half its default → stop and ask.
- [x] Record the results and the owner's decisions as amendments to ADR-0006/0008/0009/0010/0018; remove their
      "pending" lines and statuses; update the ADR index and the CLAUDE.md digest; note the result on M0's spike 2
      line and on question B. Done when `make refcheck` passes and no ADR says "pending" for the scan
- [x] `keys.Fold`: NFC, lowercase, trim, collapse whitespace. Test `TestFold`: NFD and NFC "Björk" equal; "Björk" ≠
      "Bjork"; tabs, newlines and repeated spaces collapse; empty stays empty. Property `TestFoldIdempotent`
- [x] `keys.Track` remaster tags: a trailing bracketed or dashed group made only of remaster words (Remaster(ed),
      a year, Digital(ly), Version). Test `TestTrackRemaster`: "Song - Remastered 2011", "Song (2011 Remaster)",
      "Song [Remastered]", "Song - 2011 Remaster" → "song"; "Song - Radio Edit - Remastered 2026" → "song - radio
      edit"; "(Live)", "(Remix)", "(Edit)", "(Demo)", "(Acoustic)", "(… Version)", "(Re-Recorded / Remastered)" stay
- [x] `keys.Track` bonus tags: a trailing group "Bonus" or "Bonus Track". Test `TestTrackBonus`: "Song - Bonus
      Track", "Song (Bonus Track)", "Song (Bonus)" → "song"; "Song (Bonus Remix)" stays
- [x] `keys.Track` feat. parts, returned raw: bracketed "(feat. X)", "[ft. X]", "(featuring X)" anywhere; an
      unbracketed " feat. X" / " ft. X" / " featuring X" up to the end, the next " - " or bracket. Test
      `TestTrackFeat`: each form; "Waves [feat. A & B] - C Remix" → "waves - c remix" with feat part "A & B";
      "Song feat. X (Bonus)" → "song"; "(with X)" stays and returns no feat
- [x] `keys.Release` edition labels: a trailing bracketed or dashed group made of label words (Deluxe, Super,
      Expanded, Remaster(ed), Anniversary, Special, Collector's, Complete, Ultimate, Bonus, Track(s)) with an optional
      leading "The", a year, an ordinal or "N Year", and Edition/Version; or any group whose last word is "Edition";
      or "EP"/"Single". Groups are stripped from the end repeatedly. Test `TestReleaseLabels`: each label bracketed and
      dashed, with and without a year; "(The Deluxe Edition)", "(2026 Deluxe Edition)", "(10th Anniversary
      Edition)", "- The Paradise Edition", "- EP"; nested brackets "(Deluxe (Remastered))"; a non-English title with
      a label; "(Afro House Version)", "(Edition)", "(International Deluxe Version)" stay
- [x] Fallback when stripping leaves nothing ("Remastered", "(Deluxe Edition)", "(feat. X)" as whole titles: the
      unstripped fold, no feat. parts). Test `TestWholeTitleTags`
- [x] `keys.Version = 1` and the golden table `testdata/keys_v1.golden` (track key, feat. parts, release key per
      input; non-English, nested brackets, whole-title tags). Test `TestGolden`: any changed output fails; the
      file's SHA-256 is pinned per version, so regenerating v1 without bumping `keys.Version` fails too
- [x] `search.Fold`: identity fold + diacritics removed, for search only. Test `TestSearchFold`: "Björk" = "Bjork";
      "Ø" stays; property: idempotent
- [x] Lint test in `internal/archtest`: no `strings.ToLower`, `bytes.ToLower` or import of `x/text/unicode/norm` /
      `x/text/cases` outside `domain/keys` and `domain/search` (test files included). Test: a fixture tree using
      `strings.ToLower` (also under an import alias) elsewhere fails; the same call in `domain/keys` passes; the real
      module passes
- [x] `credits.Split`: separators `", "`, `"•"`, `" feat. "`, `" ft. "`, `" featuring "`, any case; trimmed, empties
      dropped, deduped by `keys.Fold` (first spelling kept). Test `TestSplitSeparators`: each separator; "A, , B";
      "A, A"; "a, A"; a string that splits to nothing stays one artist
- [x] Never-split list. Test `TestSplitNeverSplit`: "Tyler, The Creator" alone, inside "Tyler, The Creator, Frank
      Ocean", in another case, and not matched inside a longer name ("Tyler, The Creatorz")
- [x] Canonical JSON (ADR-0008): `artist_names` and `title_feats` as string arrays, `mb_artists` as objects with the
      three keys LB sends (`artist_credit_name`, `artist_mbid`, `join_phrase`, in that order; others dropped), compact,
      no HTML escaping, list order kept, `''` for absent or empty. Tests `TestCanonical*`: equal lists → equal
      strings regardless of key order or whitespace; absent → `''`; invalid JSON → error; property: re-serializing
      changes nothing
- [x] Source precedence: override (exact raw string) > MusicBrainz list > `artist_names` > separators. Test
      `TestCreditPrecedence`: each step wins when it and all lower steps are present; the MusicBrainz step carries
      the MBIDs
- [x] Title feats: the raw feat. parts split on the separators plus `" & "` (never-split applies), appended after the
      artist-field artists, deduped by fold. Test `TestTitleFeats`: "A & B" → two names; a feat. artist already in
      the artist field appears once; property: a credit is never empty
- [x] `resolve.Listen`: credit identity (raw name, canonical lists, title feats), artists with keys, primary artist,
      track key scoped to the primary artist key. Test: two scrobbles of a song with different credit strings but the
      same primary artist give one track key
- [x] `resolve.Listen` release: key from the submitted `release_name` only, scoped to the album artist key. Tests:
      changing `release_mbid`, `release_group_mbid` or the mapping doesn't change the key; no release name → no release
- [x] Album artist: the first artist of `release_artist_name` split by the credit rules (override, separators,
      never-split), else the primary artist. Tests: "A, B" → A; no release artist → the primary artist (with its
      MBID); "Various Artists" by name (any case) and as the primary artist by MBID → compilation
- [x] Property: resolution doesn't depend on input order (a shuffled batch resolves every listen the same way)
- [x] `time.LocalTS(listenedAt, *time.Location)`. Test `TestLocalTS`: the DST spring and fall days (Europe/Ljubljana,
      both sides of each change and the repeated hour), New Year in UTC+1 (UTC Dec 31 23:30 → local Jan 1),
      ISO week 53 (2026-W53 from local `local_ts`), a +5:45 zone (Asia/Kathmandu)

### Review (2026-12-05)

Branch review (`/code-review`, high) before the PR: 9 findings (4 important, 5 nits), each verified with a failing
test and fixed in its own slice:

- [x] A dashed tail is only cut at bracket depth 0 ("Song (Live - 2011) Remastered" kept whole, not "song (live")
- [x] A removed bracketed feat. part leaves a space ("Song(feat. X)Remix" → "song remix")
- [x] A blank artist or track name is rejected (owner decision 2026-12-05: reject and count, ADR-0006 amended):
      `resolve.Listen` returns `ErrBlankArtist` / `ErrBlankTrack`
- [x] A dash left before a stripped bracket tag goes too ("Song - (Remastered)" → "song")
- [x] Feat. parts come back in title order ("Song feat. A (feat. B)" → A, B)
- [x] The fold lint also forbids `unicode.ToLower/ToUpper/ToTitle`, `strings`/`bytes` `ToUpper`/`ToTitle` and their
      `Special` forms, and the `x/text/runes` and `x/text/transform` imports (`EqualFold` stays allowed: it compares
      protocol tokens and separators, it derives no key)
- [x] The fold lint reports "uses", sorted by file and line
- [x] `.gitattributes` keeps golden tables byte-exact (`-text`); `-update` starts a new version's table from the
      previous version's inputs
- [x] `words()` documents `;` as a separator (pinned by key version 1)

Re-review (`bug-reviewer`, fresh contexts), area "local time, search fold, fold lint": no critical/major; 5 minor
at confidence ≥ 50, each fixed with a failing test; 1 dropped (LocalTS overflow within one UTC offset of
`MaxInt64`, confidence 15: M5 bounds `listened_at` at the boundary):

- [x] Fold lint: `unicode.SpecialCase` values (`TurkishCase`, `AzeriCase`) are forbidden too
- [x] Fold lint: dot imports report only references to the package's functions (no selector names, declared names
      or composite-literal keys)
- [x] Fold lint: `x/text/secure/precis` and `x/text/width` imports are forbidden too
- [x] Fold lint: `strings.Title` / `bytes.Title` are forbidden too
- [x] Fold lint: a root with no Go files, or a tree it can't read, is an error; the module test takes the root from
      the test's directory (not `go list -m`, which lists every workspace module)

Re-review, area "credits and resolution": 1 major, fixed with a failing test; 3 minor dropped below confidence 50
(per-listen `IsCompilation`, 35: M3 needs a release-level rule, noted there; canonical JSON of invalid UTF-8, 35:
M5's decoder replaces invalid bytes; whitespace variants of a separator, 25):

- [x] `credits.Split` does bounded work: the never-split scan looks ahead only as many parts as the longest entry
      has, and not at all without entries. Test: a 100 KB artist string of `"A, "` splits within the deadline

Re-review, area "domain keys": no critical/major; 4 minor at confidence ≥ 50, each fixed with a failing test; 4
dropped below 50 ("Song - Remastered (2011)", 40; "( feat. X )" with inner padding, 45; an unclosed "(" before a
tag, 35; "(2011 - Remaster)", 35):

- [x] An unbracketed feat. part stops where a bracketed one starts ("Song feat. X (feat. Y) Z" → "song z", feats
      X, Y); inline parts are found in one pass over the original title
- [x] Key derivation is linear: the dashed tail is found scanning back from the end, bracket depth and the next
      stop are precomputed. Test: 1 MiB crafted titles (many feat. parts, many remaster tails, one huge group)
      finish within the deadline
- [x] A dash left by a stripped feat. part goes too ("Song - (feat. X)", "Song - feat. X" → "song")
- [x] The fold maps final sigma to sigma ("ΣΊΣΥΦΟΣ" = "Σίσυφος"), as case folding does (ADR-0010 amended)

Re-review pass 2 (fresh `bug-reviewer`s on the changed areas). Area "fold lint": no critical/major; 4 minor at
confidence ≥ 50, each fixed with a failing test; 3 dropped (a nested subpackage of keys/search may fold, 45: they
are part of the owning package's tree; `x/text/collate` and `x/text/search`, 35: outside ADR-0010's list, owner's
call if ever needed; SQL `lower()`/`NOCASE`, 25: M3's queries must match on keys, never on SQL folds):

- [x] Fold lint: under a dot import, `TurkishCase.ToLower` and `SpecialCase`/`CaseRanges` are reported
- [x] Fold lint: under a dot import, names the file declares itself (variables, types, parameters, range
      variables, labels) are not reported
- [x] Fold lint: `web/` (part of the module) is walked, `node_modules` skipped
- [x] Fold lint: files and directories Go ignores (`.` or `_` prefix) are skipped

Pass 2, area "credits and resolution": no critical/major; 2 minor dropped (`TitleFeats` rebuilds the never-split
set per feat. part, 40; a never-split entry with a no-break space after its comma, 15). Area "domain keys": no
critical/major; 1 minor at confidence 50 fixed; 2 dropped (Turkish "FEATURİNG", 40; case-fold variants such as
µ/μ beyond final sigma, 30: a key change, so only with a version bump):

- [x] Only a dash next to a removed feat. part goes ("- Song (feat. X)" → "- song", "Song - - Remix (feat. X)" keeps
      its dashes)

The loop ended: pass 2 had no critical or major finding in any area. The last fix (adjacent dashes) had no third
reviewer pass; it has its own regression tests. `/security-review` was not needed: the diff touches no auth, upload,
SQL, outbound HTTP or visibility code. `make docker-test` not needed: the image is unchanged.

### Owner decisions from the key report (2026-12-06)

The owner read the local key report (`local/m2-key-report.md`, generated from the export) before merging and
decided on 2026-12-06. Key version 1 is not released (nothing was derived), so the golden table is regenerated
without a version bump. Slices:

- [x] Identity fold drops Unicode format characters (category Cf: U+200B–U+200D, U+2060, U+FEFF, soft hyphen,
      bidi marks). Test `TestFoldFormatChars`; golden rows `"\u2060\u2060Butterflies"` and `"Butter\u200Bflies"`
      key as "butterflies". The golden writer escapes Cf runes and `TestGoldenHasNoRawFormatChars` fails on a raw
      one, so no source or testdata file holds an invisible character. Done: tests and `make check` green.
- [x] Track key strips the release edition labels (label groups and "… Edition", not EP/Single). Test
      `TestTrackEditionLabels`; golden row "Black Friday (pretty like the sun) (deluxe version)". Done: green.
- [x] Track key: a trailing " - X" and a "[X]" group take the round-bracket form "(X)", repeatedly from the end.
      Test `TestTrackBracketForm`, a perf case in `TestHugeTitlesAreLinear`; golden rows "Waves - Robin Schulz Radio
      Edit" and "Waves (Robin Schulz radio edit)" share a key. Done: green.
- [x] ADR-0009 records the "Together" false merge (same primary artist and title, different songs) as a known
      limitation, repaired by split-off (M11). Done: ADR text.
- [x] Measure (no code change): listens whose primary artist from the LB artist list differs from the first artist
      of the submitted name, with the top 20 by plays, in `local/m2-key-report.md`; regenerate the report. The owner
      decides afterwards. Done: report regenerated, `make check` green, pushed.

### Owner decisions on the primary artist and dashes (2026-12-06)

After section 4 of the key report the owner decided on 2026-12-06 (still key version 1; golden tables re-pinned):
the primary artist and credit order come from the submitted name (`artist_names`, else the split string); LB's
MusicBrainz list only attaches MBIDs, keeps an LB name whole when splitting, and records a disagreement; the fold
maps dash variants to "-"; `make check` rejects raw format characters. Slices:

- [x] Identity fold maps the dash variants U+2010–U+2015, U+2212, U+FE58, U+FE63, U+FF0D to "-". Test
      `TestFoldDashVariants`; golden rows "G\u2010Eazy" and "Anne\u2010Marie" (escapes; the golden writer escapes
      format characters and non-ASCII dashes through `internal/testutil/golden`). Done: green.
- [x] Resolution golden table `internal/domain/resolve/testdata/resolve.golden`, pinned by SHA-256, generated from
      the current rules: Avicii/Kygo, Cloud/Heino, The Walkers (order only), John Summit/Britney Spears, G-Eazy
      (MBIDs), Klangkarussell, GIVVEN (an LB name with a separator). Test `TestResolveGolden`. Done: green.
- [x] The MusicBrainz list is no longer an artist source: override > `artist_names` > separators; MBIDs attach to
      every credited artist (title feats and the album artist too) whose fold matches an LB entry. Tests
      `TestCreditPrecedence`, `TestMBIDsAttachByFold`; golden re-pinned. Done: green.
- [x] An LB name with separators that appears whole (as separator-delimited parts) in the split string stays one
      artist, in the credit and the album artist; only names of at most 8 parts count, so splitting stays linear.
      Tests `TestSplitKeepsLBNames`, a case in `TestSplitBoundedWork`; golden re-pinned. Done: green.
- [x] The credit records how LB's list compares (`MBMatch`: none, agrees, order differs, names differ) for future
      merge suggestions. Test `TestMBMatch`; golden re-pinned. Done: green.
- [x] `make check` fails on a raw Unicode format character (Cf) in any tracked text file, except an explicit
      allowlist (empty). Tests `TestCheckFormatChars` (fixtures) and `TestTrackedFilesHaveNoFormatChars`. Done:
      green.
- [x] ADR-0007 and ADR-0008 amended; M3 notes (persist `MBMatch`); `local/m2-key-report.md` regenerated with
      section 4 against the submitted name. Done: `make check` green, pushed.

### Owner decisions on split suggestions, quotes and hooks (2026-12-06)

Still key version 1; golden tables re-pinned. Slices:

- [x] Identity fold maps apostrophe variants ’ ‘ ʼ ′ ` to ' and quote variants “ ” „ ″ to ". Test
      `TestFoldQuoteVariants`; golden rows "Rag\u2019n\u2019Bone Man" and "Rag'n'Bone Man" (one key); the golden
      writer escapes non-ASCII quotes too. Done: green.
- [x] Never-split defaults are "Tyler, The Creator", "Earth, Wind & Fire", "Crosby, Stills, Nash & Young". Test
      `TestDefaultNeverSplit`. Done: green.
- [x] LB names no longer keep a split whole: an LB name of 2–8 parts that appears whole in a split string (artist
      field, release artist, title feats) is recorded as a never-split suggestion (`Credit.NeverSplitSuggestions`,
      `Resolved.NeverSplitSuggestions`) for the iteration-3 suggestions UI. Tests `TestSplitIgnoresLBNames`,
      `TestNeverSplitSuggestions`; resolve golden re-pinned ("Dream, Ivory" and "Klangkarussell, GIVVEN" split).
      ADR-0008. Done: green.
- [x] `cfcheck` also checks untracked files that git doesn't ignore (`git ls-files --cached --others
      --exclude-standard`). Test `TestRepoFiles` on a fixture repository. Done: green.
- [x] `.githooks/pre-push` runs `make check` and blocks the push on failure. Test `TestPrePushHook` (a stub `make`
      on PATH: failing blocks, passing allows, `check` is the target). CLAUDE.md, README, ADR-0023. Done: green.
- [x] Section 4 of `local/m2-key-report.md` regenerated (with the never-split suggestions); handoff. Done: `make
      check` green, pushed.

### Owner decision: split the submitter's list entries (2026-12-06)

- [x] Each `artist_names` entry is split by the same separator rules (never-split list respected), so a combined
      entry is several artists ("CARSTN feat. H. Kenneth" → CARSTN, H. Kenneth); entries are deduped by fold across
      the list. An entry being split is scanned for never-split suggestions like the artist field. Tests
      `TestSubmitterEntriesAreSplit`, a case in `TestNeverSplitSuggestions`; resolve golden re-pinned (01099 and
      CARSTN rows); ADR-0008; section 4 of `local/m2-key-report.md` regenerated. Done: `make check` green, pushed.

### Handoff (M2, 2026-12-05)

- **Done:** every M2 slice: the export scan and ADR amendments, `domain/keys` (key version 1 with a golden table),
  `domain/search`, `domain/credits`, `domain/resolve`, `domain/time.LocalTS`, and the fold lint. Code review and two
  re-review passes, every accepted finding fixed with a regression test; `make check` green. Sanity run on the real
  export (throwaway test): 50,000 listens resolved in 1.3 s with no rejection.
- **Owner decisions (2026-12-05):** more edition labels, "… Edition", EP/Single and bonus-track tags (ADR-0010);
  album artist = first artist of `release_artist_name` (ADR-0009); blank artist/track names rejected (ADR-0006).
  M1 was merged by the owner's instruction at the start of this session.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).
- **Open:** none blocking. For M3: `is_compilation` needs a release-level rule, and the credit upsert must dedupe
  by `artist_id` after merges (both noted on M3's slices). M5's JSONL reader must accept `N.0` timestamps (noted).
- **Next:** the owner reviews PR #3. After it is merged, M3 (persistence + ingest) in a new session.

### Handoff (M2 key report decisions, 2026-12-06)

- **Done:** the owner's decisions 1, 2 and 4 from the key report (ADR-0010 and ADR-0009 amended; golden table
  regenerated, still key version 1): the identity fold drops Cf characters; track keys strip edition labels and
  write trailing groups in the round-bracket form; the "Together" false merge is a known limitation (split-off, M11).
  Decision 3 is measured only (`local/m2-key-report.md`, section 4, not committed): the first artist of LB's
  MusicBrainz list differs from the first artist of the submitted name on 897 of 32,450 listens with a mapping
  (2.76 %; 1.79 % of all listens through the resolved primary artist); the submitter's `artist_names` on 11 of
  11,225. Most of the top 20 are hyphen variants (U+2010 in "G‐Eazy", "Anne‐Marie") or wrong mappings
  ("Cloud" → Heino, "MARA" → Curses!, "Avicii" → Kygo); 77 listens are only a different order.
- **Open question (owner):** decision 3 (primary artist source) and hyphen variants: decided on 2026-12-06, see
  the next handoff.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).

### Handoff (M2 primary artist and dashes, 2026-12-06)

- **Done:** the primary artist and credit order come from the submitted name; LB's MusicBrainz list only lends
  MBIDs by fold, keeps an LB name of 2–8 parts whole when splitting (artist field, release artist, title feats), and
  is compared into `credits.mb_match` (ADR-0007, ADR-0008, docs/schema.md); the fold maps dash variants to "-"
  (ADR-0010); a pinned resolution golden table (`internal/domain/resolve/testdata/resolve.golden`); `make cfcheck`
  (part of `make check`) rejects raw format characters in tracked files. Still key version 1, golden tables
  re-pinned. `make check` green, pushed.
- **Report** (`local/m2-key-report.md`, not committed): the resolved primary differs from the first artist of the
  split `artist_name` on 10 of 50,000 listens (0.02 %): 5 from LB names kept whole ("Dream, Ivory", but also
  "Klangkarussell, GIVVEN" and "zaichkou888, VØJ, IVOXYGEN, HXPETRAIN", which LB's list carries as one name on
  some listens), 5 from a submitter's `artist_names` that differs (one combined entry: "01099, Zachi & Trettmann",
  "CARSTN feat. H. Kenneth"; a shortened name: "Toše", "Emina"; a straight apostrophe: "Rag'n'Bone Man").
  `mb_match`: none 35.1 %, agrees 57.2 %, reordered 5.0 %, disagrees 2.7 %.
- **Open questions (owner):** combined LB names and apostrophes: decided on 2026-12-06, see the next handoff.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).

### Handoff (M2 split suggestions, quotes and hooks, 2026-12-06)

- **Done:** LB names no longer keep a split whole; they are recorded as never-split suggestions
  (`Resolved.NeverSplitSuggestions`) for iteration 3; never-split defaults are three names (ADR-0008). The fold maps
  apostrophe and quote variants to ASCII, after NFC (ADR-0010; mapping before NFC broke idempotency on U+1FEF, found
  by `TestFoldIdempotent` and fixed with a regression test). `cfcheck` covers untracked, not ignored files;
  `.githooks/pre-push` runs `make check` and blocks a failing push (ADR-0023, CLAUDE.md, README). Golden tables
  re-pinned, still key version 1. `make check` green, pushed through the new hook.
- **Report** (`local/m2-key-report.md`, not committed): the resolved primary differs from the first artist of the
  split `artist_name` on 5 of 50,000 listens (0.01 %), all from a submitter's `artist_names` (a combined entry:
  "01099, Zachi & Trettmann", "CARSTN feat. H. Kenneth"; a shortened name: "Toše", "Emina"). 5 never-split
  suggestions: "Klangkarussell, GIVVEN" (3 listens), "Dream, Ivory" (2), "zaichkou888, VØJ, IVOXYGEN, HXPETRAIN" (2),
  "Vargas & Lagola" (1, from a title feat. part, which splits on " & "), "iGRES, ENXK" (1). `mb_match`: none
  35.1 %, agrees 57.3 %, reordered 5.0 %, disagrees 2.6 %.
- **Open:** none blocking.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).

### Handoff (M2 submitter list entries, 2026-12-06)

- **Done:** each `artist_names` entry is split by the separator rules (never-split respected, deduped by fold across
  the list) and scanned for never-split suggestions (ADR-0008); resolve golden re-pinned (CARSTN → CARSTN, H.
  Kenneth; 01099 → 01099, Zachi & Trettmann). `make check` green, pushed.
- **Report** (`local/m2-key-report.md`, not committed): the resolved primary differs from the first artist of the
  split `artist_name` on 2 of 50,000 listens, both submitters shortening the name ("Toše Proeski" → "Toše",
  "Emina Jahović" → "Emina"). 6 never-split suggestions (now also "CARSTN feat. H. Kenneth").
- **Open (owner):** `" & "` is not an artist separator (ADR-0008: "Simon & Garfunkel"), so "Zachi & Trettmann"
  stays one artist; an override or a separator change would split it.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).

## M3 Persistence + ingest (done, PR #4 merged 2026-12-07)

Re-checked against ADR-0002/0003/0006/0007/0008/0009/0012/0013/0014/0016/0017/0028 and schema.md on 2026-12-06.
Changes from the plan:

- **Order:** the entities come before the listen insert (a listen's `track_id` and `credit_id` are `NOT NULL`), and
  the invariant checks before the `IngestBatch` property test, which uses them.
- **Display-name ties** are broken deterministically: most plays, then the spelling heard first (lowest
  `listened_at`), then byte order. The plan's "a tie keeps the current name" depends on the ingest order, so a
  rebuild could name an entity differently (ADR-0028: incremental == rebuilt). A spelling of a track is its
  listens' `track_name`, of a release their `release_name`; an artist's spellings are its credited names, weighted
  by the plays of each credit, and, only for an artist credited nowhere (an album artist only), the first artist of
  its releases' `release_artist_name`. Names are recounted only for entities whose batch brought another spelling
  or that lost listens, so a batch costs no full scan.
- **`listened_at` bounds:** besides a fractional value, one that is absent, not a number or outside [0, 9999-12-31)
  is rejected and counted (`invalid_listened_at`): the M2 re-review left the bound to the input boundary, and `IngestBatch` is the
  boundary that import and sync share; SQLite's date functions (ADR-0014) end at year 9999. ADR-0006 amended.
- **Missing pieces added:** accounts (create, for M4's setup), settings seeded at startup (timezone from
  `CASSETTA_TIMEZONE`, `key_version`, `db_generation`, separators, never-split list), the raw listen type and its
  validation (`domain/listen`), the job lock package (`internal/joblock`), the `staging_listens` columns (schema.md).
- **Artist MBIDs** come from the credited artists (`credit_artists.mbid`), so they can be re-derived from the
  credits; the album artist's MBID only decides `is_compilation`. `entity_mbids.is_primary` stays 0 until cover art
  needs it (M12).
- Re-resolution in M3 is the sync duplicate with a changed mapping. The submitted columns decide the track and
  release keys, so a re-map changes the credit (and the MBIDs and the compilation flag), never the track or release;
  the cleanup and refresh functions still handle any change, for M6 and M11.

Slices:

- [x] Migration `00001_init.sql`: every iteration-1 table and index of [schema.md](schema.md); `staging_listens` gets
      the submitted and LB mapping columns and `UNIQUE(run_id, listened_at, recording_msid)`. Test
      `TestInitSchema`: after `Migrate` the schema holds exactly the planned tables and indexes, `foreign_key_check`
      and `integrity_check` pass, the readiness check reports current. Done: green
- [x] Constraints. Tests: `TestOneCurrentAccount` (a second current account is refused, two dormant ones are fine);
      `TestRestrictFKs` (deleting an artist, track, release or credit still referenced fails); `TestCascadeOwnedRows`
      (deleting an account removes its listens, sync runs, their staging listens and its import jobs, nothing else;
      deleting an entity removes its keys, a credit its `credit_artists`). Done: green
- [x] `sqlc` v1.31.1 pinned in `tools/go.mod`; `sqlc.yaml`, `internal/persistence/sqlite/queries/`, generated
      package `internal/persistence/sqlite/sqlcgen`; `make gen` regenerates; `make check` runs `sqlc-check` (`sqlc
      diff`). Test `TestSQLCCheckFailsWhenStale` (a temp copy: unchanged → passes; a changed query → fails). Done:
      green
- [x] Settings store: `Setting`/`SetSetting` (JSON values), `SeedSettings` (insert-if-absent: timezone from
      `CASSETTA_TIMEZONE`, `key_version` = `keys.Version`, `db_generation` 0, separators, never-split list), called
      by `serve` at startup. Tests: a second seed keeps the admin's value; a missing key → `errs.ErrNotFound`;
      invalid JSON refused. Done: green
- [x] `db_generation` (ADR-0013): `Store.Write(ctx, fn)` runs one write transaction; `tx.StatsChanged()` makes the
      commit bump the generation once. Tests: two marks bump once; `SetSetting("theme", …)` doesn't bump; a
      rolled-back write doesn't; another connection reads the new value. (Session writes join in M4, with the same
      test.) Done: green
- [x] Global job lock (ADR-0017), `internal/joblock`: exclusive non-blocking `flock` on `<data dir>/cassetta.lock`,
      `errs.ErrBusy` when taken. Race test (`-race`): 32 goroutines and a helper process try at once, exactly one
      holds it; after the holder process is killed the lock is free. Done: green
- [x] Accounts: `CreateAccount(username, current)`, `CurrentAccount`. Tests: a duplicate username →
      `errs.ErrConflict`; no current account → `errs.ErrNotFound`. Done: green
- [x] `domain/listen`: `Raw` (submitted and LB mapping columns), `Origin` (`api`, `export`), `Validate` → the
      integral `listened_at` or a rejection reason (`missing_msid`, `fractional_listened_at`,
      `invalid_listened_at`, `blank_artist_name`, `blank_track_name`). Tests `TestValidateListenedAt` (`N`, `N.0`,
      `N.5`, `1.6e9`, `-1`, year 10000, an empty number, a huge exponent), `TestValidateIdentity` (blank and
      whitespace names), `FuzzListenedAt` (a `big.Rat` oracle). ADR-0006 amended. Done: green
- [x] Artists by key (`artist_keys`): find or create. Tests: two spellings of one fold → one artist named by the
      first; a key that points at another artist (as after a merge) resolves to it. Done: green
- [x] Credits by identity (ADR-0008): find or create with `credit_artists` (positions from 0, MBIDs), primary artist,
      display name, `mb_match`. Two folds mapping to one artist (after a merge) keep one row, positions renumbered.
      Tests: the same lists parsed from two JSON spellings reuse one credit; the merged pair; `mb_match` stored.
      Done: green
- [x] Tracks and releases by (scope artist, key) (ADR-0009): find or create; a release's `artist_id` is its album
      artist; `is_compilation` set when a listen resolves its album artist to Various Artists. Tests: a song on two
      releases is one track; no release name → no release; Various Artists by name and by MBID. Done: green
- [x] `entity_mbids` at ingest (insert-if-absent): artist from the credited artists' MBIDs, recording from
      `recording_mbid`, release group from `release_group_mbid`. Tests: no MBID → no row; re-ingest adds none. Done:
      green
- [x] `IngestBatch(account, origin, listens)` in `services/ingest`, one write transaction: validate, resolve, find or
      create entities, insert with `local_ts` = `LocalTS(listened_at, settings timezone)`; result: inserted,
      updated, duplicates, rejected per reason (logged as counts only). Tests: a listen is stored with its columns;
      `local_ts` matches; each rejection reason counted, nothing written for it; the API and export copies of a
      listen dedupe on `(account_id, listened_at, recording_msid)`; another account's copy is a second listen;
      stats-changing batches bump `db_generation` once, a no-op batch not at all; a stored `key_version` other than
      `keys.Version` refuses the batch (`ErrKeyVersion`, ADR-0028). Done: green
- [x] Origin rules (ADR-0006, ADR-0017). Tests: an import duplicate whose mapping differs changes nothing (the stored
      row is byte-identical); a sync duplicate with a changed mapping updates the mapping columns and re-resolves
      (new credit, MBIDs); an identical sync copy is a no-op; the submitted columns never change. Done: green
- [x] `RecomputeExcluded(listenIDs)` (ADR-0012): bit 2 from the visibility of the listen's track, release and credit
      artists, bit 1 kept; `IngestBatch` calls it for inserted and re-resolved listens. Test: bit 2 matches
      visibility after ingest (an excluded track, release and credited artist each). Done: green
- [x] Display names (rule above), never for a locked name. Tests: 3 vs 2 plays → the 3; a tie → the spelling heard
      first, in either ingest order; a locked name never changes; an album-artist-only artist; a recount after the
      winning spelling's listens are gone gives the name back. Done: green. Re-resolution moves no spelling: MB data
      never keys an entity, so a re-mapped listen keeps its artists, track and release. Whatever deletes listens
      later (full-sync swap, account delete) recounts the names of their entities with `refreshNames`.
- [x] `is_compilation` is release-level (M2 re-review): set while any listen of the release resolves its album artist
      to Various Artists; recomputed for releases whose listens were re-resolved. Tests: either ingest order; a
      re-map that drops the MBID clears it unless another listen keeps it; a broken stored list fails the batch.
      Done: green. Whatever deletes listens later recomputes it for their releases too.
- [x] Orphan cleanup (ADR-0016, ADR-0017), one function scoped to candidate entities, plus the MBID refresh of the
      touched entities; `IngestBatch` runs both after re-resolution. Tests: an entity still used by any account's
      listen stays; an orphaned track, release, credit or artist is removed with its keys and MBIDs; an artist that
      only scopes a key stays; an MBID no listen carries any more is removed. Done: green (`Tx.CleanUp(touched)`)
- [x] `AfterBulkWrite(kind)` (ADR-0003): `ANALYZE` for import, full/range-sync swap, restore, rebuild and timezone
      rebuild; `PRAGMA optimize` for incremental sync and Apply. Test: per kind, the right statement runs once; an
      unknown kind is an error. Done: green
- [x] Timezone rebuild (ADR-0014) in `services/timezone`: takes the job lock, rewrites every `local_ts` with
      `LocalTS` and the `timezone` setting in one transaction with a `db_generation` bump, then
      `AfterBulkWrite(timezone)`. Tests: every `local_ts` equals `LocalTS` afterwards; with the lock held →
      `ErrBusy`, nothing changed; while it runs, a job lock attempt gets `ErrBusy`; a failure leaves the old values
      and zone; an invalid zone (`""`, `Local`, unknown, a path) → a validation error on `/timezone`; a failed
      `ANALYZE` after the commit is logged, not returned. Done: green
- [x] Invariants ([schema.md](schema.md#invariants-cassetta-check-from-m3)) in `services/check`, and `cassetta
      check` (exit 0 clean, 1 violations or the check couldn't run, 2 usage; ids only, never names). Tests: a clean
      ingested database reports nothing; one broken fixture per invariant is reported; the command refuses a
      database whose migrations aren't current and never creates one. Done: green
- [x] `IngestBatch` property test (`testing/quick`): random batches (duplicates, both origins, re-maps, shuffled
      order) leave no invariant violation; re-ingesting the stored listens changes no row (ids and `db_generation`
      included); replaying the original batches changes no catalog row (their stale sync copies re-map listens back
      and forth, so a credit can return under another id); the catalog equals one rebuilt from the stored listens in
      another order and other batches (ADR-0028, compared by natural refs). Mutations (no name recount, no cleanup)
      fail it. Done: green
- [x] `internal/synth`: seeded synthetic listens shaped like the M0 benchmark (Zipf popularity, 30 % multi-artist
      credits, releases and MBIDs). Test: the same seed gives the same output, another seed another; the shape
      (valid, strictly increasing `listened_at`, recent years denser, skewed popularity, canonical MBIDs). Done: green
- [x] Ingest throughput benchmark (`make bench`, build tag `bench`): 1M `internal/synth` listens through
      `IngestBatch` in batches of 1,000 with the covering indexes, **≥ 10,000 listens/s** (M0 measured 32.7k/s with
      the narrower indexes); below that → stop and ask (ADR-0013 amendment item 6). Done: 15,481 listens/s, recorded
      in ADR-0013 with ANALYZE, a re-map batch, orphan deletes, the timezone rebuild and `cassetta check` at 1M
- [x] Docs: architecture.md (status, packages), schema.md (it explains migration `00001`), README (`cassetta check`,
      `make bench`, `make gen`). Done: `make check` green

### Review (2026-12-06)

Branch review (`/code-review`, high) before the PR: 6 findings (2 important, 4 nits), each verified (a failing test,
or for the docs the text itself) and fixed in its own slice:

- [x] A write transaction keeps memory bounded: every call of a package-level prepared statement went through
      `tx.StmtContext`, which keeps a copy until the commit (25 MB per 100k rewritten `local_ts`). sqlc no longer
      emits prepared queries; a transaction prepares each query text once (`txStmts`). Test
      `TestRebuildLocalTSBoundedMemory`; `make bench` 16.2k listens/s. This also removes the never-closed statement
      set of the throwaway store `openDB` seeds through (finding 5)
- [x] `duration_ms` outside (0, 24 h] and `inserted_at` outside `listened_at`'s range are stored as NULL (unknown),
      so no sum of listening time overflows or goes negative (`listen.DurationMS`, `listen.InsertedAt`). Test
      `TestIngestBoundsOptionalNumbers`
- [x] A re-resolution that moves a listen to another track, release or credit (a re-map alone doesn't, but the credit
      rules can change between insert and re-map) recounts the old track's, release's and album artist's names, the
      old release's compilation flag, and the old credit's artists whose spelling the new credit doesn't carry. Test
      `TestReresolveMovedListen`
- [x] `cassetta check` reports a missing timezone setting as a broken invariant (`timezone_setting`) with the others,
      instead of failing. Test `TestRunMissingTimezoneSetting`
- [x] The ADR-0006 digest row (CLAUDE.md) names the `listened_at` bounds of its amendment

`/security-review` on the branch diff: no finding (every query is static sqlc SQL with bound parameters; the job lock
and `cassetta check` paths come from the trusted data directory; logs and `cassetta check` output carry counts,
invariant names and ids only).

Full-area review (`bug-reviewer`, fresh contexts), pass 1. Areas: A store core (migration, transactions, settings,
accounts, cleanup, check queries, bulk), B store catalog/listens/names, C ingest service (+ `listen`, settings seed),
D timezone, check service, CLI, job lock, synth, bench. Every manifest complete. No critical or major finding; 7
minor at confidence ≥ 50, each verified with a failing test and fixed in its own slice:

- [x] `listened_at`: a literal with more digits than the exponent clamp (≥ 2^20) no longer brings a huge or tiny
      value back into range (`"1" + 2^20+1 zeros + "e-2000000"` was valid 10). The exponent saturates at 2^59,
      beyond any literal's digit count. Test `TestValidateListenedAt`
- [x] A release artist or release name made only of format characters (U+200B, U+2060) is blank: the album artist
      falls back to the primary artist, no release (it created an artist and a release with key `""`).
      `resolve.Blank` (the identity fold is empty) decides it in resolution and in the album artist's spellings.
      Tests `TestAlbumArtist`, `TestNoReleaseName`, `TestAlbumArtistNamesSkipBlank`, `TestFormatOnlyReleaseFields`
- [x] A timezone setting names an IANA zone: no `""`, `localtime`, `posixrules`, `posix/…`, `right/…` or
      non-canonical paths (`Europe/./Berlin`), which resolve through the host's zoneinfo or to UTC; one check for
      the setting service, ingest, `cassetta check` and `CASSETTA_TIMEZONE` (`domain/time.LoadZone`: canonical
      parts, each an ASCII capital then `[A-Za-z0-9._+-]`, as all 598 names of Go's tz database are). Tests
      `TestLoadZone`, `TestLoadZoneAcceptsTZData`, `TestSetRefusesAnInvalidZone`, `TestIngestRefusesBadArguments`,
      `TestRunBadTimezoneSetting`, `TestMoreInvalidValues`
- [x] `cassetta check` lists a row with several broken foreign keys once (`DISTINCT`: `foreign_key_check` returns a
      row per broken key); a table without rowids (key tables, `credit_artists`) is reported with no ids instead of
      a 0 per row. Test `TestViolations`
- [x] `synth` terminates with one artist (a multi-artist credit looped forever): the credit's size is drawn once,
      at most the number of artists. Test `TestSmallCatalogs`
- [x] `cassetta check` on a database newer than the binary says so, instead of advising `serve` to migrate it
      (goose has nothing to apply there). Test `TestCheckRefusesANewerDatabase`
- [x] The read pool sees the statistics of every ANALYZE, not only the first (SQLite loads them with the schema,
      and a repeated ANALYZE doesn't change the schema cookie): `AfterBulkWrite` runs its statement in a
      transaction that also creates and drops a view, so every connection reloads the schema and its statistics.
      Test `TestAfterBulkWriteReachesTheReadPool` (a pinned reader's plan follows the writer's after a second
      ANALYZE)

Pass 1, dropped below confidence 50: `CleanUp` counts a delete of an id that doesn't exist (45: no caller reports
the counts yet; M6 and M9 will); the check and `RebuildLocalTS` cursors start after id 0 (30: ingest never writes
an id ≤ 0; M9's restore must validate ids); artist cleanup scans the unindexed `artist_id` columns per candidate
(25: a re-map leaves few candidates; M9's account delete should reconsider); `CreateArtist`/`CreateCredit`/… keep
their first row when a later insert fails and the caller commits anyway (25: every caller rolls back on error); a
credit-rules change without the rebuild ADR-0008/0028 require can leave an orphan artist (35: rules change only
with a rebuild, M11); a `listened_at` in [0, 43199] west of UTC gives a negative `local_ts` (30: noted on M7, whose
period math must floor); a non-integer value stored in an INTEGER column (no STRICT tables) is quoted by the Scan
error `cassetta check` prints (35: only a hand-edited database); a failed job-lock release after the timezone
commit is returned as an error (30).

Pass 2 (fresh `bug-reviewer`s on the changed areas): "listen validation, release resolution, ingest names" and
"store maintenance and invariant checks": no finding at confidence ≥ 50 (dropped: invalid UTF-8 in a raw artist
list resolves differently from its stored canonical form, 20: every source decodes JSON, which replaces it; the
check cursors again, 30). "Timezone names, check CLI, synth": no critical or major; 1 minor at confidence 50,
verified with a failing test, and blocked on an owner decision; 2 dropped (`serve` writes the settings seed to a
database a newer version migrated, 30: `/readyz` answers 503, no ADR says serve must refuse; `cassetta check` opens
the writer pool, so it can't run on a read-only mount, 25):

- [x] **Resolved (owner decision 2026-12-07, see below):** zone rules came from the environment. `time.LoadLocation` prefers
      `$ZONEINFO` and the host's zoneinfo (the image's Debian tzdata) over the binary's embedded copy, and nothing
      records which tzdata computed `local_ts`. After a tzdata update that changes a zone's rules (Paraguay 2025,
      Egypt 2023, Kazakhstan 2024), stored listens keep the old offset, `cassetta check` reports them, and a
      rebuild gives other values. Verified: with `ZONEINFO` naming a zip whose `Europe/Ljubljana` holds Tokyo's
      rules, `LoadZone("Europe/Ljubljana")` puts a January listen at +9 h. See open question 18. Now the regression
      test `TestLoadZoneIgnoresHostZoneinfo`

### Owner decisions on questions 18 and 19 (2026-12-07)

- **18:** zone rules come only from the Go toolchain's tzdata, never `$ZONEINFO` or the system zoneinfo. The Go
  docs (`go doc time.LoadLocation`, go1.27.4) and source confirm the order `$ZONEINFO` → the system directories
  (`/usr/share/zoneinfo/`, …; distroless `static-debian13` ships them) → `$GOROOT/lib/time/zoneinfo.zip` →
  `time/tzdata` if imported, and `time/tzdata` exposes its data to no public API: the only public loader from bytes
  is `time.LoadLocationFromTZData`. So `domain/time` embeds a byte-identical copy of the toolchain's
  `lib/time/zoneinfo.zip` and loads every zone from it. A fingerprint of the configured zone's rules is stored with
  the Go and tzdata versions; at startup a different one rebuilds `local_ts` in one transaction under the job lock
  before `/readyz` reports ready (503 meanwhile), bumps `db_generation` and runs `ANALYZE`.
- **19:** yes, excluded listens count towards display names (as implemented); recorded in ADR-0012.

Slices (each: test first, then green):

- [x] Embedded tzdata: `internal/domain/time/zoneinfo.zip` is a copy of `$(go env GOROOT)/lib/time/zoneinfo.zip`
      and `TZDataVersion` the `DATA=` of its `update.bash` (`make gen` copies both); `LoadZone` reads the zone from it
      with `time.LoadLocationFromTZData`, never `time.LoadLocation`; `time/tzdata` is no longer imported. Tests:
      `TestEmbeddedTZDataIsTheToolchains` (bytes and version equal GOROOT's; fails, not skips, without them);
      `TestLoadZone`, `TestLoadZoneAcceptsTZData` (every zone of the embedded zip) unchanged; regression test
      `TestLoadZoneIgnoresHostZoneinfo` (a helper process with `ZONEINFO` naming a zip whose `Europe/Ljubljana` holds
      Tokyo's rules: `time.LoadLocation` there gives +9 h, so the setup bites, while `LoadZone` + `LocalTS` give
      +1 h; it failed before the fix with +9 h). Generator `internal/gen/tzdata` (`make tzdata`, tests). Done: green
- [x] Lint rule (`internal/archtest`): `time.LoadLocation` and the `time/tzdata` import only in `internal/domain/time`,
      tests included; the other tests load zones with `LoadZone`. Tests: the module passes; a fixture tree reports each
      use (plain, aliased, dot import, the import). Done: green (`TestModuleLoadsZonesOnlyInDomainTime`, six tests
      switched to `LoadZone`; the bug-reviewer and CLAUDE.md checklists name it)
- [x] `domain/time.Fingerprint(loc)` → `ZoneRules{Zone, Digest, TZData, Go}`: the digest is over the offsets this
      binary gives every `listened_at` in [0, `MaxListenedAt`) (Go's own `ZoneBounds` walk, equal offsets merged),
      so a Go or tzdata update that changes no offset changes no digest; `Same` compares zone and digest. Tests:
      deterministic; Tokyo's rules under Ljubljana's name differ; a change only in the TZif footer rule (the years
      after the table) differs; a link (`Europe/Ljubljana`, `Europe/Belgrade`) has the same digest but isn't `Same`;
      versions filled. Done: green
- [x] Setting `timezone_rules` (JSON `ZoneRules`): `timezone.Set` stores it in the rebuild transaction. Tests: after
      `Set` it is `Fingerprint` of the new zone; a failed `Set` keeps the old one (`TestSetStoresTheRules`; the busy,
      failure and invalid-zone tests compare the rules too). Done: green
- [x] `timezone.EnsureRules(ctx)`: under the job lock, when `timezone_rules` is absent or not `Same` as the binary's
      for the stored zone, rebuilds every `local_ts`, stores the rules and bumps `db_generation` in one transaction,
      then `AfterBulkWrite(timezone)`; otherwise writes nothing. Tests: current rules → no write, no bump, no
      ANALYZE; stale rules (listens written with other rules) → every `local_ts` equals `LocalTS`, one bump, rules
      stored, ANALYZE once; absent → rebuild; lock held → `ErrBusy`, nothing changed; a failing write → old values
      and rules; an invalid stored zone → an error. Done: green
- [x] `health.Service.Hold()`: readiness is false (and the reason logged) while a hold is open. Tests: held → not
      ready; released (twice is harmless) → ready. Done: green (`TestHold`)
- [x] `serve`: after migrate and seed, `EnsureRules` runs in the background with the job lock, retried with a capped
      backoff until it succeeds or shutdown; `/readyz` answers 503 until then; shutdown waits for it. Tests: a data
      directory with stale rules and the job lock held → `/readyz` 503; lock released → 200 and every `local_ts`
      rebuilt; SIGTERM during the wait exits 0. Done: green (`TestServeRebuildsStaleRulesBeforeReady`,
      `TestServeStopsWhileTheRebuildWaits`, `TestEnsureRulesAtStartup*`, `TestStartupBackoff`: 1 s doubling to a
      minute). A fresh database stores its rules at the first start, so `/readyz` is 503 for those milliseconds; the
      readiness tests poll, as Playwright's `webServer` already does)
- [x] `cassetta check`: invariant `timezone_rules` (stored rules `Same` as the binary's for the stored zone). Tests:
      a fresh ingested database is clean; absent or stale rules are reported. Done: green (`TestRunTimezoneRules`:
      missing, another digest, another zone, not JSON; other releases alone are clean; `TestCheckReportsStaleRules`:
      the report says a start of `serve` repairs it; the test databases store their rules as a start does)
- [x] Docs: ADR-0014 amended (tzdata source, fingerprint, startup rebuild), ADR-0012 (question 19), the digest in
      CLAUDE.md, schema.md (`timezone_rules`, the invariant), architecture.md if it names zone loading; the review
      item above ticked; open questions 18 and 19 settled. Done: `make check` green. Also ADR-0021 (a startup job
      holds readiness), README (`make gen`/`make tzdata`, the startup rebuild, `CASSETTA_TIMEZONE`)

### Review of the question 18 change (2026-12-07)

`/code-review` (high) on `4b3bb3d..HEAD`: 5 findings, and fresh `bug-reviewer` re-review passes on the two changed
areas: A, zone loading and the fingerprint (4 minor findings); B, the startup rebuild, readiness and the check (5
minor). Every manifest is complete, with no critical or major finding.

- [x] A 27 MB build output (`./cassetta`, from `go build ./cmd/...` at the root) was committed with the startup
      rebuild (`feat(serve): rebuild local_ts …`) and pushed, then untracked; `/cassetta` is gitignored. On the
      owner's instruction the branch was rewritten without it: see "Owner decision: clean the branch history".
- [x] The first `feat(check): report zone rules …` commit was pushed red: the ingest property test failed until a
      second commit of the same name gave its fixture the zone rules. The rewrite squashed the two (now fe62e9b).
- [x] `TestEnsureRulesAtStartupStops` passed for the wrong reason (it cancelled before the wait began). It now
      cancels once the wait has begun, and fails when the wait ignores cancellation (checked with that mutation).
- [x] The rules walk missed Go's load-time cache when a footer rule starts daylight time in the previous UTC year
      (A, 55; the embedded zones have no such rule). The walk now stops at the cached span's bounds. Test: zone
      `Test/NewYear` in `TestTransitionsMatchLocalTS`, failing before the fix
- [x] The generator could pair a new zip with the old version (A, 60). It now writes both to temporary files, then
      renames them, putting the old zip back if the second rename fails. Test `TestRunWritesBothOrNeither`
- [x] An invalid stored zone was retried forever with only a warning (code review, important; B, 30). Retrying stays,
      because it heals once the zone is set without a restart, but each attempt logs an error naming the repair.
      `cassetta check` names it too, and ADR-0014 and M4's timezone slice record that the setting must be writable
      while the server isn't ready. Tests `TestEnsureRulesAtStartupInvalidZone`, `TestCheckReportsBadTimezone`
- [x] The lint rule also forbids `time.LoadLocationFromTZData` and `time.Local` outside `domain/time` (code review
      nit; A, 35). `make tzdata` is phony (A, 25)
- Dropped: an unsorted TZif transition table can make the walk skip an offset (A, 55, not reproducible through
  `LoadZone`: the tz database's tables are sorted, and Go's own lookup assumes it; now documented as the walk's
  precondition). `make tzdata` with a local Go newer than go.mod's toolchain copies that Go's tzdata (code review
  nit: the test fails loudly rather than silently, and the repository builds with go.mod's toolchain). ANALYZE
  is lost when shutdown cancels it right after a startup rebuild (B, 25: the stats stay correct, and the next bulk
  write refreshes the statistics).

`make docker-test` green (healthy on an empty `/data`).

### Owner decision: clean the branch history (2026-12-07)

The owner allowed rewriting this unmerged branch, an exception to "never rewrite pushed history", which keeps
holding for `main`. Confirmed in the same decision: `/readyz` 503 at the first start and the retry of an invalid
stored zone.

- [x] Rewrite `main..HEAD`: the build output `cassetta` removed from every commit (`git filter-branch
      --index-filter`), the commit that only untracked it dropped as empty, and the red `feat(check)` commit squashed
      into its fix (fe62e9b). Done: `git log main..HEAD --stat` names no `cassetta`, `git diff` of the old head
      154cd21 against the new head 1a3400c is empty, 57 commits (59 before), the Go suite with `-race` green at
      fe62e9b, force-pushed with `--force-with-lease` (pre-push `make check` green)
- [x] Pre-commit: a staged file over 1 MiB or with a NUL byte (binary) is rejected, naming the path and the rule; a
      deletion is never rejected, so a stray file can always be untracked. Allowlist (binary only, the size limit
      has none): `internal/domain/time/zoneinfo.zip`, the tzdata copy ADR-0014 embeds and `make tzdata` replaces.
      Test `TestPreCommitRejectsLargeOrBinaryFiles`: small text passes; exactly 1 MiB passes; 1 MiB + 1 byte, a
      NUL byte, and a name with spaces are rejected; the staged blob counts, not the working tree; the allowlisted
      zip passes, the same zip elsewhere doesn't; a renamed binary is rejected; `git rm --cached` of a committed
      binary passes, alone or with a text file. Done: green (ADR-0026, README and CLAUDE.md name the rule)
- [x] Makefile: every `go build` writes into `bin/` (`-o bin/…`); `make go-build` compiles every Go package, its
      executables into `bin/`; `/cassetta` stays in `.gitignore`. Test `TestMakefileGoBuildsWriteToBin`: every
      `go build` recipe line of the Makefile has `-o bin/`, and so has every one `make -n go-build build e2e-bin`
      prints; git ignores `cassetta` and `bin/cassetta`. Done: green (fails with `-o` or the ignore line removed;
      README and CLAUDE.md list `make go-build`)
- [x] ADR-0026 amended and the CLAUDE.md rule and digest: `main` is never rewritten; an unmerged feature branch may
      be rewritten only on the owner's explicit instruction. Done: `make check` green
- [x] Handoff below; the confirmed decisions marked in the handoff of question 18. Done: `make check` green, pushed

### Handoff (M3, 2026-12-07, branch history)

- **Done:** the owner's decision above. History rewritten: no commit holds the build output `cassetta`, the red
  `feat(check)` commit is squashed into its fix (fe62e9b), the tree is unchanged (old head 154cd21, new 1a3400c),
  force-pushed with a lease. The pre-commit hook rejects staged files over 1 MiB or binary (allowlist:
  `internal/domain/time/zoneinfo.zip`, binary only), `make go-build` compiles into `bin/`, and ADR-0026 and
  CLAUDE.md allow a feature-branch rewrite only on the owner's explicit instruction. `make check` green.
- **PR:** https://github.com/tilnp/cassetta/pull/4, ready for review (its description updated for the rewrite).
- **For the owner:** the binary allowlist isn't empty as expected: `zoneinfo.zip` is the tz database ADR-0014
  embeds, and `make tzdata` replaces it after a toolchain update, so without the entry that commit would be
  rejected. Old clones and the PR's earlier pushes still hold the old commits until GitHub and local reflogs
  expire them; `main` never received them.
- **Next:** the owner reviews and merges PR #4; M4 in a new session.

### Handoff (M3, 2026-12-07, question 18 resolved)

- **Done:** owner decisions 18 and 19. Zones load only from an embedded byte-identical copy of the Go toolchain's
  tzdata (`make tzdata`, a test against GOROOT, a lint rule). A rules fingerprint is stored in `timezone_rules`:
  a digest of the offsets this binary gives every `listened_at`, with the Go and tzdata releases. At startup a
  different fingerprint rebuilds `local_ts` under the job lock before `/readyz` is ready. `cassetta check` reports
  stale rules. The ZONEINFO reproduction is the regression test `TestLoadZoneIgnoresHostZoneinfo`. Amended:
  ADR-0014, ADR-0012 (question 19), ADR-0021; also schema.md, architecture.md, README and the digest. Reviews
  above. `make check` green.
- **PR:** https://github.com/tilnp/cassetta/pull/4, ready for review.
- **Owner decided (2026-12-07):** the branch was rewritten without the 27 MB binary; see the handoff above.
- **Decisions taken for the owner to confirm:** the fingerprint compares zone and digest only, so a release
  change that moves no offset needs no rebuild. The digest walks Go's own zone bounds over [0, 9999-12-31), so a
  Go change in how the rules are read also counts. A fresh database stores its rules at the first start: `/readyz`
  is 503 for those milliseconds (**confirmed by the owner, 2026-12-07**). Startup retries back off 1 s, doubling, up
  to a minute, and an invalid stored zone is retried too, logged as an error (**confirmed, 2026-12-07**).
  `cassetta check` treats missing rules as broken.
- **Next:** the owner reviews and merges PR #4; M4 in a new session.

### Handoff (M3, 2026-12-07)

- **Done:** every M3 slice: migration `00001` (the iteration-1 schema), settings and their seed, `db_generation`,
  the job lock, accounts, find-or-create of artists, credits, tracks and releases by key, `IngestBatch` (validate,
  dedupe, resolve, store; a sync copy with a new mapping re-resolves), the excluded bit, display names,
  compilations, orphan cleanup, statistics after bulk writes, the timezone rebuild, `cassetta check`, the ingest
  property test, `internal/synth` and `make bench` (16.2k listens/s at 1M, floor 10k). Reviews: `/code-review`
  (5 fixes), `/security-review` (no finding), full-area `bug-reviewer` pass 1 (4 areas, 7 fixes) and pass 2 (3
  changed areas, no critical or major). `make check` green.
- **PR:** https://github.com/tilnp/cassetta/pull/4 (draft, `WIP:`, blocked on open question 18; resolved, see the
  next handoff above).
- **Blocker (resolved 2026-12-07):** open question 18, which tzdata decides `local_ts` and what a change of its rules triggers. The
  verified finding is in "Review (2026-12-06)". Once the owner answers: implement it as a slice (or, for "accept
  the drift", document it in ADR-0014 and schema.md), tick the item, `make check`, mark the PR ready.
- **Open, not blocking:** question 19 (excluded listens and display names).
- **Decisions taken in M3 for the owner to confirm in review:** the deterministic display-name tie-break (most
  plays, first heard, byte order); the `invalid_listened_at` reason (ADR-0006 amendment); only canonical MBIDs
  become entity attributes, and an artist's MBIDs come from its credits; ingest refuses a database of another key
  version (`ErrKeyVersion`); `duration_ms` outside (0, 24 h] and `inserted_at` outside `listened_at`'s range are
  stored as NULL; `cassetta check` exits 0 clean, 1 broken or not runnable, 2 usage, and refuses a database of
  other migrations; a failed ANALYZE after a committed timezone rebuild is logged, not returned; an artist that
  scopes a key counts as used; a write transaction prepares each query once (no package-level prepared
  statements); the re-ingest property is stated precisely (a stale re-map may give a credit a new id); timezone
  names must be canonical (`LoadZone`); a broken foreign key in a table without rowids is reported without ids;
  `AfterBulkWrite` changes the schema and back so the read pool reloads the statistics.
- **Next:** the owner answers question 18; a session resolves it on this branch and marks the PR ready. M4 after
  the merge.

## M4 Auth, setup, settings (done, PR #5 merged 2026-12-07)

Re-checked against ADR-0002/0004/0012/0014/0015/0016/0017/0020/0021/0024/0025 and schema.md on 2026-12-07. The
parameters ADR-0015 left open are fixed in its [M4 amendment](adr/0015-auth-and-roles.md#amendment-2026-12-07-m4-details),
the timeframe kinds in ADR-0014's. Changes from the plan:

- **Order:** the password package before the command and the config that parse its hashes; the session store before
  login; the API gate (roles, CSRF) before the first endpoint; setup (the first admin-only operation) before the
  spec-generated guest test, so the test runs against a real admin operation and every later endpoint is covered as
  it lands; the binding-error slice after the sync schedule, the first body with a value the validator accepts and the
  decoder rejects (`6.0` for an integer).
- **Added:** a password change ends every session (ADR-0015 amendment); `/api/` paths outside the spec are 404 in
  the gate (fail closed); the CSRF test is generated from the spec too; the timezone change runs as a background job
  with a status, and wakes the startup rules check so readiness returns without waiting for its backoff.
- **Guest-visible timeframes** are stored and enforced in `services/period` here; the stats operations that call it
  come in M7, and so does the guest's list of usable kinds (the timeframe picker's data).

Slices:

- [x] `domain/password`: `Hash` (argon2id PHC string), `Parse` (bounds of the ADR-0015 amendment), `Verify`
      (`subtle.ConstantTimeCompare`). Tests: a hash verifies its password and refuses another; the PHC fields are
      the ADR's parameters (64 MiB, t=3, p=4, 16-byte salt, 32-byte key); two hashes of one password differ (salt);
      `Parse` refuses each malformed or out-of-bounds form with an error that never quotes it; a hash from other
      parameters within bounds verifies (an OpenSSL reference vector); a `Hash` never formats or logs its PHC string.
      Done: green
- [x] `cassetta hash-password`: the password from stdin (a terminal: twice, no echo; a pipe: the first line),
      15–1,024 characters, the PHC string on stdout. Tests: piped input → a hash that verifies; too short, too long,
      empty, or two different terminal entries → exit 1 and nothing on stdout; the password never on stdout or stderr.
      Done: green
- [x] Config: `CASSETTA_ADMIN_PASSWORD_HASH` required and parsed (`*_FILE` too). Tests: unset → an error naming the
      variable; malformed or out of bounds → an error naming the variable, never the value; a valid hash loads. The
      serve tests, the e2e config and `scripts/docker-test.sh` set one. Done: green. Only `serve` requires it
      (`config.LoadServe`): `check` and `healthcheck` need no password; `make docker-test` also checks that a
      container without it refuses to start
- [x] Session store: sqlc queries to create, find by hash, touch, delete one, delete expired, delete all. Tests:
      round-trip; delete; expired rows deleted by cutoff, live ones kept; session writes never bump `db_generation`
      (the M3 generation test's promise). Done: green
- [x] `services/auth` sessions: create (32 random bytes; only the SHA-256 stored), look up (idle 7 d, absolute 30 d),
      touch at most once a minute (a failed touch doesn't fail the lookup), logout. Tests with a fake clock: each
      expiry on both sides of its boundary; an expired session's row is deleted when presented; logout deletes the
      row; the database never holds the token; a malformed token is a guest without a query. Done: green. The
      lookup returns a role, so `domain/access` (`Guest`, `Admin`, `RoleOf`, `RequireAdmin`; no role is a guest)
      moved here from the roles slice; a failed lookup is an error with the guest role (fail closed)
- [x] Login backoff (`services/auth`): per client key, 4 free attempts, then 1 s doubling to 15 min; every attempt
      counts until it succeeds; success clears; forgotten after 24 h; at most 10,000 keys. Tests with a fake clock:
      each rule; 20 parallel attempts from one client → at most 5 checked. Done: green
- [x] Login (`services/auth`): rate limit first (no password check while waiting), then at most 2 verifications at
      once (10 s wait → 503), then a new session; the presented session is deleted. Tests: wrong password, empty,
      over-long and a malformed stored hash → the same `errs.ErrUnauthorized`; waiting → `RateLimitedError` without
      calling the verifier; success deletes the old session; the log lines hold no password, token or address.
      Done: green
- [x] A password change ends every session: `auth.Service.EnsureCredential` at startup compares the SHA-256 of the
      configured PHC string with the setting `admin_credential`. Tests: same hash → sessions kept; another hash or none
      stored → all deleted and the new fingerprint stored. Done: green
- [x] Client IP (`internal/api`): the peer, or behind a trusted proxy the rightmost untrusted `X-Forwarded-For` entry;
      rate-limit key = IPv4 address or IPv6 /64 (IPv4-mapped unmapped). Tests: `X-Forwarded-For` from an untrusted
      peer is ignored; trusted chains, several headers, malformed entries, IPv6. Done: green
- [x] Roles: the spec's top-level security (admin), health
      operations `security: []`; the API gate resolves the session cookie and refuses an admin-only operation without
      one (401) before validation; an `/api/` path outside the spec is 404 (405 for another method of a spec path),
      before its body is read. Spec lint test: every operation's security is admin, public or mixed, and the public
      and mixed ones are listed by "METHOD path" (the embedded spec rewrites operation ids). Tests against a test spec:
      admin-only without a session → 401 (an invalid body too), with one → reaches validation; mixed → both roles.
      Done: green
- [x] CSRF (ADR-0015): `X-Cassetta-CSRF: 1` and `http.CrossOriginProtection` on every mutation of a spec operation,
      before the session lookup and the body. Tests: missing header → 403, a cross-site `Origin` → 403,
      `Sec-Fetch-Site: cross-site` or `same-site` → 403, same-origin or a non-browser client with the header → passes,
      `GET` unchecked, unknown paths still 404/405. Done: green
- [x] Session endpoints (spec first): `POST /api/session` (login, public), `DELETE /api/session` (logout, mixed),
      `GET /api/session` (role, mixed); wired in `serve` with the startup credential check. A password over 1,024
      characters is the same 401 (review fix below; it was a 400). Tests: cookie attributes
      (`__Host-` name, `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/`, `Max-Age`; `cassetta_session` without
      secure cookies); every login failure → byte-identical 401 bodies apart from the request id; 429 with
      `Retry-After`; logout clears the cookie and deletes the row; an end-to-end serve test logs in and out. Done:
      green
- [x] First-run setup (spec first): `GET /api/setup` (public: complete or not), `POST /api/setup` (admin) creates the
      current account. The name is stored as submitted (`domain/account.UsernameRule`: only graphic characters, no
      white space at either end); the log never names it. Tests: a guest → 401; a second setup → 409; concurrent setups → one 201; a username that is
      empty, over 64 characters, padded with spaces or holds a control or format character → 400 naming
      `/lbUsername`. Done: green
- [x] Spec-generated tests: every admin-only operation refuses a guest (no cookie, a malformed cookie, an expired
      session; also an unknown token and an idle session) with 401 even with the CSRF header; with a valid session it is not refused; every mutation without the
      CSRF header → 403. A test spec with an operation the gate doesn't protect makes it fail. Done: green
- [x] Settings read (spec first): `GET /api/settings` (admin): LB username (null before setup) and timezone; the
      timezone's rebuild status, the guest timeframes and the sync schedule join it in the slices that add them.
      Tests: a fresh database's defaults; after setup the username; a guest → 401. Done: green
- [x] Settings: timezone (spec first): `PUT /api/settings/timezone` → 202 and the rebuild runs in the background under
      the job lock (status running → ok/failed); 409 while another job holds the lock; an invalid zone → 400. Works
      while `/readyz` is 503 (ADR-0014 amendment). Tests: a rebuild through the API; busy → 409; with an invalid
      stored zone, setting a valid one makes `/readyz` 200 without a restart (and without waiting for the backoff);
      shutdown waits for a running job. Done: green
- [x] Settings: guest-visible timeframe kinds (spec first): `PUT /api/settings/guest-timeframes`. Tests: round-trips;
      an unknown kind → 400 naming the item; a duplicate → 400; the default is all-time, year, month. Done: green
- [x] Settings: sync schedule (spec first): `PUT /api/settings/sync-schedule` with `enabled` and `intervalHours` (1,
      2, 3, 4, 6, 8, 12 or 24, aligned to local midnight by the M6 scheduler); default on, 6. Tests: round-trips; any
      other interval → 400 naming `/intervalHours`. Done: green
- [x] Generated-server binding and body-decoding errors (`ErrorHandlerFunc`, `RequestErrorHandlerFunc` in
      `internal/api/router.go`) become a 400 naming the parameter or field and the rule, and the debug log says why,
      never with the value (M1 code-review finding). Test: `{"intervalHours": 6.0}`, which the validator accepts and
      the decoder rejects → 400 `/intervalHours` `type`, the log line without `6.0`. Done: green
- [x] Guest-hidden timeframes refused server-side: `services/period.Authorize(ctx, kind)`. Tests per kind: a guest
      with the kind hidden → `errs.ErrForbidden`, shown → allowed; the admin → always allowed; an unknown kind → 400.
      Done: green
- [x] Docs: architecture (status, middleware order, packages), README (`cassetta hash-password`, `$` in `.env` and
      Compose, trusted proxies), schema.md (settings keys), `.env.example`, the feature table. Done: `make check` green

### Review (2026-12-07)

`/security-review` on the branch diff: no finding at its bar (the gate's route lookup is the dispatcher's, its
classification fails closed, CSRF runs before the session lookup, only token hashes are stored, the password check is
constant-time, logs hold no secret, all SQL is static sqlc). Below its bar: `GET /api/setup` is public by design; the
test-only hashes in the e2e config and `scripts/docker-test.sh` are of test passwords.

Full-area review (`bug-reviewer`, fresh contexts), pass 1. Areas: A auth core (`domain/password`, `domain/access`,
`services/auth`, session store, config, `hash-password`), B HTTP gate and endpoints (`internal/api` gate, client IP,
session, setup, settings, timezone, binding, validator, handler, router, the spec), C setup, settings, period,
timezone job and serve wiring. Every manifest complete. No critical or major finding. Branch review (`/code-review`,
high): 2 important, 4 nits, overlapping the reviewers'. Fix slices, each with a failing test first:

- [x] Logout logs "admin signed out" only when a session was deleted; a login's rotation of the cookie's session
      logs no sign-out (A, 60; code-review nit). Test `TestLogoutLogsOnlyAnEndedSession`
- [x] Deleting an expired session that was presented waits at most `touchTimeout` for the writer, like the touch
      (code-review important; A, 35). Test `TestAuthenticateBoundsTheExpiredDelete`
- [x] A timezone change records its outcome before it releases the job lock, so a later change's status is never
      overwritten (C, 55; code-review nit). Test `TestStatusOfALaterChangeIsKept`
- [x] No timezone change starts once shutdown has begun: `timezone.Service.Close` refuses new ones (503) and waits
      for a running one; `serve` calls it (code-review important; C, 30). Test `TestCloseRefusesNewChanges`
- [x] An over-long login password is the same 401 as a wrong one (ADR-0015 amendment): the spec's `maxLength` goes;
      the service refuses it without a verification (B, 55). Test `TestEveryFailedLoginIsTheSame401` with the real
      service
- [x] A body sent to an operation that takes none is ignored, not a 400 or 413 the operation doesn't declare (B, 60);
      the gate drops it unread. Where else: the 503 of an unwired service was undeclared on setup and settings
      operations (now declared). Spec-generated test `TestEveryAnswerIsDeclared` (every operation as the admin, every
      answer validated against the spec; a new operation with a body needs a sample one), and the guard test now
      validates its 401 and 403 answers too
- [x] A JSON body must be UTF-8 without lone surrogate escapes (RFC 8259, RFC 7493): 400 `parse`, so no string is
      silently stored with U+FFFD (C, 70). Tests `TestStrictJSONRefusesInvalidUnicode`, `TestSetupRefusesInvalidUnicode`,
      `FuzzStrictJSON` (1.2M inputs, no panic). Where else: every JSON body goes through this check; no operation
      takes a string parameter yet, so M7 has a slice for them
- [x] `CASSETTA_ADMIN_PASSWORD_HASH_FILE` unreadable (or set twice) reports that error only, not also "required"
      (code-review nit). Test `TestAdminHashFileErrorIsNotAlsoRequired`
- [x] At the 10,000-client bound the least recently seen client is dropped, as ADR-0015 says: a refused attempt
      counts as seen (A, 45: below the bar, taken because the code contradicted the ADR's text; it dropped a client
      that kept trying while it waited, which then started over). Test `TestRefusedAttemptsKeepAClientTracked`

Not fixed (below the bar, confidence < 50, or not a defect in this milestone), with the reason:

- A client that hangs up while its login waits for a verification slot is logged as an error-level 500 (B, 40;
  code-review nit). No leak and no wrong answer: how a client's hang-up is logged and counted is a choice for every
  handler (imports and sync meet it more), so it is an open question for the owner, not a one-off fix here.
- A failed `last_seen_at` touch is tried again on the next request, so while a long job holds the writer each admin
  request waits up to 1 s (A, 35). Bounded by design (1 s); the expired-session delete got the same bound above.
- At the bound, a new client's eviction scans the 10,000 tracked clients under the mutex, about 50–100 µs (A, 30):
  CPU only, no wrong answer.
- The 2-slot verification queue is global: a flood of logins from many keys (an IPv6 /48 has 65,536 /64s) can make
  the admin's own login wait over 10 s and get 503; existing sessions keep working (A, 30). This is the specified
  design, not a coding slip: an owner question (e.g. a slot reserved for clients that signed in before).
- `Login` is not atomic (rotation delete, then create): a failed create costs the admin the session they were
  replacing (A, 25). Negligible: they were signing in.
- The gate's classification would treat every operation as public if the spec's top-level `security` were removed
  (B, no confidence given): `TestSpecSecurity` fails first, so it can't ship.
- A dormant account with the same name would make setup 409 forever (C, unreachable: nothing in M4 makes an account
  dormant). The user-change work (ADR-0016) must reactivate it instead.
- `/livez` and `/readyz` declare no 500 (found while fixing the undeclared statuses): from M1, and a panic there is
  the only way to get one; left for the owner with ADR-0021's "only the health body".

Pass 2 (fresh `bug-reviewer`s on the changed areas: auth, config and timezone; the API gate and strict JSON). Every
manifest complete. Auth, config, timezone: every fix confirmed, no new defect; one minor at 30, not fixed (a client is
forgotten 24 h after its last attempt let through, not its last refused one: at most 15 minutes earlier, after a day
of quiet). API: one major and three minor:

- [x] A JSON body with a malformed Content-Type parameter (`application/json; charset`, `Application/JSON; x`)
      skipped the UTF-8, surrogate and trailing-data checks, while kin-openapi still read it as JSON (lowercased, cut
      at `;`): the lone-surrogate name was stored (major, 90). StrictJSON now checks a body as JSON by the same
      lenient reading, and one without a Content-Type too. Tests `TestStrictJSONChecksEveryJSONContentType`,
      `TestSetupRefusesInvalidUnicodeWhateverTheContentType`. Where else: no other code reads the Content-Type
- [x] The spec-generated answer test also sends every operation with a body one over the cap (413) and one of
      another media type (415), so an operation that doesn't declare them fails (minor, 70; checked by removing a
      413 from the spec). Test `TestEveryAnswerIsDeclared`
- [x] The spec's rule list names `trailingData` (more than one JSON value), which "parse" was said to cover (minor,
      55)

Not fixed: a non-spec path (the SPA, the fallback) still has its body read by StrictJSON, up to 1 MiB, so `GET /x`
with body `{` is a 400 (minor, 40): outside the spec, bounded, and no operation's answer.

Pass 3 (a fresh `bug-reviewer` on the strict-JSON change): the Content-Type fix holds (a differential test of 3M
random Content-Types against kin-openapi's reading found no gap). No critical or major finding; three minor ones,
older than this diff, in how a 400 names its rules:

- [x] Several failures on one object (`{"x":1}` to `POST /api/setup`: an unknown property and a missing one) were one
      `invalid` at the body: kin-openapi's JSON Schema validator keeps the causes only in the error's Origin. The
      collector reports them (90). Test `TestEveryFailureIsListedWithItsRule`
- [x] An unknown property is `additionalProperties` whichever validator the schema gets; kin-openapi's legacy one (a
      schema with a `$ref` inside: `GuestTimeframes`) called it `properties` (55). Test
      `TestEveryFailureIsListedWithItsRule`
- [x] The spec's rule list names `invalid`, `nonEmpty` and `ianaZone` too, and a test keeps it naming every rule the API's
      code emits (60). Test `TestSpecNamesEveryRule`


Pass 4 (a fresh `bug-reviewer` on the rule changes): no path leaks a value, the recursion ends, nothing is listed
twice. No critical or major finding; two minor:

- [x] A rule kin-openapi produces reaches a 400 only as a JSON Schema keyword or a rule the spec names: its legacy
      validator called a forbidden null `nullable` (an OpenAPI 3.0 word; the JSON Schema validator says `type`), which
      the rule-name test couldn't see (70). `schemaRule` passes keywords through, maps the legacy names, and makes
      anything else `invalid`. Tests `TestEveryFailureIsListedWithItsRule`, `TestSchemaRuleIsAlwaysNamed`
- Not fixed: a JSON Schema validator error under a `$ref` with several causes is reported as one `invalid` at the
  `$ref` (40). Unreachable with the current spec (it needs a 2020 keyword such as `const` beside an inner `$ref`).

Passes 3 and 4 found no critical or major finding, so the loop ends there (ADR-0023); the pass-4 fix (`schemaRule`)
had no further pass.

### Handoff (M4, 2026-12-07)

- **Done:** every M4 slice: argon2id hashes (`domain/password`) and `cassetta hash-password`; the required
  `CASSETTA_ADMIN_PASSWORD_HASH`; sessions (hashed tokens, idle and absolute expiry) and login (per-client backoff,
  2 verifications at once, rotation); a changed hash ends every session; client IP through trusted proxies; the API
  gate (roles from the spec's security, CSRF on every mutation, 404 outside the spec); `/api/session`, `/api/setup`,
  `/api/settings` with the timezone change in the background, guest timeframes and the sync schedule; binding errors
  named; `services/period.Authorize`; the spec-generated guard and answer tests. Reviews: `/security-review` (no
  finding), `/code-review` (6: 5 fixed, 1 open as question 22), `bug-reviewer` pass 1 (3 areas, 5 minor at ≥ 50
  fixed, 1 below the bar fixed), pass 2 (1 major and 2 minor fixed), pass 3 (3 minor fixed), pass 4 (1 minor fixed).
  `make check` and `make docker-test` green.
- **PR:** https://github.com/tilnp/cassetta/pull/5 (open, waiting for the owner's review).
- **Decisions taken in M4 for the owner to confirm in review:** everything in the ADR-0015 M4 amendment (argon2id
  64 MiB/t3/p4, 15–1,024 characters, sessions 7 d idle and 30 d absolute, the `__Host-` cookie, CSRF header plus
  `CrossOriginProtection`, backoff 5 free then 1 s doubling to 15 min per IPv4 or IPv6 /64, at most 10,000 clients,
  no lockout, 2 verifications at once, the `admin_credential` fingerprint) and in the ADR-0014 one (guests see
  all-time, year and month by default); `GET /api/setup` is public (a boolean); the timezone change's status lives
  in memory; the CSRF header isn't a spec parameter (M8's client adds it); a JSON body must be UTF-8 without lone
  surrogates; an operation without a body ignores one; every 400 rule is a JSON Schema keyword or one the spec
  names.
- **Open (owner):** questions 20 (the global verification queue), 21 (password normalization) and 22 (how a client's
  hang-up is logged) below; none blocks.
- **Next:** the owner reviews the PR. M5 after the merge; its upload operation must skip `StrictJSON` (noted in
  its first slice).

### Owner decisions on questions 20 to 22 (2026-12-07)

The owner answered the PR #5 questions and confirmed the defaults (guests see all-time, year and month; sessions 7
days idle, 30 days absolute):

- **20:** accept the shared cap of 2 verifications; ADR-0015 records it as an accepted risk, mitigated by rate
  limiting at the reverse proxy.
- **21:** normalize passwords before hashing and verifying, in the form NIST SP 800-63B names, in `cassetta
  hash-password` and at login. SP 800-63B-4 section 3.1.1.2 (the version ADR-0015 cites; 800-63-3 allowed NFKC or
  NFKD) says the verifier SHOULD apply "the normalization process for stabilized strings using the Normalization Form
  Canonical Composition (NFC)", before hashing, and counts each code point as one character. UAX #15 section 12.1:
  that process aborts on a code point with General_Category=Unassigned in the Unicode version normalizing (17.0.0 in
  the pinned `x/text`).
- **22:** a client's hang-up (its request's context canceled) is logged at info level with `aborted=true`, not as an
  error-level 500.

Slices:

- [x] ADR-0015: the shared verification queue as an accepted risk; the README tells the operator to rate-limit
      `POST /api/session` at the proxy. Done: docs
- [x] The fold lint allows `golang.org/x/text/unicode/norm` (nothing else of its list) in `internal/domain/password`
      too. Test `TestCheckFoldingReportsEachUse` (fixtures: `domain/password` may import `norm`, not `cases` or
      `strings.ToLower`; `domain/passwordx` may not import `norm`). Done: `foldImportsAllowed`; CLAUDE.md and the
      architecture name the exception
- [x] `domain/password.Normalize`: NFC under the stabilized-strings process (an unassigned code point or invalid
      UTF-8 is an error that never quotes the input); `New` and `Verify` normalize. Tests: a hash of the composed "č"
      (U+010D) verifies the decomposed one (c + U+030C) and the other way round; a password with an unassigned
      code point hashes to an error and verifies nothing; ASCII is unchanged. Done: `normalize_test.go` (also: NFC,
      not NFKC; a hash another tool made of the NFC form verifies; `Chars` counts code points of the NFC form)
- [x] `cassetta hash-password` and login check lengths in code points of the normalized password (15 to 1,024; login
      only the maximum, as a hash from another tool may be shorter) and refuse an unassigned code point (hash-password:
      exit 1 with a fixed message; login: the same 401). Tests in `hashpassword_test.go` and `login_test.go`; through
      the API, a login typed decomposed with a hash of the composed password signs in. Done: the limits are
      `password.MinChars`/`MaxChars`, and `password.MaxBytes` (16 bytes a character: a test checks every assigned
      character's decomposition) bounds the raw input, so 1,024 Hangul syllables typed as jamo fit; the spec's
      password description says NFC (`TestALoginTypedDecomposedSignsIn`)
- [x] A client's hang-up: the error writer aborts the connection (`http.ErrAbortHandler`) instead of writing a 500
      when the error is a cancellation and the request's own context was canceled; the access log line is info with
      `aborted=true`, and no error-level line is written. Tests: a canceled login waiting for a verification slot;
      a server-side cancellation with the client still there stays a 500. Done: `hangup_test.go` (a real server and
      client: info, aborted, status 0, no warn or error line), and in `services/auth` the canceled login returns the
      cancellation, not the 503 (`TestACanceledLoginWaitingForASlotReturnsTheCancellation`)
- [x] ADR-0015 (normalization), ADR-0025 (hang-ups), CLAUDE.md (the lint rule and the digest), README, the PR
      description. Done: also ADR-0010 (the lint's one exception), the ADR index, the architecture's logs and the
      spec's password description

### Handoff (M4 owner decisions, 2026-12-08)

- **Done:** questions 20 to 22 as the owner decided, each slice test first, `make check` green on every push, all on
  PR #5 (https://github.com/tilnp/cassetta/pull/5), whose description now records the decisions. The PR stays
  ready for review.
  - Q20 is an accepted risk in ADR-0015 and the README.
  - Q21: passwords in NFC, per NIST SP 800-63B-4 (which names NFC, not NFKC or NFKD), in `hash-password` and at
    login.
  - Q22: a client's hang-up is an aborted request at info level.
- **Next:** the owner reviews PR #5. M5 after the merge.
- **Open:** question 23 (identity keys and long runs of combining marks), found in the review below; the owner
  answered it on 2026-12-08 (next section). One note for the owner: an existing hash of a password with a decomposed character (typed before this
  change) no longer verifies. Re-run `cassetta hash-password` for it; an ASCII or NFC password is unaffected.

### Review of the decision commits (2026-12-08)

Scope `d9b4f6b..ee889e8`: password NFC, refusing unassigned characters, the length limits, hang-up logging, and the
lint exemption. One area. The `bug-reviewer` coverage manifest is complete: every file read, none skipped.

- **`/security-review`:** no finding at its bar. It confirmed:
  - Only canonical equivalence collapses, and Verify accepts nothing New would refuse.
  - Every refusal is the same 401, and no log line or message holds the password.
  - The abort panic skips no check and hides no failed login: the backoff counts at `Begin`.
  - The comparison is still constant time.
- **`bug-reviewer` (fresh pass):** no critical or major finding, so the loop ends after this pass.
  - Fixed, with a failing test first (f62b6c9), confidence 60: x/text's NFC follows the Stream-Safe Text Format and
    inserts U+034F after 30 non-starters in a row, so two canonically equivalent spellings hashed differently.
    `Normalize` now refuses such a password (`ErrLongMarkRun`).
    - Same pattern elsewhere: `domain/keys.Fold` (a probe confirmed it). Not fixed, because a fix changes key
      output (a key version bump and a rebuild, ADR-0010/0028): open question 23.
    - `domain/search` removes every Mn mark, U+034F included, so it isn't affected.
  - Dropped, below 50:
    - Confidence 35: after the 8 s shutdown grace, net/http's forced close is logged as a client's hang-up.
      `serve` still logs "server stopped with an error".
    - Confidence 30: a hang-up after the verification logs two warn lines about session cleanup. That is noise;
      nothing is issued.
    - Confidence 25: ADR-0015 said invalid UTF-8 gets the same 401, but the API refuses such a body with 400 first.
      The ADR wording is corrected.
  - Note fixed (c78aef4): both "over MaxBytes" test cases were under MaxBytes. They now exceed it and check that.
  - Note kept: `password.Normalize` is exported, so other packages could apply NFC unseen by the fold lint. Nothing
    does.
- **Also fixed (16fe34d):** my edits had left raw combining marks, jamo and a U+034F in string literals. A decomposed
  "č" looked like the composed one, and an editor normalizing the file would have silently weakened the tests. They
  are now `\u` escapes. A future `cfcheck` rule could refuse combining marks or non-NFC text in Go string literals
  (not done: it is a new repo-wide rule).

### Owner decisions on the review (2026-12-08)

- Refusing a password with more than 30 combining marks in a row (`ErrLongMarkRun`): confirmed.
- **Question 23:**
  - Fix `domain/keys` now, as key version 1: nothing is released and no data is deployed, so there is no version
    bump.
  - Re-pin the golden tables.
  - Canonically equivalent spellings with more than 30 marks in a row key alike. ADR-0010 explains the approach.
  - Escaped golden rows hold two such spellings with one key.
- **`cfcheck`:**
  - No raw combining mark (Mn, Me) or format character (Cf) in a Go string or rune literal anywhere in the repo;
    write `\u` escapes.
  - The allowlist may name only testdata files that need raw text, and none is expected.
  - A test shows a raw decomposed "č" in a literal is caught.

Slices:

- [x] `cfcheck` checks Go literals: `archtest.CheckGoLiterals` reports a raw Mn, Me or Cf character inside a string
      or rune literal of any repo Go file, with its position. `GoLiteralAllowlist` is empty, and a test allows only
      testdata paths in it.
      - Tests: `TestCheckGoLiterals`:
        - Reported: a raw decomposed "č" in a string literal, and a raw mark in a rune literal, a raw string, an
          enclosing mark (Me) and a Cf.
        - Not reported: a comment, an escape, a precomposed letter, a non-Go file, an allowlisted file.
      - `TestRepoGoLiteralsHaveNoRawMarks`, which `make cfcheck` runs.
      - The 5 raw marks in tests today (credits, keys ×2, resolve, search) become escapes.
      - Docs: the Makefile, CLAUDE.md, the README and ADR-0023.
      - Done: `goliterals.go` scans tokens with `go/scanner`, so a file with syntax errors is still checked. It
        reported 7 raw marks on 5 lines, all now escapes.
- [x] `golden.Escape` also escapes combining marks (Mn, Me).
      - Test `TestEscape`: a decomposed "ö" gives `o\u0308`.
      - The keys v1 table's decomposed "Björk" row is rewritten escaped and the table re-pinned. Key output is
        unchanged, and the resolve table holds no raw mark.
      - Done: one row changed in the diff, `Bjo\u0308rk`, and `goldenSHA256[1]` is re-pinned.
- [x] `domain/keys`: canonically equivalent spellings with more than 30 combining marks in a row key alike, as key
      version 1.
      - Test `TestFoldLongMarkRuns`, failing first: pairs with the marks in another order, precomposed vs
        decomposed, and a mark inside the run give the same `Fold`, `Track` and `Release` keys. Two marks of one
        class in another order (not equivalent) stay apart.
      - Escaped golden rows for two such spellings, each with one key; the table re-pinned.
      - ADR-0010 explains the approach.
      - Done: `nfc` in `fold.go`. When x/text inserted a U+034F, it normalizes the canonical decomposition instead,
        so the inserted U+034F stays, deterministically.
        - `TestFoldKeysEquivalentMarkOrdersAlike` adds seeded random runs of up to 80 marks; it fails without the
          fix.
        - The two golden rows are escaped; no other row changed. `goldenSHA256[1]` is re-pinned.
- [x] Docs: ADR-0010, the open question 23 row, the PR description and the handoff.
      - Done: also the CLAUDE.md digest (0010, 0023) and the ADR index.

### Handoff (M4 review decisions, 2026-12-08)

- **Done,** each slice test first with `make check` green on every push, all on PR #5
  (https://github.com/tilnp/cassetta/pull/5), whose description records them. The PR stays ready for review.
  - Long-mark passwords are refused (confirmed).
  - `cfcheck` refuses a raw combining mark or format character in any Go literal (7 existing ones escaped).
  - Golden tables escape combining marks.
  - Identity keys of canonically equivalent spellings with more than 30 marks in a row are now one key, still key
    version 1, with the table re-pinned.
- **Next:** the owner reviews PR #5. M5 after the merge.
- **Open:** none.

## M5 Export import (done, PR #6 merged 2026-12-08)

Slices re-checked against ADR-0003/0006/0017/0018/0020/0023/0025 and docs/schema.md at the start (2026-12-08).
Choices made inside the ADRs (the PR lists them):

- The upload is `POST /api/imports` with the zip itself as the body (`application/zip`), not multipart: nothing is
  parsed before the bytes reach the temp file.
- kin-openapi's request validation reads every body whole (`io.ReadAll`) and `StrictJSON` buffers it: the upload
  operation skips both. The validator still checks its content type (415).
- `archive/zip` allocates a record for every central-directory entry it finds before the count can be checked: the
  walker scans the central directory itself first (bounded, constant memory), so the entry cap holds before
  `archive/zip` parses anything.
- A username mismatch without confirmation is a 400 naming `confirmUsernameMismatch` (rule `usernameMismatch`), not
  a 409: the frontend shows a 409 as "busy" (M8), and the confirmation is a parameter the request lacks.
- In the request: job lock, account, rate limit, upload, magic bytes, archive structure and `user.json`. Then the job
  (202) runs a verify pass over every listen line (every limit, the malformed-line cap) before it writes anything,
  and only then ingests in batches. A malicious archive fails before any listen is written; a database failure after
  some batches leaves them, and re-importing completes the import (ADR-0006).
- Default limits (ADR-0018, open question 8): upload 1 GiB, 10,000 entries, uncompressed 1 GiB per entry and 4 GiB in
  total, line 1 MiB, `user.json` 64 KiB, 1,000 malformed lines. Rate limit: 5 uploads, then 1 per 10 minutes.

- [x] 1. `listen.ReasonMalformed` and `listen.DecodeLB`: one ListenBrainz listen object (an export line; a sync item
      in M6) → `listen.Raw`, strict through `encoding/json/v2` (exact member names; duplicate members, invalid UTF-8,
      lone surrogates and anything after the value refused; unknown members ignored). Test: a line shaped like the
      real export decodes to the expected Raw, `listened_at` kept as its literal (`1678376068.0`); each strictness
      rule → an error
- [x] 2. `DecodeLB`, `additional_info` and `mbid_mapping`: `release_artist_names` joined with ", " when
      `release_artist_name` is absent; `duration_ms`, else `duration` × 1000; a null mapping; a read member of the
      wrong type → an error. Test per field
- [x] 3. `internal/lbexport` central-directory scan: the end record (no archive comment; zip64), the directory right
      before it and tiled exactly by its records, at most 10,000 counted before `archive/zip` parses anything. Tests:
      a Go-written zip passes with `archive/zip`'s count; truncated, commented, prepended data, extra records past the
      declared directory, 10,001 entries → refused
- [x] 4. Entry names and selection: absolute, `..`, `.`, empty segments, backslash, NUL, invalid UTF-8 and duplicate
      names refused; an encrypted expected entry or one with a method other than store or deflate refused; only
      `user.json` and `listens/**.jsonl` are read. Test per rule
- [x] 5. Bounded reader: uncompressed bytes counted while reading, per entry and in total. Test: a header that lies
      (claims 4 GiB, or less than the data) is caught
- [x] 6. `user.json`: bounded, strict, `username` required. Tests: missing, wrong type, oversize
- [x] 7. JSONL line reader: maximum line length (exact boundary), CRLF, blank lines skipped, a last line without a
      newline; a longer line → an error. Tests
- [x] 8. Walk: every line of the listen entries in archive order, through the bounded reader; an entry whose data
      starts with a zip signature → a nested-archive error. Tests
- [x] 9. Fuzz tests: the walker (any bytes: no panic, the limits hold), the line reader, `DecodeLB`
- [x] 10. Migration 00002: `import_jobs.total` (the listens the verify pass counted, for progress). Test: migrate up
      from 00001; docs/schema.md
- [x] 11. Import job store: create, progress, finish, read, fail the interrupted ones. Tests
- [x] 12. Service upload: admin only, streamed to `<data dir>/tmp/import-*.zip` under the cap; magic bytes checked
      before anything is written. Tests: oversize → `ErrTooLarge` and nothing left in tmp; a renamed non-zip → 400
      `zip`, no file
- [x] 13. Job lock: an upload while any job runs → `ErrBusy` (409) before the body is read. Test
- [x] 14. Rate limit (ADR-0020): 429 + `Retry-After` past the limit. Test with a fake clock
- [x] 15. Structure and `user.json` checked in the request: an invalid archive → 400 `archive`, a zip that isn't an
      export → 400 `export`, no current account → 409; the temp file removed. Tests
- [x] 16. Username: a mismatch without confirmation → 400, nothing written, temp removed; with it the job starts; case
      is ignored. Tests
- [x] 17. Job: verify pass, then `export` batches through `IngestBatch`, progress per batch, final report (read,
      inserted, rejected per reason, duplicates = read − inserted − rejected), then `AfterBulkWrite(import)`. Test:
      re-importing the same export inserts 0 and changes no row
- [x] 18. Temp upload deleted when the job ends (success and failure) and at startup; `Close` cancels a running job
      (failed, `interrupted`); interrupted jobs are failed at startup. Test per case
- [x] 19. Malicious archives: zip bomb, overlapping-entry bomb, nested zip, `../` and absolute names, truncated
      archive. Test per fixture: the import fails cleanly, no listen is written, the temp file is gone, the lock free
- [x] 20. Malicious input: huge line, wrong magic, oversize upload, too many malformed lines. Test per fixture as above
- [x] 21. Spec first: `POST /api/imports` and `GET /api/imports/{id}` in `docs/api/openapi.yaml`; `make gen`
- [x] 22. Streamed upload in the api: skips `StrictJSON` and body validation (test: the validator reads no byte),
      content type checked (415), `MaxBytesReader` and a Content-Length precheck (413), read deadline extended per
      read, write deadline after the body. Tests
- [x] 23. Handlers and `serve` wiring (tmp dir, startup cleanup, `Close` on shutdown). Test: through the handler with
      the real service, upload → 202 → GET until `ok`
- [x] 24. `synth` export writer; bounded memory: peak Go heap ≤ 64 MiB while importing a 1M-listen synthetic export
      (`make bench`)
- [x] 25. Docs: README, architecture, ADR-0018 amendment (defaults, verify pass, central-directory scan), digest
- [x] Review: `/code-review`, `/security-review` and a fresh `bug-reviewer` pass focused on the import; a real import
      of the local export (duration, peak heap, counts, `cassetta check`)

### Review (2026-12-08)

Scope `9a723d1..e62cb58`, the whole milestone, in three areas: A, the archive reader (`lbexport`, the listen
decoder); B, the import service and the rate limit; C, the upload's HTTP side, the `serve` wiring, the job store,
`synth` and the bench. Every coverage manifest is complete: every file read, none skipped. Each fix below had a
failing test first.

- **`/security-review`:** no finding at its bar (confidence 0.8). Its notes were both denial of service by the admin:
  - a panic in the import goroutine took the server down (fixed, below);
  - the upload rate limit is global, not per client: kept, as there is one admin.
- **`/code-review`:** 6 findings.
  - Fixed: Close racing Start (40f5a11), phantom duplicates (b2a06ce) and no panic recovery (a53426c); details
    below.
  - The request-check order in this file was wrong: corrected (bd996cc).
  - Dropped: CleanUp leaves stale `running` rows while another process holds the job lock. Only `serve` takes the
    lock, so that means a second server on the same data directory, and the next start fails them.
  - The handoff was missing: written below.
- **`bug-reviewer` pass 1** (A: 4 findings, B: 4, C: 5):
  - Fixed at ≥ 50:
    - B 80: Close racing Start between counting the job and recording it, so the job was never interrupted.
      `setRunning` now cancels at once once Close has begun (40f5a11).
    - A 85: a blank line holding a CR (`" \r "`) counted as malformed. The fuzz oracles used `TrimSpace`, which also
      takes `\v` and `\f` (62c378f).
    - B 65 (major): a batch was bounded only by its count. 1,000 lines near the 1 MiB limit kept about 1 GiB live.
      Batches now also end at 8 MiB of lines (1943ff4).
    - B 65 (C 45 too): a failed import counted a batch that was never stored as duplicates (b2a06ce).
    - A 65: Walk checked its context only every 256 non-blank lines, so an entry of blank lines ran to its end
      after a cancel. A cancel during the last lines also returned success (a58328e).
    - C 60: an upload past its idle or absolute deadline was dropped without an answer. net/http cancels the
      request's context then, so it looked like a hang-up. It is now the 400 `read` (33043c5).
    - C 60: a 413 waited for net/http to drain up to 256 KiB more of the body, until the read deadline (60 s).
      MaxBytesReader reaches only net/http's own writer, not a wrapped one. Every 413 now closes the connection.
      Same pattern: the JSON bodies' cap, fixed by the same change (51c7d59).
    - A 55: overlapping entries (shared data) were accepted, and only the 4 GiB total stopped the bomb. Open now
      refuses data that overlap or run into the central directory (2949b6a).
    - A 50: a disk error reading the upload back was blamed on the archive (400, `invalid_archive`). It is now the
      server's (500, `internal`) (a59a258).
  - Fixed below 50:
    - A panic in a background job took the server down (a53426c). Same pattern: the timezone change job (e007303).
      The startup rules check is left to crash, since a bug there leaves a server that can never become ready.
    - B 35: an import a shutdown stopped, whose write failed with its own error, was recorded as `internal`, not
      `interrupted` (fd34a2a).
    - A, doc: ADR-0018 said a wrong-typed member makes a line malformed. `listened_at` is
      `invalid_listened_at` (ADR-0006) (bd996cc).
  - Dropped, below 50:
    - C 35: on SIGTERM during an import that inserted batches, the `ANALYZE` after it can outlast Docker's 10 s stop
      grace. The row then stays `running` and the upload stays until the next start's cleanup repairs both.
    - C 30: the same Close/Start window as B 80, already fixed.
  - Notes kept:
    - Lines of `{}` decode, so they are rejected as `invalid_listened_at`, not counted as malformed. About 1.4
      billion of them fit the 4 GiB per pass and would hold the job lock for hours.
    - An upload holds the lock for at most 1 hour.
- **`bug-reviewer` pass 2** (fresh, on the changes since e62cb58: A, the archive reader; B, the import service, the
  upload path and the timezone job): no critical or major finding, so the loop ends after this pass. Both manifests
  are complete. Every pass 1 fix was confirmed correct.
  - Fixed, with a failing test first:
    - A 90: a zip64 extra field in a central-directory record can give a local-header offset that archive/zip reads
      as negative (or near the int64 maximum). The system's read error for it was kept as a disk error, so a crafted
      file got a 500, not the 400 `archive`. A read outside the upload now ends as at the end of the data (50f61e1).
    - B 60: the batch bound counted line bytes, but an empty list element (`{},`) decodes to a 48-byte value. 9 lines
      of 1 MiB held 151 MiB. A listen now weighs its line plus a value per list element (7543d2c).
    - B 35: my `interrupted` fix dropped the cut-off write's error from the log. It is logged again, at info
      (c0fa85e).
  - Dropped, below 50:
    - B 30: a refusal before the body is read (409, 429, 415, 401) on a chunked upload that stalls waits for
      net/http to drain the body, until the server's read timeout (60 s). That is no worse than any slow client, and
      the read timeout bounds it.
    - B 25: a client that hangs up within the first 4 bytes gets a 400 `zip`, not an aborted request. Harmless:
      no 500, no error line.
- **Real import** of the local export (never committed), through `serve` with the admin's upload, at the final
  commit: see the handoff.

### Handoff (M5, 2026-12-08)

- **Done:** every slice (1 to 25) and the review above.
  - The server takes a ListenBrainz export as `POST /api/imports` (the zip as the body, streamed to `/data/tmp`).
    It checks the archive in the request, then imports it as a background job with progress at
    `GET /api/imports/{id}`. ADR-0018's amendment records every limit and check.
  - The commit `f020424` failed `make check`: it added the `zip` rule to the spec without regenerating
    `internal/api/gen`. On the owner's instruction it is squashed into the next commit, the same slice redone (see
    the owner's decisions below).
- **Real import** of the local export (`local/listenbrainz_*.zip`, never committed), through `serve` and the API
  at c0fa85e:
  - 50,000 listens read, 50,000 inserted, 0 rejected (every reason 0), 0 duplicates. The upload was 10.8 MB.
  - 7.7 s from the upload's start to the job's end.
  - Peak Go heap during the import: 8 MB at most at the start of a GC, 4 MB at most live (383 GCs). The process's
    peak RSS is 150 MiB, set by the sign-in's argon2id (64 MiB), not by the import.
  - `cassetta check` passes, and `/data/tmp` is empty after the job.
- **Bench** at c0fa85e: 1M synthetic listens (an 80 MB export) import in 1 m 32 s (10.8k listens/s) with a peak Go
  heap of 6 MiB (bound 64 MiB); `cassetta check` is clean.
- **Checks:** `make check` green. `make docker-test` not run: the image is unchanged (no Dockerfile or runtime-layout
  change; `/data/tmp` is created at startup).
- **PR:** https://github.com/tilnp/cassetta/pull/6 (open, waiting for the owner's review).
- **Next:** the owner reviews PR #6. M6 after the merge.
- **Open:** see the update below.

### Owner decisions on PR #6 (2026-12-08)

The owner's review of PR #6 decided:

- Question 24: the import limits stay fixed constants, and ADR-0018 says so.
- Username mismatch: the status stays 400, but the problem has a type of its own (`username-mismatch`). Sending the
  same export again with `confirmUsernameMismatch=true` imports it anyway (ADR-0006: a mismatch needs an explicit
  confirmation). Both paths are tested.
- The job lock is no longer held while the upload is received. A separate one-upload-at-a-time guard covers the
  upload, and the job lock is taken once the file is received and validated, so a slow upload doesn't block a sync.
- The branch is rewritten so that every commit passes `make check`: `f020424` is squashed into the next commit.

Slices, each test first:

- [x] 1. History: `f020424` squashed into its successor, now `2657504`.
      - Done with plumbing: every later commit keeps its own tree, author, dates and message.
      - Verified: the final tree is identical (same tree hash, empty diff). `c9435fa`, which was pushed together with
        the next commit and never checked on its own, passes the Go checks; its only difference from that commit
        is the fix for a flaky test probe.
      - Pushed with `--force-with-lease` (pinned to the old head `96dc730`), `make check` green.
      - The hashes quoted in this section are remapped to the rewritten commits.
- [x] 2. Problem types: a `ValidationError` can name a problem type (`errs.ProblemType`).
      - The api maps a known type to its URI, title and detail (listed in `docs/api/problems.md`); an unknown type
        stays generic. Spec first.
      - Test: the ErrorWriter gives the typed problem with its `errors` list, and the generic ones stay `about:blank`.
      - Done: `username-mismatch`, URI `…/docs/api/problems.md#username-mismatch`; a test holds `problems.md` and
        the api's table in step.
- [x] 3. Username mismatch: the service's refusal carries `username-mismatch`.
      - Test through `serve`: another user's export gets a 400 with the type and the
        `confirmUsernameMismatch`/`usernameMismatch` error, and nothing is imported. The same file with
        `confirmUsernameMismatch=true` gets 202, then the import is ok.
      - Done: `TestServeAsksToConfirmAnotherUsersExport` (cmd/cassetta) covers both paths; the unconfirmed upload
        leaves no temp file and no import; the service test checks the type.
- [x] 4. Upload guard: one upload or import at a time (409 before the body is read). The job lock is taken after the
      upload is received and validated, and the job holds it until it ends. If another job holds it then: 409, the
      upload deleted.
      - Test: a slow upload doesn't block a sync; the job lock is free while the body is read.
      - Test: a job that holds the lock when the upload is complete refuses it cleanly.
      - Test: a second upload during an upload or an import is refused before it is read.
      - Done: `TestASlowUploadDoesNotBlockASync`, `TestStartTakesTheLockOnceTheUploadIsChecked` (a broken upload
        gets its 400 while the lock is held; a good one is read whole, then 409, deleted),
        `TestStartRefusesWhileAnImportRuns`. Also: the account is read before the upload (409 before setup) and
        checked again under the job lock, where M9's user change will run (`TestStartRechecksTheAccountUnderTheLock`:
        409 if it changed). The spec's order of checks follows.
- [x] 5. Docs: the ADR-0018 amendment (fixed limits, the problem type, the guard and the order of the checks), the
      digest, README, architecture, and question 24 marked decided.
      - Done: ADR-0018's 2026-12-08 amendment gains "Username mismatch" and "Upload guard and job lock", the new
        order of checks, and "The limits are fixed constants" (replacing "configurable"); the digest, the ADR
        index, README (mismatch, one upload at a time), architecture; question 24 settled.
- [x] 6. `/security-review` on these changes, the PR description, the handoff.
      - `/security-review` on `40dd440..dac5554`: no finding at its bar. Checked:
        - no import writes alongside another job: nothing before the lock touches the database;
        - no import lands in a replaced account;
        - every refusal releases the guard and the lock, and leaves no file;
        - CleanUp deleting another process's upload in flight does no harm;
        - the typed problem quotes no input or username;
        - admin-only is enforced first, as before;
        - shutdown.
        It noted two availability-only effects, both documented: a 409 at the lock after the upload has used its rate
        token, and a starting server's CleanUp briefly holding the lock.
      - The real import, rerun at `dac5554`: 50,000 read and inserted, 0 rejected, 7.5 s, Go heap at most 8 MB at a
        GC's start and 4 MB live, `cassetta check` passes, `/data/tmp` empty.
      - The PR description lists the decisions, the new security decisions (16: the guard, then the lock) and the
        remapped hashes.

### Handoff (owner decisions, 2026-12-08)

- **Done:** slices 1 to 6 above. Commits: `192ee5e` problem types, `472415e` username-mismatch, `48ee282` the
  upload guard and the lock after validation, `dac5554` ADR-0018 and the docs. Every push passed `make check`.
- **PR:** https://github.com/tilnp/cassetta/pull/6, description updated, still waiting for the owner's review.
- **Next:** the owner reviews PR #6. M6 after the merge.
- **Open, for the owner to confirm in review:**
  - An upload that is complete while another job holds the lock is refused with 409 after it was read whole, and
    it has used a rate-limit token. A try-and-release of the lock before reading would refuse it early, but it could
    make a sync that starts at that instant fail. Kept as decided: the lock only after the upload is checked.
    (Superseded by the owner's tweak below: a 60 s wait, and the token given back.)
  - The upload rate limit stays global (one admin).

### Owner tweak on PR #6: wait for the job lock (2026-12-08)

The owner asked for this: when an upload has been received and checked but the job lock is busy, wait up to 60 s
for it before refusing. If the wait still ends in a busy 409, the upload's rate-limit token is given back. Both
outcomes are tested. Slices, each test first:

- [x] 1. `ratelimit.Bucket.Refund` gives a taken token back, never past the burst.
      - Test: after a refund the next take succeeds; refunds on a full bucket add nothing.
- [x] 2. The service waits for the job lock, polling it, up to `Options.LockWait` (default 60 s, a fixed constant
      like the other limits).
      - Test: a lock freed within the wait → the import runs.
      - Test: a lock held past the wait → 409, the upload deleted, and the token is back (the next upload isn't
        rate limited).
      - Test: a client that hangs up during the wait gets its context's error.
      - Test: Close ends the wait at once with a 503, and nothing is left behind.
      - The spec says so.
      - Done: `acquire` tries the lock every 100 ms. `TestStartWaitsForTheLock`,
        `TestStartGivesTheTokenBackWhenTheLockStaysBusy`, `TestALockWaitEndsWhenTheClientGoesAway` and
        `TestCloseEndsALockWait` pass 10 runs in a row with `-race`.
- [x] 3. When the body ends, the api moves the write deadline once, to cover the checks and the wait.
      - My first premise was wrong: net/http's read after the body does not cancel the request at the last read's
        deadline, because it clears the read deadline when it starts (`startBackgroundRead`).
      - The write deadline was still the last read's: the read deadline (capped at the upload's 1 h end) plus 60 s.
        An upload ending at its limit could then lose its answer after a full wait.
      - At the body's end the write deadline is now `UploadCheckTimeout` (the 60 s wait + 60 s) + `WriteTimeout`,
        and a read after the end moves nothing back.
      - Tests: `TestTheBodysEndMovesTheWriteDeadline` (red first: 61 s), and
        `TestTheRequestOutlivesTheIdleTimeoutAfterTheBody`, a regression guard that the context survives.
- [x] 4. `serve` closes the import service when the HTTP shutdown begins, so an upload waiting for the lock is
      answered with a 503 at once. Without it, the shutdown would wait out its 8 s and exit 1.
      - Test: SIGTERM during a lock wait → 503, and serve exits 0 promptly.
      - Done: `srv.RegisterOnShutdown(importSvc.Close)`. `TestServeAnswersALockWaitAtShutdown` was red first (8.6 s,
        exit 1); with the change it passes 3 runs in a row with `-race`.
- [x] 5. Docs (ADR-0018, README), the PR description, the handoff.
      - ADR-0018: the order of checks, "Upload guard and job lock" (the wait, the refund, the shutdown, the write
        deadline) and the fixed limits include the lock wait. The digest, README and architecture follow.
      - The real import, rerun at `2b02dc1`: 50,000 read and inserted, 0 rejected, 8.1 s, Go heap at most 8 MB at a
        GC's start and 4 MB live, `cassetta check` passes, `/data/tmp` empty.

#### Handoff (the lock-wait tweak, 2026-12-08)

- **Done:** slices 1 to 5. Commits: `3793405` Refund, `8babf67` the wait and the refund, `a39bc03` the write
  deadline after the body, `2b02dc1` serve answers a wait at shutdown, plus the docs commit. Every push passed `make
  check`.
- **Beyond the request:** slices 3 and 4, needed so that a 60 s wait is answered:
  - The answer's write deadline after the body: an upload ending at its 1 h limit could have lost its answer.
  - The shutdown: SIGTERM during a wait would have held serve for its 8 s timeout, then exited 1 without an answer.
- **Not run:** `/security-review`, not asked for this tweak. The change touches the upload path; a fresh pass before
  the merge is the owner's call.
- **PR:** https://github.com/tilnp/cassetta/pull/6, description updated, waiting for the owner's review.
- **Next:** the owner reviews PR #6. M6 after the merge.
- **README:** behind nginx, `proxy_read_timeout 120s;` too. Its default, 60 s, would answer 504 during a full wait.
  (Superseded by the 20 s wait below: no proxy setting is needed.)
- **Open:** the upload rate limit stays global (one admin).

### Owner tweak on PR #6: a 20 s lock wait (2026-12-08)

The owner asked for this: reduce the upload's lock wait from 60 s to 20 s, below nginx's default 60 s
`proxy_read_timeout`, and drop the README's `proxy_read_timeout 120s` requirement. Tests keep a short or injected
wait, never real seconds. Then `/security-review` on the commits since `dac5554`.

- [x] 1. `DefaultLockWait` is 20 s.
      - Test: the default is 20 s; the other tests keep their injected waits (100 ms in the fixture, and upper bounds
        that end within 300 ms).
      - The spec, ADR-0018, the digest, README (no proxy read timeout) and architecture follow.
      - Done: `TestTheLockWaitDefaultsTo20Seconds` was red first. The answer's write allowance after the body is the
        wait + 60 s, now 80 s, and ADR-0018 says so.
- [x] 2. `/security-review` on `dac5554..HEAD` (the lock wait, the token refund, the write deadline, the shutdown
      close); its result recorded here and in the PR description.
      - No finding at its bar. Checked:
        - no import writes alongside another job: the wait only polls the unchanged flock, and the guard admits one
          upload;
        - every refusal during or after the wait leaves no file, guard or lock;
        - only the admin reaches the wait and the refund, and each refund pairs with one take, never past the
          burst;
        - the moved write deadline applies only after a real end of the body (a truncated one is
          `io.ErrUnexpectedEOF`) and writes nothing extra;
        - Close at shutdown start can't panic on its second call, and no import writes after the database closes;
        - the new error texts are fixed strings.

#### Handoff (the 20 s wait, 2026-12-08)

- **Done:** `8787caf` makes the wait 20 s, and the README asks for no proxy read timeout. `/security-review` on
  `dac5554..HEAD` found nothing. Every push passed `make check`.
- **PR:** https://github.com/tilnp/cassetta/pull/6, description updated, waiting for the owner's review.
- **Next:** the owner reviews PR #6. M6 after the merge.
- **Open:** the upload rate limit stays global (one admin).

## M6 Sync (done, PR #7)

Slices re-checked against ADR-0003/0006/0012/0013/0016/0017/0020/0021/0023/0025/0028 and docs/schema.md at the start
(2026-12-08), and against ListenBrainz's API docs (core API, rate limiting): `max_ts` and `min_ts` are exclusive and
may not be sent together, at most 1,000 listens a request, newest first; at most one call per second; 429 with
`X-RateLimit-Reset-In` (seconds). Choices made inside the ADRs (the PR lists them):

- `internal/outbound` is the allowlisted HTTP client (ADR-0020), shared with cover art (M12): https to an allowlisted
  host on its default port only, the address checked after DNS resolution when it is dialled, no proxy from the
  environment, redirects through the same checks. `internal/lbclient` uses it with `api.listenbrainz.org`.
- Paging: `max_ts` = the page's oldest second + 1, so that second is fetched again and its listens deduplicated
  against the previous page's; when a page is all one second, the next request starts below it. A full page that is
  all one second (more than 1,000 listens in one second) can't be paged through: the rest of that second is skipped
  and logged, and the reconciliation would show it.
- Requests at least 1 s apart (LB's rule); `X-RateLimit-Remaining: 0` waits `X-RateLimit-Reset-In`; up to 5 attempts
  per request for a 429, a 5xx or a network error (a 429 waits `X-RateLimit-Reset-In`, at most 60 s; others back off
  2, 4, 8, 16 s); a 404 is the user not found. A response body is capped at 16 MiB.
- Error classes in `sync_runs.error`: `unreachable`, `rate_limited`, `upstream` (a status or body LB shouldn't send),
  `user_not_found`, `vanished_guard`, `interrupted`, `internal`.
- The manual trigger is `POST /api/syncs` (`mode`: `incremental`, `full`, or `range` with `from` and `to`), 202 and
  the run; `GET /api/syncs` lists the latest runs and `GET /api/syncs/{id}` reads one. Rate limit: 5, then one per
  10 minutes (as uploads); a 409 for the job lock gives the token back.
- The scheduler runs incremental syncs at local midnight + k × interval in the configured zone; a local time a DST
  change skips runs at the instant `time.Date` maps it to, one that repeats runs once. A schedule or zone change
  wakes it.
- No migration: `sync_runs` and `staging_listens` exist since M3. A mismatch is not stored as a flag but derived
  from the stored `lb_count`, `local_count` and `rejected`.

- [x] 1. `outbound.Public(addr)`: false for loopback, private (RFC 1918, ULA), link-local, unspecified, multicast,
      broadcast, CGNAT, "this network", IETF protocol assignments, benchmarking, reserved, and IPv4 inside IPv6
      (mapped, NAT64, 6to4) when the IPv4 is one of those. Test: a table per range, and public addresses allowed
- [x] 2. `outbound.NewClient(Policy)`: the dialler refuses a non-public address after DNS resolution; no proxy. Tests:
      an allowlisted name resolving to `127.0.0.1` (`localhost`) and an IP literal are refused before a connection;
      the transport has no proxy
- [x] 3. Host allowlist: only https, an allowlisted host and its default port. Test: another host, scheme or port
      refused before any dial (the test server sees nothing)
- [x] 4. Redirects re-checked against the allowlist, at most 5. Tests: a redirect off the allowlist is refused (the
      target sees nothing); one on it is followed
- [x] 5. `internal/lbfake`, the fake ListenBrainz server: listens newest first, `max_ts`/`min_ts` exclusive, both
      together → 400, `count` default 25 and capped at 1,000, `listen-count`, 404 for an unknown user, 429s with
      `X-RateLimit-Reset-In` and failures on demand, a request log. Tests per behaviour
- [x] 6. `lbclient` endpoint by build: the default build's base URL is the constant `https://api.listenbrainz.org`
      and loopback is refused; only `-tags e2e` reads `CASSETTA_E2E_LB_BASE_URL` and allows loopback. Test in the
      default build: with the variable set, the client still targets the real host and refuses loopback. Test with
      `-tags e2e` (`make go-test` runs the package with the tag too): the variable is used
- [x] 7. `lbclient.Listens`: one page by `max_ts` and `count` (never `min_ts`), the username escaped as a path
      segment, the User-Agent, the body capped and decoded strictly to raw listen objects; 404 → `ErrUserNotFound`,
      another status or a bad body → `ErrUpstream`. Tests per case, incl. a username with `/`, `?`, `#` and `%`
- [x] 8. Pacing: requests at least 1 s apart, and `X-RateLimit-Remaining: 0` waits `X-RateLimit-Reset-In`. Tests with
      a fake clock
- [x] 9. 429 and retries: a 429 waits `X-RateLimit-Reset-In` (capped) and retries; a 5xx or network error backs off;
      gives up after 5 attempts (`ErrRateLimited`, `ErrUpstream`, `ErrUnreachable`); a cancelled context ends a
      wait. Tests with a fake clock: the waits and the bound
- [x] 10. `lbclient.ListenCount`. Tests: the count; 404; a bad body
- [x] 11. `lbclient.Walk`: pages backward from a bound down to a stop second, decoding each listen (malformed ones
      reported as such), deduplicating the refetched boundary second; ends at an empty page. Tests: same-second
      listens across page boundaries with a small page size, none lost or duplicated; the stop second; a page all
      one second; a full page all one second skipped and logged; no request with `min_ts`
- [x] 12. Sync run store: create (running or skipped), progress, finish (ok or failed with a class, counts,
      `lb_count`/`local_count`), read, the latest runs of an account, the latest finished non-skipped run, fail the
      interrupted ones. Tests
- [x] 13. Listen queries for sync: the account's newest `listened_at` and listen count. Tests
- [x] 14. `ingest.IngestTx`: a batch inside the caller's transaction (`IngestBatch` wraps it). Test: two batches in
      one transaction that then fails leave nothing
- [x] 15. Incremental sync job: from now back to the newest stored listen − 7 days, each page through `IngestTx`
      (origin `api`), progress per page, `AfterBulkWrite(sync)` when something changed, the run ok with its counts
      and rejections per reason. Tests: a late listen caught; a re-mapped listen keeps its id, gets the new mapping
      and is re-resolved (`updated`); rejections stored per reason
- [x] 16. Staging store: stage a page (a listen staged twice keeps the newer copy), read staged listens in key order
      by chunks, clear a run's, clear those of finished runs. Tests
- [x] 17. `ingest.RemoveTx`: delete listens and clean up what they leave (orphans, MBIDs, compilation flags, display
      names). Test: an entity only the removed listen used is gone, a name recounts, `cassetta check` passes
- [x] 18. Vanished listens: the account's stored listens in a range that the run didn't stage, and the range's
      count. Test
- [x] 19. Full and range sync: staged, then swapped in one transaction (vanished removed, staged listens through
      `IngestTx`, staging cleared), then `AfterBulkWrite(swap)`. Tests: a sync failing in the fetch or in the swap
      leaves live data byte-identical (every table dumped); re-mapped listens keep their ids; a range sync touches
      nothing outside its range
- [x] 20. Vanished-listens guard: the swap is refused (`vanished_guard`, live data unchanged, the count stored) above
      max(10, 1 % of the range's stored listens). Tests on both sides of the threshold
- [x] 21. Reconciliation after a full sync: `lb_count` read after the swap, `local_count`, a mismatch when
      |`lb_count` − `local_count` − rejected| > max(5, 0.1 % of `lb_count`). Tests on both sides; a mismatch is
      stored and flagged (`Run.Mismatch`) and logged; LB failing here leaves the run ok, unreconciled
- [x] 22. Manual trigger: admin only, 503 after Close, 409 without an account, 429 + `Retry-After` past the rate
      limit, 409 while any job holds the lock (the token given back). Tests per case
- [x] 23. Job lock race (`-race`): an import and a sync started together, exactly one runs
- [x] 24. Scheduled run: incremental; the lock taken → a `skipped` run; before setup → nothing. Tests
- [x] 25. Failures: each error class stored, no upstream text in the run or the log; Close interrupts a running sync
      (`interrupted`); startup fails interrupted runs and clears stale staging. Tests per case
- [x] 26. Scheduler `NextRun`: local midnight + k × interval in the zone. Tests: each interval; a DST day each way
      (Europe/Ljubljana); a zone whose midnight a DST change skips
- [x] 27. Scheduler loop with a fake clock: fires at `NextRun`; off → no run; a schedule change and a zone change wake
      it without a restart; Close ends it. Tests
- [x] 28. Spec first: `POST /api/syncs`, `GET /api/syncs`, `GET /api/syncs/{id}` in `docs/api/openapi.yaml`;
      `make gen`
- [x] 29. Handlers. Tests through the handler with the real service and the fake LB: trigger → 202 + `Location` →
      GET until done; the list; 409, 429 with `Retry-After`, 404
- [x] 30. `/readyz` `lastSync {at, ok}` from the latest finished run that wasn't skipped (`null` before the first); a
      failed sync keeps 200. Tests
- [x] 31. `serve` wiring: the sync service and the scheduler, startup cleanup, shutdown (Close interrupts), the
      settings and timezone services wake the scheduler. Test through `serve` with an injected fake LB client
- [x] 32. e2e: `cassetta-e2e fake-lb` (e2e build only) serves `lbfake` with seeded listens; Playwright: setup →
      `POST /api/syncs` → the run is ok with the listens fetched
- [x] 33. Docs: ADR-0017 and ADR-0020 amendments, digest, README (syncing), architecture
- [x] Review: `/code-review`, `/security-review` (outbound HTTP) and a fresh `bug-reviewer` pass; a real full sync of
      the owner's account on top of the imported export (fetched, inserted, updated, reconciliation, duration,
      `cassetta check`)

### Review (2026-12-09)

Scope `0c9110a..HEAD`, the whole milestone, in five areas: A, `outbound` + `lbclient`; B, the `lbsync` service core
(and `ingest.RemoveTx`); C, the sync persistence (store, queries, the schema's sync tables); D, the scheduler and the
`serve` wiring (settings and timezone hooks, health); E, the sync API (handlers, spec, `lbfake`, e2e). Every
coverage manifest is complete: every file in its area read. Each fix had a failing test first.

- **`/security-review`:** no finding at its bar (confidence 0.8). Checked: the outbound guard and dialler (SSRF,
  DNS rebinding, redirects, IPv6 forms, no proxy, TLS), the username in the URL, admin-only sync routes (gate and
  service), parameterized SQL, logs and error bodies without LB text or the username, bounded LB bodies, the e2e-only
  fake.
- **`/code-review`** (8 findings) and **`bug-reviewer` pass 1** (A: 5, B: 6, C: 2, D: 1, E: 2; the code review and
  the reviewers overlapped). Fixed at ≥ 50, or important in the code review:
  - a failed incremental sync left a gap below the pages it stored (d188fb0);
  - a stored listen dated in the future stopped incremental syncs (60a7ee8, corrected in pass 2 by 48bf1c2);
  - a second with more listens than a page: its stored listens were removed as vanished (3e6dbeb);
  - a page of only malformed listens failed every full sync as `upstream` (23e3cff);
  - `from`/`to` at the zero instant read as absent (c1a4362);
  - the mismatch arithmetic overflowed on an absurd LB count (509d6e3);
  - the retry debug line logged transport error text, which can quote the server (32e7c14);
  - IPv6 reserved and special-purpose space passed `Public` (086346b);
  - the e2e sync test could meet a scheduled sync (c932932; a flake, fixed without a failing run).
- Not fixed (below 50, or a nit): `/readyz` unready on a corrupt `sync_runs.rejected` row (data corruption only); no
  rate-limit refund when recording a run fails (ADR-0017 refunds only a busy lock); `from`/`to` truncated to whole
  seconds (the spec says whole seconds); `GET /api/syncs/{id}` reads a dormant account's run (one admin, no user
  change yet); the account read before the job lock (no user change exists yet: M9 must re-read it under the lock, as the import does); `finishTimeout` shared by the
  bookkeeping after a slow `ANALYZE`; `interrupted` hiding a guard refusal on a racing Close; a clock stepped back
  stalls the scheduler until it catches up; `LastSync` ordered by `finished_at`; listens at or past `max_ts` beside an
  older oldest; `.` or `..` as a username (path only, on LB's host); LB's case-sensitive user lookup in the fake.
- **`bug-reviewer` pass 2** (fresh, on A, B + E's handlers, C): one major, fixed: capping a future-dated listen at
  now claimed coverage no sync gave, leaving a gap behind an export older than a week (48bf1c2: the bound's query
  ignores listens after now). One at 50, fixed: a request the outbound client refuses was retried 5 times as
  `unreachable` (4c6c465: upstream, final). Below 50: the bound's query scanning every api listen of an account
  without an ok sync and an export (35); a clock ahead at an ok sync (40, closed by pass 3's fix); a full page
  whose last listen has no readable time reported as skipped (25).
- **`bug-reviewer` pass 3** (fresh, on the incremental bound and `lbclient`'s request errors): no critical or major
  finding, so the review ends here. Two minor at ≥ 50, fixed in one slice: an exported listen dated after its own
  submission still lifted the bound once now passed it (65), and an ok sync that started after now counted (55)
  (both in the bound's query). Below 50: a DNS answer mixing a private and a public address that also fails on the
  network is `upstream`, not `unreachable` (35).

### Real sync (2026-12-09)

A full sync of the owner's account (release build, `cassetta/dev`, schedule off) on a scratch data directory, right
after importing the export of 2026-12-04 (50,000 listens, 7.8 s):

- fetched 50,240 in 79.8 s (pages of 1,000, at most one request a second), inserted 240, updated 245, vanished 0, rejected 0.
- Inserted: 225 listens newer than the export and 15 older ones submitted late (listened 2026-12-04 20:43–21:59
  UTC, submitted after the export). Updated: 245 listens without a recording MBID in the export, mapped since,
  spread from 2023-06 to 2026-11 (a second database with only the export, diffed by listen identity): LB re-maps old
  listens, and the sync picks it up. No difference was a formatting artifact.
- Reconciliation: `lbCount` 49,950, `localCount` 50,240, rejected 0: a **mismatch** (290, 0.58 %, over max(5,
  0.1 %)). Not a Cassetta error: the listens endpoint returned 50,240 distinct listens (staged once each; every
  exported listen among them), and LB's count is exactly the listens submitted up to 2026-12-03 ~21:14 UTC (the
  290 after it are the difference): LB's cached count was about five days old. Question 27; under its answer the
  same numbers read as `lbBehind` 290, no mismatch.
- `cassetta check`: every invariant holds (also on the export-only database). The server log never names the
  username.

### Owner's answers to questions 25 to 27 (2026-12-09)

The owner answered on PR #7 (2026-12-09). Slices, each test → implement → green:

- [x] 34. Question 25: a full sync stays manual only. ADR-0017 records it as decided, not open. Done when the
      amendment and the question's row say so (docs only: `TestScheduledRunIsIncremental` already pins that the
      scheduler runs only incremental syncs)
- [x] 35. Question 27, primary check: after a full sync's swap, inside its transaction, the account's listens must
      equal the distinct listens fetched − the rejected ones + the stored listens of a skipped second that the walk
      didn't fetch (`StageStoredSecond` returns how many it staged). A difference rolls the swap back: the run fails
      as `count_mismatch` (API `countMismatch`, in the OpenAPI enum first), logged at error with the counts. Tests:
      a store that drops a staged listen → failed `count_mismatch`, the live data unchanged, the log has the counts
      and not the username; a skipped second's kept listens and a rejected listen still pass (existing tests)
- [x] 36. Question 27, LB's listen-count is one-sided: a mismatch only when `local + rejected < lb − max(5, 0.1 %
      of lb)`; when `local + rejected > lb` the run reports `lbBehind` (N, derived from the stored numbers, in the
      OpenAPI spec first) and logs it at info ("LB's listen-count is behind"), not as a mismatch. No `sync_runs`
      column changes. Tests: the threshold table one-sided; a full sync against a low LB count → no mismatch,
      `lbBehind` N, the info line; the API body
- [x] 37. Docs for 35 and 36: ADR-0006 and ADR-0017 amendments, the digest, docs/schema.md's `sync_runs` comments,
      architecture
- [x] 38. Question 26: optional `CASSETTA_CONTACT` (an email address or an http(s) URL), validated at startup (the
      error never quotes it), never logged; the User-Agent is `cassetta/<version> (<contact>)` when set, else
      `cassetta/<version>`. Tests: config valid and invalid values (the error names the variable, not the value);
      the User-Agent with and without a contact; serve passes it to the LB client. README env table,
      `.env.example`, ADR-0017's amendment
- [x] 39. CLAUDE.md: never `git add -A` or `git add .`; explicit paths only, `git status` before every commit. The PR
      description and this handoff updated

### Handoff (M6, 2026-12-09)

- **Done:** every slice (1 to 33) and the review above.
  - The server syncs listens from the ListenBrainz API: incremental syncs on the schedule (every 6 hours from local
    midnight by default), and manual incremental, full or range syncs through `POST /api/syncs`, read back at
    `GET /api/syncs` and `GET /api/syncs/{id}`. `/readyz` reports the last sync.
  - Every outbound request goes through `internal/outbound`.
  - ADR-0017's and ADR-0020's amendments record the choices.
  - A personal Claude Code hook had been committed into `.claude/settings.json` by mistake. It moved to the
    gitignored `.claude/settings.local.json` (1294dd3); main's file is unchanged by the branch.
- **Real sync:** see the real sync above. A full sync of the owner's account on top of the export: 50,240 fetched,
  240 inserted, 245 updated, 0 vanished, 79.8 s, `cassetta check` clean; flagged as a reconciliation mismatch only
  because LB's listen-count was stale (question 27). It ran before the review's fixes; none of them changes what
  that run did (no skipped second, no malformed listen, no future-dated listen, no failed run).
- **Checks:** `make check` green. `make docker-test` not run: the image is unchanged (no Dockerfile change; the
  distroless base carries the CA certificates the HTTPS client needs).
- **PR:** https://github.com/tilnp/cassetta/pull/7 (open, waiting for the owner's review).
- **Next:** the owner reviews PR #7. M7 after the merge.
- **Open:** none. Questions 25 to 27 were answered on 2026-12-09 (see the handoff below).

### Handoff (M6, owner's answers, 2026-12-09)

- **Done:** slices 34 to 39, each pushed with `make check` green.
  - Question 25: a full sync stays manual only (ADR-0017 amendment; docs only).
  - Question 27: a full sync's swap now checks, inside its transaction, that the account's listens equal the
    distinct listens fetched − the rejected ones (+ a skipped second's kept listens); a difference rolls back and
    fails the run as `count_mismatch` (API `countMismatch`). LB's listen-count is then compared one way only: a
    mismatch when `local + rejected < lb − max(5, 0.1 %)`, else `lbBehind` (the difference, logged at info). Both
    are derived; `sync_runs` gains no column. ADR-0006 and ADR-0017 amendments, schema.md, architecture, README.
  - Question 26: optional `CASSETTA_CONTACT` (email address or http(s) URL), validated at startup, never logged;
    the User-Agent is `cassetta/<version> (<contact>)` when set, else `cassetta/<version>`. README table,
    `.env.example`, ADR-0017 amendment.
  - CLAUDE.md: never `git add -A` or `git add .`; explicit paths, `git status` before every commit.
- **Not run:** `/code-review` and `bug-reviewer` on these slices (the prompt asked for test, `make check`, push and
  docs only); `make docker-test` (the image is unchanged).
- **PR:** https://github.com/tilnp/cassetta/pull/7 (description updated; waiting for the owner's review).
- **Next:** the owner reviews PR #7. M7 after the merge.
- **Open:** none.

### Review of the owner's answers (2026-12-09)

Scope `e1a3bc4..1e18462` (slices 34 to 39): the swap's count check (`checkCount`), the one-sided LB count and
`lbBehind`, `StageStoredSecond`'s count, `CASSETTA_CONTACT`, the API mapping, and the docs. Focus: can the primary
check roll back a correct sync or accept a wrong one (rejected listens, seconds with more than 1,000 listens,
listens arriving during the sync)? `/code-review` (6 findings) and one fresh `bug-reviewer` pass (3 minor; no
critical or major). Its coverage manifest is complete: every file of the area was read in full (staged.go,
reconcile.go, job.go, view.go, start.go, walk.go, the staging store and queries, ingest.go, syncs.go, config.go,
main.go, lbfake.go and the new tests). Each fix had a failing test first, one commit each:

- **A listen LB sends twice inside one page** (not at its oldest second) counted twice in `Fetched`, but staging
  kept one row. Every full sync of the account then rolled back as `count_mismatch` (code review, important;
  reviewer 65). The walk now yields each key once per page (1ebff7e).
- **A listen at or after a page's `max_ts`, beside older ones,** passed (only the oldest was checked) and was
  yielded twice: the same false `count_mismatch` (reviewer, same pattern). It is now `upstream` (deb6e13).
- **A malformed listen LB re-maps between the two fetches of a boundary second** changed bytes and was counted and
  rejected twice, which inflates `local + rejected` against LB's count (reviewer, 55, minor). It is now keyed by its
  identity when its time and msid read (`listen.RecordingMSIDOfLB`), in a namespace of its own, so that a decodable
  copy is never dropped for it (86e43ae).
- **`CASSETTA_CONTACT=https://:443`** passed: the host was only a port (reviewer, 75, minor). It now needs a
  hostname (eb39c24).
- **ADR-0017** still said only `internal` and `interrupted` log their error chain; `count_mismatch` does too, at
  error (code review, nit; 932c013).

Answers to the focus questions (the reviewer's and mine):

- **Roll back a correct sync.** The swap leaves exactly the distinct staged identities plus the kept listens, so
  `want` is wrong only when the walk yields an identity twice; the fixes above close the two ways it could.
  These cases net to zero or are consistent:
  - rejected listens of every reason (each one in `Fetched` and in `rejected`), `N.0` times;
  - seconds with more than 1,000 listens (`StageStoredSecond` counts only the stored listens it adds; a second
    skipped twice adds 0);
  - listens arriving at LB or deleted from it during the walk (paging is by time; an arrival in the boundary second
    is a new key);
  - future-dated listens (the range is every `listened_at`);
  - a retried write (the closure resets its counts, and `sqlite.Store.write` doesn't retry).
- **Accept a wrong one.** A UNIQUE identity can't be stored twice, and any staging or swap loss changes `local`.
  Listens the walk never yields (the rest of a skipped second) are left to LB's count, as designed. No path makes
  two errors cancel out: `RangeCounts`, `VanishedListens` and `FindListen` match by the same key.

Not fixed:

- **Open question 28 (owner):** a skipped second's stored listen whose LB copy was fetched but rejected (malformed)
  is kept, and its rejection still counts. `local + rejected` is then one above LB's count (a false `lbBehind` of
  1, hiding a shortfall of 1; reviewer, 55). The primary check is unaffected. Whether that listen should be kept
  (and its rejection not count against LB) or removed like in any other second is a choice for ADR-0017.
  Answered 2026-12-10, done below.
- **Dropped:**
  - A kept listen of a skipped second that the swap's `IngestTx` rejects (code review, important) has no trigger.
    Every stored listen passed the same `Validate`, and a key-version change is refused (`ErrKeyVersion`); the
    reviewer puts it below 20.
  - `lbBehind` overflowing needs `local + rejected` near 2^63 (LB's count is never negative; both are row counts).
  - Two process nits (an ADR and its digest in one change, docs with the slice): the commits are pushed and `main`
    isn't touched, so history isn't rewritten for them. They are noted for later slices.

### Handoff (M6, review of the owner's answers, 2026-12-09)

- **Done:** the review above. Four fixes and an ADR wording fix, each pushed with `make check` green.
- **PR:** https://github.com/tilnp/cassetta/pull/7 (description updated; waiting for the owner's review).
- **Next:** the owner reviews PR #7 and answers question 28. M7 after the merge.
- **Open:** question 28.

### Question 28 (2026-12-10)

The owner's answer: in a second with more than 1,000 listens, a stored listen whose LB copy is malformed is kept,
and that copy isn't counted as rejected: it is the same listen, already counted as stored (ADR-0017 amendment).

- [x] `lbclient.Listen` carries a malformed listen's identity when its `listened_at` and `recording_msid` read
      (`Identified`, `ListenedAt`, `RecordingMSID`). Test: `TestWalkGivesAMalformedListensIdentity`. Done: green.
- [x] A full sync doesn't reject a kept listen's malformed copy: the walk's identified malformed listens of a
      skipped second (held for two pages only, `copies`) are matched in the swap by `StoredNotStaged` (stored, and
      no decodable copy staged); each one leaves `rejected` and `kept`, so the count check is unchanged. The
      adjustment counts only for a committed swap. Tests: `TestFullSyncDoesNotRejectAKeptListensMalformedCopy`
      (lbBehind 0, the count check passes, a malformed copy of an unstored listen still rejected),
      `TestStoredNotStaged`, `TestCopiesStayBounded`. Done: green; ADR-0017 and the digest amended.

Noticed, not changed (outside question 28): a listen LB re-maps between two requests at a refetched second can be
yielded malformed on one page and decodable on the next (`TestWalkKeepsADecodableCopyOfAMalformedListen`). It is
stored once and its malformed copy counted as rejected, so by reading the code `lbBehind` is 1 too high for that
run, in any second (no test written yet). The primary check is unaffected. Rare (a re-map within about a second);
left for the owner to judge.

### Handoff (M6, question 28, 2026-12-10)

- **Done:** question 28 as answered, in two slices, each with `make check` green; ADR-0017 and the CLAUDE.md digest
  amended; PR #7's description updated.
- **PR:** https://github.com/tilnp/cassetta/pull/7 (waiting for the owner's review).
- **Next:** the owner reviews PR #7. M7 after the merge.
- **Open:** none; the note above (a re-mapped listen's malformed copy at a refetched second) is the owner's call.

## M7 Stats API (done, PR #8)

Slices re-checked against ADR-0002/0003/0004/0012/0013/0014/0015/0020/0023/0025 and docs/schema.md at the start
(2026-12-10). Choices made inside the ADRs (the PR lists them):

- **API:** six read operations, each for guests and the admin (`security: [{}, {session: []}]`):
  `GET /api/stats/top-artists`, `/top-tracks`, `/top-releases` (`limit` 1–500, default 50; `offset` ≥ 0),
  `/heatmap`, `/totals`, `/streaks`. The timeframe is the query: `timeframe` (a kind, required), `anchor` for
  `day` (`2025-03-14`), `week` (`2025-W09`), `month` (`2025-03`) and `year` (`2025`), `from` and `to` (days,
  both included) for `custom`. Each answer echoes the resolved timeframe (`kind`, first and last local day; null
  for all time). New 400 rules: `anchorOnly` (an anchor for a kind without one), `customOnly` (from or to for a kind
  that isn't custom), `notBeforeFrom` (a custom range's to before its from), `utf8` (a string parameter that isn't
  UTF-8 after percent-decoding); a missing anchor or day is `required`, a malformed one `format`.
- **Ranges:** a local day is `[d × 86400, (d + 1) × 86400)` of `local_ts` (ADR-0014: 23 or 25 real hours on a DST
  day, one entry). Rolling presets end with today (the local day of now in the configured zone), today included:
  last 7 days is today and the 6 days before. All time is the whole `int64` range. Years 0001–9999.
- **Charts and hidden entities** (ADR-0012, open question 29, confirmed): a hidden artist is left out of top artists; a track
  or release is left out of its chart when it is hidden **or the artist it is filed under** (the track's primary
  artist, the release's album artist) is; a hidden entity's listens still count for the others (a hidden track's
  plays count for its artist). A guest's distinct counts leave out exactly what the charts leave out. Ranks are
  `RANK() OVER (ORDER BY plays DESC)`; ties share a rank and are ordered by name, then id.
- **Before setup** (no current account) every stats operation answers its empty result: there are no listens.
- **Cache:** results in memory per (operation, account, range, page), cleared when `db_generation` (read from the
  database on every request) changes; at most 1,024 entries, least recently used dropped first. One totals query
  counts the distinct entities both ways (every one, and those the charts show), so one cached entry serves the
  admin and guests. The import and sync services warm the all-time totals when a job that changed listens ends.

- [x] 1. `timeframe.Parse(kind, anchor, from, to)`: a `Spec`, or a `*errs.ValidationError` naming the parameter and
      the rule (`required`, `format`, `anchorOnly`, `customOnly`, `notBeforeFrom`; an unknown kind is `timeframe`
      `enum`). Test: a table per kind, valid and invalid, incl. `2026-W53` valid and `2025-W53` not, `2024-02-29`
      valid and `2025-02-29` not. Done: green
- [x] 2. `Spec.Range(now, loc)`: the `local_ts` range `[Start, End)` and the first and last local day; `timeframe.DayOf`
      floors (`local_ts` < 0 west of UTC in 1970's first hours). Tests: each kind; a DST day each way in
      Europe/Ljubljana is one 86,400 range holding its 23 or 25 hours of listens; ISO week 53 (2026-W53 is
      2026-12-28 to 2027-01-03); week 1 starting in the previous year (2025-W01 starts 2024-12-30); a +5:45 zone just
      after local midnight; New Year; `DayOf(-1)` = −1. Done: green
- [x] 3. Fuzz `FuzzTimeframe` (ADR-0023): any kind, anchor, from, to and now: no panic; every accepted input gives
      Start < End and first day ≤ last day. Done: `go test -fuzz` runs a minute clean; seeds in the normal run
- [x] 4. A string query or path parameter that isn't valid UTF-8 after percent-decoding is a 400 naming it (rule
      `utf8`), before kin-openapi, whose pattern and enum checks see replacement characters: the generated binder
      would pass it on altered or as is. Tests per kind on a spec with a string query and a string path parameter:
      `%FF` → 400 `{path: name, rule: utf8}`; valid UTF-8 passes; the log line doesn't quote it. Done: green
- [x] 5. `services/stats` skeleton: `Service.TopArtists(ctx, Query)`: `period.Authorize` before any read, the
      current account (none → empty), the zone, the range; persistence `StatsReader.TopArtists` (per `credit_id`
      first, then `credit_artists`, `RANK() OVER`, total, `limit`, `offset`). Tests (real SQLite, ingested
      fixture): a two-artist credit counts for both; a hidden artist left out, its listens still count for its
      co-artist; ties share a rank; excluded listens count nowhere; limit/offset pages and total; offset past the
      end keeps the total; before setup empty. Done: green
- [x] 6. Guest timeframe enforcement, per kind and per operation: a guest's hidden kind is `ErrForbidden` before
      anything is read (a store that fails every read proves it); the admin's every kind passes. Done: green (grows
      with each operation below; the test iterates over all of them)
- [x] 7. Top tracks, same contract. Tests: a song's single and album versions count as one track; a track of a hidden
      artist and a hidden track left out; ties. Done: green
- [x] 8. Top releases, same contract. Tests: listens without a release left out; a compilation (Various Artists)
      counts as one release; a release of a hidden album artist left out. Done: green
- [x] 9. Heatmap: one entry per local day with plays (count, duration). Tests: a DST day counts once (its 25 hours);
      excluded listens left out, hidden ones counted; a listen before 1970-01-01 local (negative `local_ts`) floors to
      1969-12-31; a range keeps only its days. Done: green
- [x] 10. Totals: plays, listening time (sum of `duration_ms`, unknown as 0), distinct artists, releases and
      tracks. Done when they match a hand-computed fixture: an artist in several credits counts once; hidden
      entities' listens count in plays and time; excluded listens don't; a guest's distinct counts leave hidden
      entities (and tracks and releases filed under a hidden artist) out, the admin's include them (ADR-0012)
- [x] 11. Streaks: the longest run of consecutive local days with a counted listen inside the timeframe (first, last,
      length; the earliest on a tie; cut at the timeframe's edges) and, when the timeframe includes today, the
      current one (ending today, or yesterday when today has none yet; else 0). Done when a fixture covers: a gap day
      breaks a run, a DST day counts once, a run cut at the edge, a day with only excluded listens breaks a run,
      today without listens keeps yesterday's run, a timeframe without today has no current streak
- [x] 12. Result cache keyed by `db_generation`, read from the database per request. Tests: a second read is a hit (a
      counting store); a bump from another connection (as a CLI rebuild would) invalidates it; the bound drops the
      least recently used entry; one cached totals entry answers the admin and a guest each with their counts. Done: green
- [x] 13. Warm the all-time totals after an import and a sync that changed listens. Tests: a read right
      after an import, and after a sync, is a cache hit; a warm failure is logged at warn and the job stays ok.
      Done: green
- [x] 14. Spec first: the six operations, shared parameters and schemas in `docs/api/openapi.yaml`; the rule list;
      `make gen`; the handlers answer 503 until slice 15. Done: the spec lint tests green
- [x] 15. Handlers. Tests through the handler with the real service: each operation as a guest and as the admin;
      a guest's hidden kind → 403; 400 per rule (`anchorOnly`, `customOnly`, `notBeforeFrom`, `required`,
      `format`, `utf8`, `limit` over 500); the bodies match the schemas. Done: green
- [x] 16. `serve` wiring: the stats service in the handler; the import and sync services warm through it. Test
      through `serve`: `GET /api/stats/totals?timeframe=all-time` as a guest answers 200. Done: green
- [x] 17. Stats benchmarks (`make bench`, `internal/bench`): 1M `synth.M0(1)` listens, `ANALYZE`, then p95 over 20
      runs of all-time and per-year (every year) top artists, releases and tracks and the heatmap against 250 ms, cold
      totals against 1 s, warm totals; `CASSETTA_BENCH_EXPORT` (a path to a real export, never committed) runs the
      same on it, reported without budgets. Done: the budgets met (after 17a); numbers recorded in ADR-0013 (M7
      measurements)
- [x] 17a. Found by 17: the all-time heatmap's `GROUP BY` on the day sorted every listen (p95 255.6 ms at 1M, over
      250 ms). The query now walks the days that have listens (each step one index seek, so a gap of years costs
      nothing) and counts each day's slice of `listens_stats` in index order; no schema change. Tests: years apart and
      an all-excluded day between; a dormant account's listens count nowhere; random listens around 1970 west of UTC
      match a reference grouping. Done: green, p95 191.9 ms
- [x] 18. Docs: README (stats), architecture, ADR-0013 M7 measurements, docs/api/openapi.yaml descriptions, this file.
      Done: written; `make check` green
- [x] Review: `/code-review`, a fresh `bug-reviewer` pass per area (domain/timeframe + validator; services/stats +
      its persistence; API + wiring + warm hooks); `/security-review` (guest visibility)

### Benchmarks (2026-12-10)

`make bench` on 1M `synth.M0(1)` listens and on the owner's real export (`CASSETTA_BENCH_EXPORT`, 50,000 listens);
p95 over 20 runs, per year the worst year. Every budget met (ADR-0013 M7 measurements):

| p95 | 1M all time | 1M per year | export all time | export per year | budget |
|---|---|---|---|---|---|
| top artists | 115.9 ms | 49.9 ms | 27.0 ms | 18.1 ms | 250 ms |
| top releases | 113.3 ms | 54.6 ms | 30.9 ms | 20.2 ms | 250 ms |
| top tracks (with each entry's credit) | 186.2 ms | 102.5 ms | 22.3 ms | 15.2 ms | 250 ms |
| heatmap | 180.7 ms | 24.9 ms | 13.8 ms | 7.1 ms | 250 ms |
| totals, cold | 332.4 ms | 145.8 ms | 44.8 ms | 32.1 ms | 1 s |
| totals, warm (admin, guest) | < 0.1 ms | | < 0.1 ms | | |

Re-run after slice 31 (top tracks ranked first, the credit voted for the page only). Before it, with the credit voted
in one statement (slice 27), top tracks measured 240.0 ms all time and 123.9 ms per year; before the credit, 179.4 ms
and 88.3 ms.
The all-time heatmap first measured 255.6 ms (over); slice 17a fixed it without a schema change.

### Review (2026-12-10)

Scope `origin/main..HEAD`, the whole milestone, in three areas: A, `domain/timeframe` + the UTF-8 parameter check; B,
`services/stats` + its persistence (queries, store, cache, streaks); C, the stats API, the `serve` wiring and the
warm hooks in the import and sync jobs. Every coverage manifest is complete. Each fix had a failing test first.

- **`/security-review`:** no finding at its bar (confidence 0.8). Checked: parameterized SQL (integers only),
  `period.Authorize` before any read in every operation, hidden and excluded entities in charts, counts and ranks,
  guests' distinct counts, the role-free cache key (the role applied after the read, cached values never modified),
  400 bodies and log lines without values, overflow at the range bounds.
- **`/code-review`** (5 findings) and **`bug-reviewer` pass 1** (A: 1, B: 2, C: 1; they overlapped). Fixed:
  - a request that read an older `db_generation` cleared the cache's newer entries, the warmed totals among them
    (da99716; B at 60, and the code review). `db_generation` only grows; M9's restore must keep it so (noted there);
  - the warm-up's cold totals query ran inside the job, before its outcome was stored and the job lock released,
    on the bookkeeping deadline, and after a shutdown too (9757c33; the code review, C at 45);
  - an undeclared `to[x]` key that isn't UTF-8 was refused as `to` (2aff8e1; A at 50).
- Not fixed (below 50, or a nit): the cache bounded by entries, not bytes, and no singleflight (B at 30, a code
  review nit: one admin's server, 1,024 pages at most); `9999-W52`, which ends in year 10000, is refused as `format`
  (deliberate and tested); a timezone rebuild or a restart leaves the all-time totals cold until the next import or
  sync (ADR-0013 warms after ingest, sync and Apply only).
- **`bug-reviewer` pass 2** (fresh, on the fixed areas and the heatmap's day walk): one minor at 60, fixed: the
  import's warm-up still held the upload guard, so a second upload got a 409 until it ended (b408e93: the guard is
  freed first; the warm-up runs on a context Close cancels, counted by Wait; a warm-up Close interrupts is not logged
  as a failure, in the sync too).
- **`bug-reviewer` pass 3** (fresh, on the import and sync warm-up): no critical or major finding, so the review
  ends here. Below 50: test hooks that call `t.Fatal` on the job's goroutine (30, test-only).

### Questions 29 and 30 (owner, 2026-12-10, PR #8)

Q29 confirmed the default (a track or release filed under a hidden artist is hidden from charts and guests' distinct
counts). New with it: a guest never sees a hidden artist in a credit. A track entry gains its credit; the owner chose
which one (Q30a) and that a guest's track titles drop their feat. parts (Q30b). The cache stays role-free: the store
returns every credited artist with its hidden flag, the service filters a copy for guests.

- [x] 19. Persistence `TopTracks`: each entry's `Credit`, the track's credit with the most counted plays in the
      range (a tie: the lowest credit id), its artists in position order (id, display name, hidden). Tests (real
      SQLite, admin): a track played twice as "Visible, Hidden" and once as "Visible" has [Visible, Hidden]; a tie
      takes the earlier credit; the range decides (a month whose plays are all "Visible" has [Visible]); excluded
      listens don't vote; a page and offset keep each entry's credit. Done: green
- [x] 20. Service: for a guest, a track entry's credit leaves hidden artists out; the admin sees every one; the
      cached entry is never changed (guest, then admin, then guest). Test: the chart with "Visible, Hidden" shows a
      guest [Visible], the admin [Visible, Hidden]. Done: green
- [x] 21. `keys.TrackDisplay(title)`: the title without its feat. parts, the submitted spelling kept where it can be
      (the cleaned form only when the raw title hides a part the key finds); no feat. part → the title as is; a
      title that is only a feat. part stays whole (the key falls back the same way). Tests: a table (bracketed,
      inline, several parts, kept tags, curly quotes kept, a part behind a format character, only a feat.). Done:
      green
- [x] 21a. Found re-reading 21: `TrackDisplay` followed `Track`, whose key falls back to the whole title when nothing
      is left once its tags go too, so "(feat. Hidden) (Remastered)" showed a guest the whole title. The parts now
      come from `stripFeats` itself; only a title that would be left blank stays whole. Test: that title shows
      "(Remastered)". Done: green
- [x] 22. Service: a guest's track titles without feat. parts (`keys.TrackDisplay`), the admin's as stored. Test:
      "Song (feat. Hidden)" shows a guest "Song", the admin the whole title; the cache unchanged. Done: green
- [x] 23. Spec first: `TrackEntry.credit` (an `EntityRef` list, credit order) and the descriptions; `make gen`; the
      handler maps it. Test through the handler with the real service: a guest's top tracks with "Visible, Hidden"
      answer the credit [Visible], the admin's [Visible, Hidden]; the bodies match the schema. Done: green
- [x] 24. `make bench`: top tracks still within 250 ms p95 at 1M with the credit; ADR-0013's M7 measurements
      updated. Done: the budget met
- [x] 24a. Found by 24 (the query revised again in 27): the credit vote read the table row of every play of each page track (`listens_track` doesn't
      cover `credit_id`): all-time top tracks p95 717.2 ms at 1M (was 179.4 ms), per year 152.6 ms. Appending
      `credit_id` to the index: 264.6 ms, still over. Migration 00003 rebuilds `listens_track` as `(account_id,
      track_id, credit_id, local_ts, excluded, duration_ms)`, and top tracks group per track and credit in one scan,
      in index order, then vote each track's credit with one `MAX` over the groups (more plays, then the lower credit
      id). Tests: 00003's index columns; 00002's rows survive 00003; slice 19's tests unchanged (the plan depends on
      ANALYZE's statistics, so `make bench` checks it at 1M). Done: green, 212.3 ms (ADR-0013 M7 measurements)
- [x] 25. Docs: ADR-0012 amendment, the CLAUDE.md digest, README, questions 29 and 30 settled, the handoff, the PR
      description. Done: `make check` green
- [x] Review of slices 19 to 25 (`/code-review`, 2026-12-10): 6 findings. Fixed below, each with a failing test
      first: release titles (26), a tie decided by credit ids, which a rebuild doesn't keep (27, ADR-0028), dash
      variants (28), the migrations README's wording (29). Not fixed: a title that is only a feat. part stays whole
      for guests (question 31, the owner's call); ties among entries a guest sees with shortened titles are ordered by
      the stored title (shows that a suffix went, never a name: accepted). `/security-review` of slices 19 to 29: no
      finding at its bar; checked parameterized SQL, the fail-closed role check (any role but admin is filtered), the
      role-free cache (the guest copy never writes the cached slices), excluded artists filtered with hidden ones.
- [x] 26. A guest's release titles without feat. parts too ("Song (feat. Hidden) - Single" names the artist: a credit
      string of a release, ADR-0012 amendment); `keys.TrackDisplay` becomes `keys.WithoutFeats`, for any title.
      Test: a guest's top releases show "Song - Single", the admin's the whole title, the cache unchanged. Done: green
- [x] 27. A credit tie is decided without ids (ADR-0028: nothing depends on ids surviving a rebuild): the credit
      heard first in the timeframe (its earliest `local_ts`), then the credit's identity (raw name, artist names, MB
      artists, title feats) in byte order. Tests: a tie goes to the credit heard first whatever the ids; a tie on the
      same local second goes to the identity order; `make bench` within budget. Done: green; the vote runs for the
      page's tracks only, over `listens_track` (grouped per credit in index order): 240.0 ms at 1M. 24a's single
      pass (212.3 ms) packed the tie into `MAX(plays × 2^32 − credit_id)`, which needs ids; ADR-0013 records the
      variants measured
- [x] 28. `WithoutFeats` takes the raw spelling only when it cleans to the cleaned result (a dash variant such as
      U+2010 before a part is left dangling in the raw title). Test: "Song \u2010 (feat. X)" is "Song". Done: green
- [x] 29. The migrations README: 00003 puts `credit_id` right after `track_id`. Done: written

### The owner's review of slices 19 to 29 (2026-12-10, PR #8)

The tie rule (heard first in the timeframe, then the credit's identity in byte order) is confirmed and recorded in
ADR-0012. Question 31 is answered: "Untitled track" for guests. Top tracks at 240.0 ms against 250 ms is too close:
rank the tracks first, then vote the credit only for the returned page; keep migration 00003 only if it still helps.

- [x] 30. Question 31: `keys.WithoutFeats` is "" for a title that is nothing but feat. parts; a guest's top tracks
      show it as "Untitled track", top releases (the same function) as "Untitled release"; the admin's as stored.
      Tests: the `WithoutFeats` table ("(feat. Hidden)", "(feat. A) [ft. B]", one behind a format character → "";
      a bare "feat. Hidden" is no feat. part, ADR-0010); the service: guest, admin, guest with the cache unchanged.
      Docs: ADR-0012 (with the tie rule confirmed), the digest, README, OpenAPI descriptions. Done: green
- [x] 31. Top tracks in two steps, in one read snapshot: `TopTracks` ranks the page without the credit and without a
      window over every track (the page is the top rows by plays, title, id; the rank of a row with the page's top
      plays is 1 + the tracks with more, any other's the offset + its rank within the page), then `TopTrackCredits`
      votes the credit for the page's track ids only (≤ 500, `sqlc.slice`). Tests: slice 19's and 27's credit tests
      unchanged; `TestTopTracksPagesMatchReference`: a random chart with ties of up to 7 tracks, two credits, a hidden
      track, a hidden artist and excluded listens; every page (limit 1 to n + 1, offset 0 to n + 1) equals its slice
      of a chart computed by hand, ranks, credits and total included (a naive offset + 1 rank for a tie across the
      page edge fails it). Done: green
- [x] 32. Migration 00003 kept or dropped by measurement at 1M with the new queries. Done: kept. With 00002's column
      order the vote reads each listen's row: all-time top tracks 686 ms, with 00003 192 ms on the same database
      (ADR-0013)
- [x] 33. `make bench`: all-time top tracks p95 at 1M with a comfortable margin under 250 ms; ADR-0013's M7
      measurements, the table above, the handoff and PR #8's description updated. Done: 186.2 ms (64 ms under the
      budget; was 240.0 ms), per year 102.5 ms; every budget met; `make check` green
- [x] Review of slices 30 to 33 (`/code-review`, 2026-12-10), focused on ranks of ties across a page edge, an offset
      past the end, empty timeframes and the guest/admin cache split: those four hold (the page-local rank equals a
      global `RANK()`, a page past the end counts with `CountTopTracks`, an empty range is total 0, the guest copy is
      new entries and credit slices). 5 findings. Fixed below, each test first: a credit row of a track off the page
      went to the first entry (34), the store's error paths and the one snapshot untested (35). Asked: a bare
      "feat. Hidden" title is shown to guests as is (question 32); "heard first" compares `local_ts`, which a DST
      fall-back hour runs backwards (question 33, from slice 27). Dropped: ". (feat. Hidden)" shows a guest "." (the
      submitted title's remainder names nobody, and a title such as "..." is real; "Untitled" is for nothing left).
- [x] 34. `attachCredits`: a credit row for a track that isn't on the page is an error, not attached to the first
      entry (a missing map key is 0). Test: `TestAttachCredits` (rows go to their own entries; an off-page row is an
      error and attaches nowhere). Done: green
- [x] 35. The store's top tracks error paths and its one snapshot, through a test hook after the rank query: a
      canceled context fails `BeginTx`, the credit vote and the past-the-end count, each wrapped with its step; a
      write between the two steps changes neither the page nor its credit, and the next call sees it. Done: green

### The owner's answers to questions 32 and 33 (2026-12-10, PR #8)

Q32: for guests' display only, a title that starts with an unbracketed "feat." or "featuring" (any case) part loses
it; "ft." does not ("Ft. Lauderdale"); keys and ADR-0010 unchanged. Q33: "heard first" is local time; no code change.

- [x] 36. `keys.WithoutFeats` drops a leading unbracketed "feat."/"featuring" part (a display-only flag of
      `blankFeats`; `stripFeats` and every key unchanged). Tests: the `WithoutFeats` table ("feat. Hidden",
      "FEATURING Hidden", one behind a format character → ""; "feat. Hidden - Song" → "Song"; "ft. Hidden",
      "Ft. Lauderdale", "Featuring", "Feature Presentation", "feat Hidden" unchanged); the track key of "feat. X" and
      "Feat. X - Song" unchanged; the service: a guest sees "feat. Hidden" as "Untitled track", a release
      "Featuring Hidden" as "Untitled release", "Ft. Lauderdale" as is; the admin as stored; the cache unchanged.
      Done: green
- [x] 37. Docs: ADR-0012 (both answers), the digest, README, OpenAPI descriptions, questions 32 and 33 settled, the
      handoff, PR #8's description. Done: `make check` green, pushed

### Handoff (M7, 2026-12-10)

- **Done:** every slice (1 to 18, 17a) and the review above. The server answers `GET /api/stats/top-artists`,
  `/top-tracks`, `/top-releases`, `/heatmap`, `/totals` and `/streaks` for any timeframe, for guests (their allowed
  kinds) and the admin, cached by `db_generation`; an import or sync that changed listens warms the all-time totals.
- **Checks:** `make check` green; `make bench` green (the table above). `make docker-test` not run: the image is
  unchanged.
- **PR:** https://github.com/tilnp/cassetta/pull/8 (open, waiting for the owner's review).
- **Next:** the owner reviews PR #8. M8 (frontend) after the merge.
- **Questions 29 and 30** (owner, 2026-12-10): slices 19 to 25 above. Each top track carries its most-played credit
  in the timeframe; a guest's leaves hidden artists out and a guest's track titles drop their feat. parts; migration
  00003 reorders `listens_track` for it (top tracks 212.3 ms at 1M, budget 250 ms). `make check` and `make bench`
  green; PR #8's description updated. A credit tie goes to the credit heard first, not the lowest id (ADR-0028).
- **Review:** `/code-review` of slices 19 to 25 (6 findings: 4 fixed in slices 26 to 29, 2 accepted or asked, see
  above); `/security-review`: no finding. `make bench` after slice 27: every budget met, top tracks 240.0 ms all time
  at 1M (10 ms under the budget).
- **The owner's review (2026-12-10), slices 30 to 33:** the tie rule confirmed (ADR-0012). Question 31 answered: a
  guest sees a title that is nothing but feat. parts as "Untitled track", and as "Untitled release" for a release
  title, which passes through the same function. The owner confirmed the release wording on 2026-12-10 (closed,
  recorded in ADR-0012). Top tracks rank first, then vote the credit for the page only, in one read snapshot: 186.2 ms
  all time at 1M (was 240.0 ms); migration 00003 kept (686 ms without it). `make check` and `make bench` green; PR #8's
  description updated. No `/code-review` run on slices 30 to 33 (the owner's instructions end at the push).
- **Review of slices 30 to 33 (2026-12-10):** "Untitled release" confirmed by the owner and recorded in ADR-0012.
  `/code-review` on the commits since the last review (5 findings): the four focus points hold (ranks of ties across
  a page edge, an offset past the end, empty timeframes, the guest/admin cache split); fixed in slices 34 and 35; two
  owner questions (32, 33); one dropped (see the review above). `make check` green.
- **Questions 32 and 33 (owner, 2026-12-10):** a guest's titles also drop a leading unbracketed "feat."/"featuring"
  part, not "ft." (slice 36, display only, keys unchanged); "heard first" is local time, no code change. Both in
  ADR-0012 (slice 37). `make check` green; `make bench` not re-run (the stats queries are unchanged).
- **Open:** none for M7. For M11: Apply's warm-up, like the import's and the sync's, runs after the job lock is
  released. For M8: a guest's track titles come without feat. parts; the frontend shows the credit list.

## Maintenance (outside milestones)

- [x] Go toolchain 1.27.5 (`toolchain` line in `go.mod` and `tools/go.mod`, the Dockerfile's Go stage) for
      GO-2026-7037, -7038, -7039, -7049, -7051 and -7052 (`net/http`, `net/http/httputil`, `mime/multipart`,
      `encoding/json`; found by `govulncheck` in `make check`). Done when `govulncheck` reports no finding,
      `make check` and `make docker-test` pass. `make gen` changes nothing: 1.27.5 ships the same `zoneinfo.zip`
      (tzdata 2026c, byte-identical), so the embedded copy and its fingerprint stay and no `local_ts` rebuild runs
- [x] graphify (local codebase knowledge graph): `.graphifyignore` keeps `local/`, `.env` and runtime data out of
      its input, `graphify-out/` is gitignored, and CLAUDE.md says when to query and refresh the graph. Done when a
      full rebuild has no node from `local/`, `.env` or `/data/` and `make check` passes
- Moved to iteration 3's maintenance items (2026-12-18): the timezone no-op (owner, 2026-12-15).

## M8 Frontend, iteration 1

Split in two (2026-12-12), each with its own branch and PR, because the whole milestone doesn't fit one session:
**M8a** app shell, auth, setup, import and the admin settings UI (`feat/m8a-shell-admin`); **M8b** the homepage:
timeframe picker, heatmap, totals and streaks, top lists (`feat/m8b-homepage`, from main once M8a is merged).

Every slice starts with its tests: component tests for each view state (Vitest + MSW), plus the skeleton geometry
check for a view and the named Playwright flow, then the implementation until green. README and docs change in the
same commit. Done for every slice: its named tests pass and `make check` is green.

Re-checked against ADR-0004/0005/0015/0018/0020/0025 and the spec (2026-12-12): there is no API to change the LB
user before M9, so the settings page shows it read-only; guests can't read `GET /api/settings`, so M8b needs a way
for a guest to learn the timeframe kinds it may use (spec first, below). The CSP (`style-src 'self'`) forbids inline
`<style>` and `style="…"` markup: styles come from the bundled CSS only (React's `style` prop sets CSSOM properties,
which the CSP allows). Playwright tests share one server and data directory, so the flows that change global state
(setup, import, sync) run in a fixed order as Playwright projects with dependencies.

### M8a App shell, auth, setup, import, admin settings

- [x] 1. Generated API client: `openapi-typescript` writes `web/src/api/schema.d.ts` from `docs/api/openapi.yaml`
      (`npm run gen:api`, also from `make gen`); `openapi-fetch` client sends `X-Cassetta-CSRF: 1` on every
      mutation. Tests: a typed `GET /api/session` against MSW; a POST carries the CSRF header, a GET doesn't; the
      checked-in schema equals a fresh generation (so `make check` fails when it is stale). openapi-typescript
      7.13 declares a TypeScript 5 peer; `overrides` in `web/package.json` gives it the project's TypeScript 6,
      which it runs on without error (the staleness test checks every output)
- [x] 2. TanStack Query setup and error mapping: `viewStateOf(error)` maps 401 → unauthorized, 404 → not-found, a
      network failure → offline, 409 → busy, 5xx → error with the problem's `requestId`, other 4xx → error; no retry
      on a 4xx. A test per mapping and one for the retry rule
- [x] 3. Theme tokens and the app shell: Tailwind 4, tokens as CSS variables (light and dark from
      `prefers-color-scheme`); header, nav, main landmarks and a skip link. Tests: the landmarks render; every
      Tailwind color token resolves to a `--color-*` variable defined for both schemes
- [x] 4. Router (`react-router`): `/`, `/login`, `/setup`, `/import`, `/settings`; an unknown route → the not-found
      page. Tests: each route renders its page; an unknown one renders not-found with a link home
- [x] 5. View-state components (idle, loading, success, empty, error, not-found, unauthorized, offline; busy as an
      error variant). A test per state: its text and, where it has one, its retry or sign-in action; the error shows
      the request id
- [x] 6. Login page (success, 401, 429 with Retry-After, 503) and logout; the nav shows admin links only to the
      admin. Tests: each outcome's message; logout returns to the guest view; admin pages send a guest to sign in
- [x] 7. First-run setup (LB username): the admin is sent to `/setup` until `GET /api/setup` is complete; 400 shows
      the field error, 409 (already done) goes home. Tests: each outcome. Playwright (`first-run` project, runs
      first): fresh start → sign in → setup → the empty homepage. The homepage is a placeholder until M8b: totals
      for all time, or the empty state with links to import and settings
- [x] 8. Admin settings page, LB user (read-only; changing it is M9) and the page's skeleton. Tests: loading
      (skeleton), success, error, unauthorized
- [x] 9. Skeleton geometry harness (Playwright): with the API held back, every `[data-skeleton]` element's bounding
      box equals the loaded element's of the same name; the settings page is its first case
- [x] 10. Admin settings: sync status (the latest runs incl. `skipped` and failed with their error class, a
      reconciliation mismatch flagged, `lbBehind` shown as info) and manual trigger (incremental or full; 409 and
      429 with Retry-After shown; a running sync polled until it ends). Tests: each run state, each trigger outcome
- [x] 11. Admin settings: sync schedule (off or every 1, 2, 3, 4, 6, 8, 12, 24 h; a 400 shows the field error).
      Tests: save, the field error
- [x] 12. Admin settings: timezone (a zone from the browser's list; 202 → "rebuilding" polled until ok or failed;
      409 while another job runs; 400 `ianaZone`). Tests: each outcome
- [x] 13. Admin settings: guest-visible timeframes (checkboxes in `TimeframeKind` order; none = guests see no
      statistics, said so). Tests: save, the empty-list notice
- [x] 14. Export import page: upload with progress (XHR: fetch has no upload progress), the report (inserted,
      duplicates, rejections per reason), errors (over 1 GiB refused before upload, 413, 415/400 `zip`, `archive`,
      `export`, 409 busy, 429, the `username-mismatch` problem with a confirm-and-retry). Tests: each outcome.
      Playwright (`import` project, after `first-run`): import an export of the fake LB user's listens → the
      homepage shows them
- [x] 15. Playwright (after the `import` project): the manual full sync from the settings page end to end against
      the fake ListenBrainz server (replaces the API-only sync test): the run shows OK, 3 fetched, 0 new (the import
      stored the same listens), reconciled 3 = 3
- [x] 16. Playwright: the error, empty and not-found pages (a 5xx shows the request id; offline)
- [x] 17. Playwright: keyboard navigation (skip link, tab order, visible focus) and axe on every M8a page, light and
      dark; reduced motion turns off transitions

### Review (M8a, 2026-12-13)

- **`/code-review`** of the branch diff: 5 findings, each fixed test first in its own commit:
  1. a stale admin session (ended by the server) couldn't sign in again: a 401 on any query or mutation now sets the
     cached session to guest (`staleSession.test.tsx`);
  2. leaving the import page during an upload kept it running and its answer dragged the admin back to
     `/import?job=N`: the page aborts the upload on unmount;
  3. a failed sign-out said nothing: the nav shows "Couldn't sign out: …";
  4. a tab or newline in `?next=` passed the prefix check (`/\t/evil.example` parses as `//evil.example`):
     `safeNext` parses the target and keeps it only if it is same-origin;
  5. a 200 whose body isn't JSON (a proxy's HTML page) showed as offline and was retried: only a request without
     an answer is a `NetworkError`.

  Where else: the other mutations use per-call `mutate` callbacks, which TanStack doesn't run after unmount, and
  every other form shows its errors.
- **`/security-review`:** no finding. One hardening applied anyway (test first): a next path that starts with two
  slashes after dot segments (`/.//evil.example`) goes home; react-router already normalised it, so not exploitable.
- **`make docker-test`:** passed (the image now carries the web bundle). **`make check`:** green on every push.
- **Screenshots** on the owner's real export (50,000 plays) with the release binary: 74 PNGs in
  `local/screenshots/` (not committed): every M8a page in light and dark, desktop and mobile, plus loading, empty,
  error, offline and the import's upload states.

### Handoff (M8a, 2026-12-13)

- **Done:** slices 1 to 17 and the review above. The web app has the shell, sign-in and sign-out, first-run setup,
  the import page (upload progress, report, every error), and the settings page (LB user read-only, sync status and
  trigger, schedule, timezone with its rebuild, guest timeframes); the homepage shows the all-time totals until M8b.
  Every view state is handled; skeletons are the real layout (Playwright geometry check); axe passes on every page
  in both schemes.
- **Checks:** `make check` green (166 web tests, 24 Playwright tests); `make docker-test` passed.
- **PR:** https://github.com/tilnp/cassetta/pull/11 (open, waiting for the owner's review).
- **Next:** the owner reviews PR #11. M8b (homepage) from main after the merge, starting with `GET /api/viewer`
  (above).
- **Open:** none.

### Restyle (owner, 2026-12-13, PR #11)

The owner asked for the UI to be reworked before the merge: the reference app's layout (vertical sidebar, page
structure) in Cassetta's own style. [docs/design.md](design.md) is the design, approved with the owner's changes
(navigation of at most five items, the same on the rail and the phone's bottom bar; sign in and out only in
Settings; Settings for guests with their display preference; Import under Settings → Data; the header holds the
logo, the navigation is its own landmark). Only iteration-1 parts are built; the rest stays in the design doc.

- [x] R1. `docs/design.md` with the owner's changes, and these slices
- [x] R2. Tokens: the new palette as `light-dark()` pairs, the root's `color-scheme` choosing one (`light dark`, or
      `light`/`dark` from `data-scheme`); `accent-soft` added; radius and float-shadow tokens. Tests: the token test
      reads each pair and checks every text pair (incl. `fg` and `accent` on `accent-soft`) in both schemes; axe
      in both schemes stays green
- [x] R3. Display preference: `src/theme.ts` reads and stores System/Light/Dark in `localStorage`, an unknown stored
      value is System, applying sets or clears `data-scheme` on the root as the app starts. Tests: read, write,
      apply, the invalid value
- [x] R4. Icons (`src/components/icons.tsx`, inline SVG, square caps): cassette, bars, sliders, tray-in, sun, moon,
      half-disc, alert, chevron-left. Test: every icon is an `aria-hidden` SVG in `currentColor`
- [x] R5. Navigation items and Settings for everyone (one slice: the nav can only drop sign-in once Settings has
      it): `/settings` is public; a guest sees Appearance (System/Light/Dark) and "Are you the owner? Sign in" and
      never requests `/api/settings`; the admin sees Appearance, the admin sections, Data (a link to Import) and
      Account (Sign out, its failure shown there). The navigation holds Home and Settings for everyone; Sign in, Sign
      out and Import leave it; Settings is active under `/import`. Tests: the guest's sections and requests; the
      admin's; the theme choice applies and persists; sign out and its failure; a 401 turns the page into the
      guest's; the navigation's items and active item; Playwright flows moved to Settings (auth, first-run, import,
      tab order, keyboard sign in and out, axe on the guest's settings)
- [x] R6. Shell visuals: `header` (banner) with the brand mark, `nav "Main"` as the rail (≥ 768 px) and the bottom
      bar on phones, icon tiles with their names as tooltips (captions on phones), the active bar. Tests: the
      landmarks (the banner holds the brand mark link, the navigation is separate); each item has its icon and
      name; Playwright: on a phone viewport the bottom bar is the `Main` navigation and stays in view
- [x] R7. Settings section index: sticky anchor links on the left (≥ 1024 px), a row of links on phones; every
      section has an `id`. Tests: the index lists exactly the viewer's sections and each link targets its section
- [x] R8. Components: buttons (primary, secondary, ghost, danger), inputs, cards, page header, view states (empty
      with icon and buttons, error with the request id chip, offline and busy in `warning` tone). Tests: the existing
      view-state and form tests stay green; the skeleton geometry check passes
- [x] R9. Pages: sign-in and setup as a centred card; Import under Settings (a "Settings / Data" back link, the
      dropzone, the progress bar); Home's stat tiles and its empty states (the admin's import and sync as buttons; a
      guest without statistics gets one empty state). Tests: the back link; the existing page tests
- [x] R10. Playwright: axe on every page in the phone viewport too, both schemes; every existing flow green
- [x] R11. Screenshots in `local/screenshots/restyle/` (not committed): admin and guest, desktop and phone, light
      and dark

#### Handoff (restyle, 2026-12-13)

- **Done:** R1 to R11. The design is `docs/design.md`; the app has the new palette (`light-dark()` tokens, the
  viewer's System/Light/Dark choice kept in the browser), its own icons, the rail (desktop) and bottom bar (phone)
  with Home and Settings, Settings for everyone (a guest: Appearance and a sign-in link; the admin: every section,
  Data with the import, Account with sign out, a sticky section index), and the restyled components and pages.
  Sign in and out left the navigation; `/settings` is no longer admin-only (the server still guards every admin
  call). The admin's sections now stack in one column with Sync last (its run history has no fixed length).
- **Checks:** `make check` green on every push (207 web tests, 37 Playwright tests, axe at desktop and phone widths
  in both schemes).
- **Screenshots:** 84 PNGs in `local/screenshots/restyle/`, the earlier set (01 to 20) on a fresh install, then the
  owner's real export (50,000 listens imported), plus 21 the guest's settings, 22 a guest when no timeframe is
  public and 23 the settings index (desktop).
- **PR:** #11, the same branch; its description doesn't mention the restyle yet.
- **Next:** the owner reviews the restyle on PR #11. Not done in this session: `/code-review` of the restyle
  commits, and updating the PR description.
- **Open:** none.

### Owner review (2026-12-13, PR #11)

The owner asked for three changes on the branch before the merge: the import inside Settings › Data, the request
id only for the admin, and clearer guest access (one control per timeframe kind, a guest heatmap toggle, a minimum
span for a guest's custom range), enforced server-side and exposed through `GET /api/viewer` for M8b. ADR-0012,
ADR-0014 and ADR-0015 are amended (2026-12-13). Each slice: its tests first, then the code, then `make check`.

- [x] O1. `timeframe.Spec.ShorterThanAMonth`: a custom range is shorter than a month when its last day comes before
      the day before the same day of the next month (that month's last day when it has no such day: from Jan 31
      the range must reach Feb 27, Feb 28 in a leap year). Test: the boundaries (Jan 1–30 short, Jan 1–31 not;
      Mar 14–Apr 12 short, Apr 13 not; Jan 31 in a common and a leap year; December into the next year; a start in
      9999-12 is always short); no other kind is ever short
- [x] O2. `SettingsStore.SetSettings`: several settings in one transaction. Tests (sqlite): both stored; a value
      that isn't JSON stores neither
- [x] O3. `period.Authorize` takes the parsed `timeframe.Spec`: a guest's custom range shorter than a month is
      `errs.ErrForbidden` (403); the admin's isn't. Tests: period (guest short, guest a month, admin short); stats
      (a guest's short custom range reads nothing); API (403 problem)
- [x] O4. The setting `guest_heatmap` (JSON bool, seeded `false`) and `period.AuthorizeHeatmap`: a guest without it
      gets 403 from `GET /api/stats/heatmap`, fail closed when it is unset or malformed; the admin always may.
      Tests: seed (default, kept), period (each case), stats (refused before anything is read), API (403)
- [x] O5. Spec first: `Settings.guestAccess {timeframes, heatmap}` replaces `guestTimeframes`, and
      `PUT /api/settings/guest-access` replaces `PUT /api/settings/guest-timeframes`, both settings stored in one
      transaction (O2). Tests: service (admin only, validation paths `/timeframes/N` and `/heatmap`, both stored,
      returned in canonical order), API (200, 400, 401 by the guard test), web schema regenerated and the card
      saving the new body
- [x] O6. Spec first: `GET /api/viewer` (security `[{}, {session: []}]`): `{timeframes, heatmap,
      customRangeMinimumMonths}`, the admin every kind, the heatmap and 0, a guest the settings and 1; no admin
      setting in it. Tests: service (each role, fail closed), API (guest, admin, 500 on an unreadable setting),
      the spec lint's mixed-operation list
- [x] O7. Web: the error view shows the request id only to the admin; a guest (or a session not known yet) sees
      the generic message alone. Tests: ViewState (guest, admin), Playwright's 5xx case as the admin and a guest
- [x] O8. Web: the guest access section: one checkbox per kind in the order all time, year, month, week, day, last
      7 / 30 / 365 days, custom range, each with its name; a hint on day, week and last 7 days that they reveal
      daily habits, on custom range that a guest's spans at least a month; a separate heatmap checkbox ("shows
      plays per day"); one save. Tests: order and hints, the saved body, the empty-list notice, a failure
- [x] O9. Web: the import inside Settings › Data (the settings page with its section index, Data marked when the
      address names it); `/import` redirects to `/settings#data`, keeping `?job=`. Tests: the Data section holds
      the upload form and follows `?job=`, the index marks Data for `#data`; `/import` and `/import?job=7`
      redirect; a guest at `/import` goes to sign in; Playwright's import flow from Settings › Data
- [x] O10. M8b notes (below): listening time, the all-time extras and what M7's API lacks for them
- [x] O12. Security review finding: a guest's custom range counts only up to today in the configured zone, so one
      that runs into the future (today alone) is 403 (`timeframe.Spec.UpTo`, `period.Authorize` takes today; test:
      `TestUpToCapsACustomRangeAtToday`, `TestAuthorizeGuestCustomRangeCountsUpToToday`,
      `TestGuestCustomRangeCountsUpToToday`)
- [x] O11. `/code-review` of the restyle and these commits, each finding fixed test first; the PR description
      updated

#### Review (owner review and restyle, 2026-12-13)

- **`/code-review`** of every commit since M8a was marked done (the restyle and O1–O10): 4 findings.
  1. An admin who signed in before setup couldn't sign out: sign-out lives only in Settings, which the setup gate
     sent to `/setup`. Settings now stays open before setup; signing in goes to setup while it isn't done (the
     first-run Playwright flow caught that follow-up).
  2. The guest's Sign in link on Settings dropped `?job=N#data`, so a followed import was lost after signing in.
     It keeps the query and hash now. Where else: the unauthorized view's link had the same bug and is fixed too;
     `RequireAdmin`'s routes (`/setup`, `/import`) carry no hash.
  3. A comment on `useIsAdmin` named the wrong caller (fixed).
  4. Streaks reveal day-level facts with the guest heatmap off. That is the owner's decision: open question 35,
     named in ADR-0014's known limits.
- **`/security-review`:** 1 finding, fixed test first (O12). A guest's custom range from today to a month ahead
  passed the one-month minimum but held only today's plays. The span now counts only up to today. The related
  case, a month-long range with only one day of plays (before the first listen, or across a gap), works like a
  month kind does; it is named under open question 34. Found sound: `Authorize`/`AuthorizeHeatmap` fail closed and
  run before any statistic is read; `PUT /api/settings/guest-access` is admin-only and checked again in the
  service; `GET /api/viewer` holds only what the viewer may use; `safeNext`; the `/import` redirect; no unsafe
  HTML.
- **`make check`:** green on every push (219 web tests, 36 Playwright tests).

#### Handoff (owner review, 2026-12-13)

- **Done:** O1 to O12.
  - **Guest access:** one checkbox per timeframe kind, with hints on day, week and the last 7 days, plus a separate
    activity-heatmap toggle (off by default). Both are stored in one write (`PUT /api/settings/guest-access`, which
    replaces `guest-timeframes`).
  - **Custom range for guests:** off by default. When on, it must span a month up to today, enforced in
    `services/period`.
  - **`GET /api/viewer`:** tells the frontend what the viewer may use.
  - **Request id:** shown only to the admin.
  - **Import:** now Settings › Data, with the section index and Data marked; `/import` redirects there.
  - **Docs:** ADR-0012, 0014 and 0015 amended. The M8b notes record listening time and the all-time extras.
- **Checks:** `make check` green (219 web tests, 36 Playwright tests).
- **PR:** https://github.com/tilnp/cassetta/pull/11, with its description updated.
- **Next:** the owner reviews PR #11; M8b from main after the merge.
- **Open:**
  - Questions 34 (custom-range differencing and sparse ranges), 35 (streaks and days active vs the heatmap
    setting) and 36 (average daily plays per calendar day or per active day).
  - The owner's note on what looked wrong in the old guest access settings came as an empty placeholder, so
    only the listed changes were made.

### Owner decisions on questions 34 to 36 (2026-12-13, PR #11)

The owner answered open questions 34 to 36 on PR #11. They are recorded in ADR-0012, ADR-0014 and the M8b notes
(first commit), then built test first.

- [x] O13. Docs: ADR-0014's amendment (a guest's custom range is whole calendar months; streak dates follow the
      heatmap setting, counts always shown; average daily plays), ADR-0012's, the digest, these slices, the M8b
      notes; questions 34 to 36 settled
- [x] O14. `timeframe.Spec.WholeMonths`: a custom range whose first day is a month's 1st and whose last day is a
      month's last day. Test: one month, several, across a year, February in a common and a leap year; a day
      short or over at either end is not; no other kind is
- [x] O15. `period.Authorize`: a guest's custom range must be whole months (403 otherwise, before anything is read);
      it replaces the one-month minimum and the cap at today (`ShorterThanAMonth`, `UpTo` and `Authorize`'s today
      removed). Tests (period, stats): whole months read, a mid-month start or end refused, the admin any range;
      a range into the future from the 1st is read like the month kind
- [x] O16. Spec first: `Viewer.customRangeWholeMonths` (true for a guest, false for the admin) replaces
      `customRangeMinimumMonths`; the settings hint "A guest's range covers whole calendar months.". Tests: the
      viewer service and handler; the guest access card
- [x] O17. Spec first: a guest's streaks without `guest_heatmap` have their lengths and null `first`/`last`
      (`stats.Streaks` asks `period.AuthorizeHeatmap`; any other error fails closed). Tests (stats, api): a guest
      with the heatmap off gets lengths without dates, with it on the dates; the admin always the dates; an unset
      `guest_heatmap` is an error for a guest
- [x] O18. `make check`, the PR description updated, the handoff

#### Handoff (owner decisions, 2026-12-13)

- **Done:** O13 to O18.
  - **Custom ranges:** a guest's custom range must be whole calendar months, enforced in `services/period`. This
    replaces the one-month minimum and its cap at today, which are removed.
  - **`GET /api/viewer`:** answers `customRangeWholeMonths`, true for a guest.
  - **Settings hint:** "A guest's range covers whole calendar months."
  - **Streaks:** a guest's have their lengths and null dates while `guest_heatmap` is off.
  - **Average daily plays:** recorded for M8b in ADR-0014 and the M8b notes.
- **`/security-review`** of these commits (87be253..ac6c4ee): no finding. Checked:
  - `WholeMonths`' edges (year 9999, `from` after `to`, Parse's bounds);
  - every stats operation passing `Authorize` before any read;
  - streak dates zeroed per request after the cache lookup, so a guest never gets an admin's cached dates;
  - fail-closed settings;
  - `GET /api/viewer` holding only what the viewer may use.
- **Checks:** `make check` green on every push.
- **PR:** https://github.com/tilnp/cassetta/pull/11, with its description updated.
- **Next:** the owner reviews PR #11; M8b from main after the merge.
- **Open:** none. The owner confirmed question 36's reading on 2026-12-13: the current period is divided by its days
  up to and including today, a past one by all its days.

### M8b Homepage (PR #12; redesign in progress, see below)

Branch `feat/m8b-homepage`, from main after PR #11's merge. Re-checked against ADR-0005/0012/0013/0014/0015/0027,
docs/design.md and the spec (2026-12-13): the client can't know "today" in the configured zone (a guest can't read
`GET /api/settings`), yet the current month, week or day and the stepper's end depend on it, so the viewer answer
gains `today` (slice 3, spec first); `Streaks` lacks the days active and the average (slice 4, spec first). The
stats block and the heatmap are all time; the picker drives the top lists (docs/design.md, Home).

#### Owner decisions (2026-12-13, at the start of M8b)

- **Search is admin-only:** no Search item for guests, no guest search API, no public-search setting (ADR-0027
  amendment). `GET /api/viewer` has no search field (dropped rather than "always false for guests": search follows
  the session's role, which the client already has). When the search API lands it keeps the spec's default admin
  security, so `TestEveryOperationIsGuarded` covers it.
- **Where a guest sees statistics:** only the overview (with its "View all" charts) and Rewind, within the scope the
  admin allows; otherwise only Settings (appearance, sign in). Any later page with statistics is admin-only unless a
  later decision says otherwise (ADR-0012 amendment). A guest's navigation: Home, Rewind (if allowed), Settings.
- **Accepted limit:** a guest who checks daily can infer daily plays from periods that grow or shift daily (current
  month or year, all time, rolling windows); no extra hints or mitigations (ADR-0012 amendment).
- **Guest access layout:** *Periods* (the timeframe checkboxes, shared by the overview and Rewind) and *Revealing
  details* (the heatmap; M10 adds its own revealing sections, each its own toggle, off by default).

#### Slices

Each slice: its tests first, then the code, the whole suite and `make check` green, commit, push.

- [x] 0. Docs: the owner decisions above in ADR-0012, ADR-0027, docs/design.md, the digest and these slices; the
      M10 and iteration-3 notes
- [x] 1. Guest access in two groups, *Periods* (hint: shared by the overview and Rewind) and *Revealing details*
      (the heatmap). Tests: `GuestAccessCard.test.tsx` finds both groups by name, the kinds in the first and the
      heatmap in the second; the saved body is unchanged
- [x] 2. Rename `TestStatsGuestShortCustomRangeIs403` to `TestStatsGuestCustomRangeOfPartMonthsIs403` (the
      whole-month rule; its comment too). Done when `go test ./internal/api` passes and the old name is gone
- [x] 3. Spec first: `Viewer.today` (the configured zone's local date, for both roles: the current period and the
      stepper's end); the viewer's description says why it has no search field. `period.Service` reads the zone
      and a clock. Tests: period (admin and guest get the zone's date
      at a clock just before and after midnight UTC in a +5:45 zone; an unset zone fails), API (the field), web
      schema regenerated
- [x] 4. Spec first: `Streaks.activeDays` and `Streaks.averageDailyPlays`, derived from the cached heatmap read (no
      new query): days with plays, and plays ÷ calendar days (ADR-0014: a past timeframe all its days, the current
      one up to and including today, all time from the first listen's day to today; 0 without plays). Shown to
      guests too (counts; `firstDay` is never returned). Tests (stats): a past month, the current month, a rolling
      preset, all time, no listens, a guest's equal to the admin's; API: the fields
- [x] 5. Web: `useViewer()` (fetched with the session at startup) and the timeframe model in `src/timeframes.ts`:
      parse the URL (`timeframe`, `anchor`, `from`, `to`), the default kind (month, year, all time, then the
      viewer's first), a disallowed or malformed one → the default; anchors from `today`; previous/next and the
      stepper's end; the period's label; a guest's custom range from whole months. Tests: unit tests for each rule
- [x] 6. Web: the timeframe picker: desktop segmented groups as links with `aria-current`, the stepper (native
      input to jump, next stops at the current period), the custom row (a guest's as months); on phones the native
      select with optgroups and the stepper row; the skeleton with the viewer's number of segments. Tests: the
      guest's kinds only, links, stepping, jumping, custom (admin days, guest months), the select, the skeleton
- [x] 7. Web: the all-time stats block: totals and days tiles; the listening-time button (minutes → hours → days,
      starts in minutes, name says what a press does, `aria-live`); streak dates only when given. Tests: every
      tile, the cycle and its announcement, dates present and absent, the skeleton
- [x] 8. Web: the heatmap (last 53 weeks to `today`, levels by quartile, month and weekday labels, legend; one tab
      stop, arrows/Home/End move the focused day, tooltip and live announcement). Tests: the grid's first and last
      day, levels, keyboard moves and edges, the announcement, nothing rendered when the viewer may not see it
- [x] 9. Web: the top list cards (artists and albums: lead tile + 9 rows; tracks: 10 rows; rank 1 in accent;
      initials placeholders; a track's credit list, else its artist); "Show more" (entries 11–50, skeleton rows,
      focus to row 11, "Showing 50 of N artists" announced) and "Show less"; "View all" when total > 10. Tests:
      each list, show more/less with focus and announcement, view all's link keeps the timeframe, empty and error
- [x] 10. Web: `/top/artists|albums|tracks`: the picker, tabs as links, 50 rows a page (`?page=`), the pager
      (previous, compact page list, next, "N artists"), ranks continuing. Tests: tabs, paging, a page past the end,
      the timeframe kept
- [x] 11. Web: the homepage put together: one empty state for a guest without timeframes; the stats block only
      with all time; the heatmap only when allowed; the empty homepage (no listens) with the admin's import and
      sync buttons; each region's loading, error and offline state. Tests: each viewer case, each state
- [x] 12. Playwright: guest vs admin (no admin controls for a guest; a kind the guest may not use absent from the
      picker and refused by the API; the heatmap and streak dates only with the toggle on; no periods → one empty
      state). Done in `e2e/tests/guest-access.spec.ts`, its own project between import and the shared tests (it
      changes the guest access, then puts the default back). A hidden entity can't be hidden in the browser before
      M11's edits: until then `internal/api` TestStatsThroughTheAPI and TestStatsTrackCreditForGuests plus the
      services' Leaves…Hidden…Out tests cover the guest's lists and counts; M11 adds the Playwright case.
- [x] 13. Playwright: keyboard (picker, heatmap, show more) and axe on the homepage and the full chart, both
      schemes, desktop and phone; the skeleton geometry case for the homepage. Done in `e2e/tests/home.spec.ts`
      and `a11y.spec.ts`. The geometry case found three jumps, fixed: the streak tiles' dates line (now reserved,
      empty without dates), a skeleton margin collapsing into it, and the heatmap legend's line height; while the
      viewer loads, the overview's skeleton now guesses from the role (the admin always has the heatmap) and the
      address (the stepper), and the full chart's has its tabs and card. A list card keeps its place and width,
      not its height: that follows its entries.
- [x] 14. Iteration-1 wrap-up: `make docker-test` also runs the Playwright smoke (setup → import → homepage) against
      the container started with an empty `/data`. Done: `e2e/docker/smoke.spec.ts` with its own config
      (`playwright.docker.config.ts`, the container's loopback port in `CASSETTA_DOCKER_URL`), secure cookies on;
      it turns the sync schedule off first (no real ListenBrainz). Green (22 s for the whole target).
- [x] 15. Review: `/code-review` of the branch, `/security-review` (guest visibility), each finding fixed test
      first; screenshots on the owner's real data in `local/screenshots/m8b/` (not committed); the PR. Done, below.

Review (2026-12-14). `/code-review` (high): 7 findings, 6 fixed test first (the stepper's input jumping on every
keystroke, "Show more" focus on a second press, the heatmap's active day after a new today and its tooltip
clipping, a huge page number refused by the API, custom range text not checked); the seventh (plays ÷ the all-time
average names the first listen's day) went to the owner as open question 37: accepted (ADR-0012 amendment).
`/security-review`: no finding. Full-area `bug-reviewer` (M8b closes iteration 1; M8b's own areas, fresh
contexts): pass 1, areas A (timeframes, picker, overview, stats block, viewer), B (top lists, full charts, heatmap,
guest access card), C (Go: viewer today, streaks' days and average). No critical or major finding; 10 minor
findings at confidence ≥ 50, all fixed test first (custom-range skeleton row, the viewer refreshing after midnight,
a zone change and on focus, a 401 dropping the admin's cached answers, top list state per timeframe, paging keeping
focus, the singular count, the tooltip's edge weeks, clicking a heatmap day, scrolling the active day into view,
"saved" after a change); 4 below 50 left (a listen after today in the current period's average, 40; rank digits
past 9,999, 40; top-ten and 11–50 from different data versions, 35; the Next button disabled while focused, 40).
Pass 2 (the fixes): one major (a failed background viewer refetch replaced the whole page), fixed test first, and a
minor regression of an earlier fix (Save re-enabled during a save), fixed. Pass 3: no critical or major; one minor
(85: "saved" after a change during the save), fixed. The screenshots then showed two more, fixed test first: list
cards widening a phone's page with a long name, and a streak's dates spilling out of a narrow tile.

### Handoff (M8b, 2026-12-14)

- **Done:** slices 0 to 15. The overview shows the all-time stats (plays, listening time cycling minutes → hours →
  days, artists, albums, tracks; days active, average daily plays, longest and current streak), the activity
  heatmap (last 53 weeks, keyboard and tooltip), the timeframe picker (segments, a phone's select, the stepper, the
  custom row; guests get only their kinds and whole months) driving the top lists (show more, view all), and the
  full charts with tabs and a pager. `GET /api/viewer` tells the page what the viewer may use and today's date in
  the configured zone; `Streaks` gained `activeDays` and `averageDailyPlays`. Search is admin-only (ADR-0027
  amendment); guest access is Periods and Revealing details.
- **Choices made here:** the viewer has no search field (the role decides, which is cleaner than an always-false
  field); its Rewind field comes with M10's Rewind endpoint (spec first), not before; the full charts behind "View
  all" are part of the overview for guests (ADR-0012 amendment). A hidden entity can't be hidden in the browser
  before M11, so its Playwright case waits for M11 (Go tests cover it now).
- **Checks:** `make check` green (310 web tests, 64 Playwright tests); `make docker-test` green, with the new
  Playwright smoke against the container. Screenshots on the owner's data: `local/screenshots/m8b/` (104, not
  committed).
- **Notes:** one unidentified Playwright failure under a full `make check` (pushed after an immediate green rerun;
  five later full runs green; a suspected flake, see G5 of owner review 2). The commits that failed `make check` on
  their own were fixed in the history rewrite (G0): every commit passes now.
- **PR:** https://github.com/tilnp/cassetta/pull/12 (open, waiting for the owner's review).
- **Next:** the owner reviews the PR. Iteration 1 ends with M8b: a full-area review of the code outside M8b (the
  review procedure's end-of-iteration pass) could be its own unit before M9. Then M9 (backup, LB user change) from
  main after the merge.
- **Open:** none (question 37 settled).

The notes recorded before the milestone started (kept for their reasons):

- Guests' timeframe kinds (owner, 2026-12-13): `GET /api/viewer` (built in M8a's owner review, slice O6) returns
  what the current viewer may use: the timeframe kinds, the heatmap, and whether a custom range must be whole
  calendar months (`customRangeWholeMonths`, true for a guest). The picker reads it, so its skeleton has the real
  number of buttons; the homepage leaves the heatmap out when `heatmap` is false, a guest's custom range picks
  months (first and last month) rather than days, and streak dates are shown only when the API gives them.
- From the restyle (docs/design.md): the viewer answer also decides whether a guest sees Rewind once it exists
  (M10; search is admin-only, decided at the start of M8b); a guest with no timeframe kinds gets one empty state in
  place of the stats, picker and lists; on phones the picker is a native select plus a stepper row, and its
  skeleton matches that.
- **Listening time** (owner's review of PR #11, 2026-12-13) is a button that cycles minutes → hours → days on each
  press, always starting in minutes (never remembered); the new value is announced to screen readers
  (`aria-live="polite"`), and the button's name says what a press does. `Totals.durationMs` has what it needs.
- **All time also shows** days active, the longest streak and average daily plays. Average daily plays = total
  plays ÷ calendar days in the timeframe; for all time, from the first listen's local day to today (open question
  36, confirmed by the owner on 2026-12-13): a past timeframe is divided by all its days; the current one (this
  month, this year, a rolling preset) by its days up to and including today; days without plays count.
- **Guests** (open question 35) always see the counts: days active and the streak lengths (and the average). A
  streak's first and last dates are null for a guest while `guest_heatmap` is off (built in O17); the homepage
  shows a streak's dates only when the API gives them.
- **What M7's API has** (checked 2026-12-13): plays and listening time (`GET /api/stats/totals`), the longest and
  current streak (`GET /api/stats/streaks`). **Missing:** the number of days active and, for an average per
  calendar day, the first listen's day (the all-time timeframe resolves to `first: null`): slice 4 returns
  `activeDays` and the average itself (`averageDailyPlays`), never `firstDay`, which would name a single day.

### M8b redesign (owner review of PR #12, 2026-12-14)

The owner asked for the overview's layout to follow the reference screenshots (`local/design-reference/`) in
Cassetta's own style, before PR #12 merges. Re-checked against ADR-0005/0012/0014/0015 and the spec (2026-12-14):
the rolling 24 hours is a new timeframe kind (spec first); the guest top-list cap and its toggle are a new setting
and a viewer field (spec first); `guest_timeframes` stays one list, grouped in the UI (the overview's and Rewind's
kinds don't overlap). docs/design.md (Home, picker, heatmap, "Show more", guest access) and the ADR-0012/0014/0015
amendments of 2026-12-14 come first, in the first commit.

#### Slices

Each slice: its tests first, then the code, the whole suite and `make check` green, commit, push.

- [x] R1 `last-24-hours`: spec enum; `timeframe.Last24Hours` resolves to `[local_ts(now) − 86400, local_ts(now) + 1)`,
  first day = its start's, last = today. Test: `TestRangeLast24Hours` (DST spring and fall nights, a +5:45 zone),
  the stats handler accepts the kind. Done: `go test ./internal/...` green.
- [x] R2 new guest defaults: `DefaultGuestKinds` = all-time, last 365 and 30 days, year, month; `guest_heatmap`
  seeded true. Test: the seed test reads them back. Done: suite green.
- [x] R3 `guest_show_more` (default false): seeded; `GuestAccess.showMore` in the spec, read and written in the same
  transaction; malformed fails closed. Tests: settings service and handler round trip, 400 on a missing field.
- [x] R4 `services/period.TopListLimit` (admin: the spec's max; guest: 10, or 25 with show more) and
  `Viewer.topListLimit` (spec first). Tests: period unit tests for each role and setting, viewer handler.
- [x] R5 top lists clipped for guests: window `[offset, offset+limit)` clipped to the cap, `total` ≤ cap, for
  artists, releases and tracks. Tests: a guest asking 50 from 0 gets 10; offset 10 gets none; 25 with show more;
  the admin uncapped.
- [x] F1 `timeframes.ts`: the overview's kinds (Day … Year rolling, All, Custom), `last-24-hours`, default Month →
  Year → All → first; a calendar kind in the address falls back. Tests: `timeframes.test.ts`.
- [x] F2 picker: six segments, no stepper, no select; each segment's `title` names its window; custom row kept.
  Tests: `TimeframePicker.test.tsx` (segments per viewer, custom row, skeleton segment count).
- [x] F3 container: `main` 87.5 rem; every page but the overview within 75 rem; the overview's `h1` sr-only. Tests:
  `Page.test.tsx` (wide and narrow bodies, the hidden h1, main 87.5 rem).
- [x] F4 all-time stats: two inline columns (minutes button, plays, tracks, albums, artists | days active, longest
  streak + dates, average daily plays); skeleton the same columns. Tests: `StatsBlock.test.tsx`.
  The current streak moves to the heatmap's footer (F5).
- [x] F5 heatmap: weeks fitting the measured width, ending today, Mon/Wed/Fri/Sun labels, centred block, footer
  current streak + legend, skeleton sized by the same measure. Tests: `Heatmap.test.tsx` (week count for widths, no
  cell after today, labels, keyboard).
- [x] F6 top row: stats 2 : heatmap 3 from 1280 px, stats full width without the heatmap. Tests: `HomePage.test.tsx`.
- [x] F7 top lists: 5 / 5 / 10 equal-height columns 1 : 1 : 1.3, the lead cover filling, "Show more" in the header
  when `topListLimit` ≥ 25 and more exist. Tests: `TopList.test.tsx`.
- [x] F8 the top-25 modal: `?top=kind`, columns 5 | 10 | 10, phone one column, Esc/close/back, focus to the close
  button and back to Show more, loading/error/empty. Tests: `TopModal.test.tsx`.
- [x] F9 remove the "View all" pages and the `/top/:kind` route. Tests: route test (`/top/artists` is not found).
  F1, F2 and F9 landed in one commit: the overview's kinds broke the picker's and the full chart's calendar tests
  at once.
- [x] F10 guest access card: Overview periods, Rewind periods, Revealing details (heatmap, Show more), hints.
  Tests: `GuestAccessCard.test.tsx`.
- [x] F11 e2e: home, guest access, skeleton geometry, axe, keyboard, the modal (URL, back, Esc, focus), the overview
  fits 1920 × 1080 without scrolling, no sideways scroll on a phone. Done: `make check` green.
  Most landed with their slices (F4–F10); this adds the fit: with full lists the content is 1,049 px of 1,080.
- [x] F12 screenshots on the owner's data (`local/screenshots/m8b-redesign/`, next to the reference), README and
  handoff; then stop for the owner before the flake check and the history rewrite.

**Handoff (2026-12-14).** R1–R5 and F1–F12 are done and pushed, each with `make check` green; PR #12 stays open.
Screenshots (local, not committed): `local/screenshots/m8b-redesign/` (admin and guest, heatmap on and off, the
top-25 dialog, 1920 × 1080 and 390 × 844, light and dark; `compare-overview-admin` and `compare-overview-guest` put
the reference beside the redesign; script `local/screens-m8b-redesign.cjs`). The screenshots found one bug, fixed
with a test: the dialog stretched to the screen's height. Measured: the overview with full lists is 1,049 px tall
in a 1,080 px viewport (a maximized browser window, its toolbars taking part of the 1,080, scrolls a little).
The owner's review, the flake check and the history rewrite followed (owner review 2, below); the fit question
was answered there: a 1920 × 930 viewport.

#### Owner review 2 (2026-12-14)

The owner's second look at the redesign: a few layout changes, the fit in a maximized browser window, the flake
check and the history rewrite (owner's go-ahead, this unmerged branch only). Re-checked against ADR-0005 (the
skeletons keep the loaded layout) and docs/design.md; no API change.

- [x] G0 history rewrite: R2's defaults folded with the `./cmd` test that follows them, the dialog's height fix
  folded into F8's commit, the jsdom `scrollIntoView` stub moved before the first commit that calls it. Done: the
  rewritten tip's tree is the old tip's (c43985d), every commit passes `make check` on its own, pushed with
  `--force-with-lease`.
- [x] G1 the "Show more" dialog: the tracks' #1 is the lead tile with its big picture, like the artists' and albums';
  the overview's tracks keep ten equal rows. Tests: `TopModal.test.tsx` (lead tile and its skeleton for tracks, none
  in the overview's card). Done: web suite green.
- [x] G2 all-time stats order: minutes, plays, tracks, albums, artists, days active, average daily plays, longest
  streak, in DOM order. Tests: `StatsBlock.test.tsx`. Done: web suite green.
- [x] G3 desktop grids (≥ 768 px): heatmap on, 2 columns × 4 rows filled row by row; heatmap off, 4 columns × 2
  rows when the block is 56 rem wide or more, else 3 columns with the last row's two tiles in columns 2 and 3; phones
  keep the two columns 5 | 3. Tests: `StatsBlock.test.tsx` (the layout per prop), e2e `home.spec.ts` (rows and
  columns at 1920 px with and without the heatmap, at 900 px without it; the phone's 5 | 3 either way). Measured: at
  1024 px the block is 896 px (56 rem), four 200 px columns, the widest tile 157 px, so four from 1024 px.
- [x] G4 the fit: the overview with full lists fits a 1920 × 930 viewport (a maximized browser on a 1920 × 1080
  screen), 5 / 5 / 10 rows kept, by tighter spacing. Test: e2e `home.spec.ts` (content height ≤ 930 and no scroll at
  1920 × 930: admin and guest, heatmap on and off). Done: `make check` green. Spacing alone was enough: ranked rows
  56 → 48 px, the overview's cards 16 px padding and 8 px under the title, top row → picker 32 → 24 px, picker →
  lists 24 → 16 px, the stats' heading 12 → 8 px. Measured: 1,042 → 919 px with the heatmap, 959 → 847 without.
  The lead covers fill what the rows leave, so they shrank with the tracks' column (no size of their own).
- [x] G5 flake check: the one-off Playwright failure under `make check` (facbc0c's push, 2026-12-13), repeated with
  `--repeat-each=30`; fixed test-first if it fails, else recorded as a suspected flake. **Suspected flake, not
  reproduced.** The session log has only the run's summary ("1 failed, 59 passed" in the pre-push `make check` of
  "test(e2e): keyboard, axe and skeleton geometry on the overview"): the output was cut to its last lines, so the
  test's name is lost, and the rerun a minute later was green. Since the spec can't be named, the whole suite was
  repeated: `cd e2e && npx playwright test --repeat-each=30` (2026-12-14, this branch's tip): 2,078 passed; the
  only failures were the 29 repeats of `sync.spec.ts`, which needs a fresh server ("No syncs yet.", and the manual
  sync's rate limit), so it was run 30 times on its own, each on a fresh server (`for i in $(seq 30); do
  E2E_DATA_DIR=$(mktemp -d) npx playwright test tests/sync.spec.ts; done`): 30 green. The commit itself passed
  `make check` again in the history rewrite's per-commit run. To reproduce if it recurs: keep the full output (`make
  check 2>&1 | tee check.log`), then repeat the named spec with `--repeat-each=30`; the trace is kept on failure
  (`e2e/test-results/`).
- [x] G6 screenshots at 1920 × 930 (admin and guest, heatmap on and off; the dialog), the PR description, handoff.
  `make docker-test` found the container smoke still expecting 53 heatmap weeks and no heatmap for a guest (out of
  date since F5 and R2; it runs only there), fixed in "test(docker): the container smoke follows the redesign".

**Handoff (owner review 2, 2026-12-14).** G0–G6 done and pushed, each slice with `make check` green; `make
docker-test` green. The history rewrite: the rewritten tip's tree was the old tip's, and all 57 rewritten commits
pass `make check` on their own (run one by one in a separate worktree); pushed with `--force-with-lease`. The fit
needed spacing only (919 px of 930 with the heatmap, 11 px to spare). The flake is not reproduced (G5). Screenshots
(local): `local/screenshots/m8b-redesign/20-…` to `26-…` at 1920 × 930, light and dark (the admin always has the
heatmap, so the heatmap-off shots are a guest's; `25` also at 900 px, the three-column case); script
`local/screens-m8b-review2.cjs`. PR #12's description is updated. Next: the owner's review of PR #12. Open: none.

#### Owner review 3 (2026-12-15)

Three small changes to the top lists, test first. Re-checked against ADR-0005 (skeletons keep the loaded layout),
ADR-0012 (no change to what a guest sees) and docs/design.md (updated first); no API change. The art layout is
option A (owner, 2026-12-15): the text over the art on a dark bottom gradient.

- [x] H1 plays with their unit on every entry ("1,234 plays", "1 play"), rows and lead tiles, overview and dialog.
  Tests: `TopList.test.tsx` and `TopModal.test.tsx` (the unit is visible text, not `sr-only`; "1 play"). Done: web
  suite green.
- [x] H2 no rank numbers on the overview's top artists and top albums (rows and the lead tile's hidden rank); the
  top tracks keep them; the dialog keeps them on all three. Tests: `TopList.test.tsx` (no "02" in the artists' and
  albums' rows, "01" … in the tracks'), `TopModal.test.tsx` (ranks on artists' rows). Done: web suite green.
- [x] H3 square lead art, layout A: the tile is the largest square that fits (beside ten rows: min(the width, the
  height the rows leave); alone: the width, at most 24 rem), the name, sub-line and plays over a dark bottom
  gradient; the skeleton the same square. Tests: `TopList.test.tsx` (the text is inside the art's box), e2e
  `home.spec.ts` (the lead is square and the list still ends at the card's padding at 1920 × 930 on the overview;
  square in the dialog for artists and tracks; the fit tests unchanged and green). Done: `make check` green.
  Found on the way: a dialog list of five or fewer collapsed its lead's art (nothing set the column's height); the
  dialog's grid row is now at least 480 px (ten rows), a row rather than the column's `min-height`, since Chrome
  resolves the lead's container units to 0 in a column sized only by its `min-height`. Measured at 1920 × 930: the
  overview's lead 285 px square (the cards' widths 356 px), the dialog's 285 px, a three-artist dialog's 371 px.
- [x] H4 contrast measured: e2e `home.spec.ts` paints the cover white, screenshots the gradient behind the lead's
  text, and every text colour composited on its brightest pixel is ≥ 4.5 : 1 (overview and dialog, light and dark).
  Done: `make check` green. It bit twice: with the shade at 20 % (a trial) it measured 1.4 : 1, and with the real
  shade it found the text dark in the light theme: Tailwind's palette is off (ADR-0005), so `text-white` was no
  class at all and the text kept `fg`. New tokens `on-art` (white) and `art-shade` (black), the same in both
  schemes (token test). Measured: the backdrop under the text 72 / 255 over a white cover, the name 9.2 : 1, the
  sub-line and plays (85 %) 7.2 : 1. The PNG reader for the screenshots is `e2e/tests/png.ts`; it first checks the
  bare white cover reads (255, 255, 255). The lead's boxes are read once the dialog's entrance has ended (it was
  flaky mid-animation).
- [x] H5 `make docker-test`, screenshots at 1920 × 930 (`local/screenshots/m8b-redesign/27-…` on), the PR
  description, handoff.

**Handoff (owner review 3, 2026-12-15).** H1–H4 are done and pushed, each slice with `make check` green (316 web
tests, 80 Playwright tests); `make docker-test` is green. The art layout is option A, the owner's choice. The overview
still fits 1920 × 930: the square takes the lead tile's old space. Screenshots (local):
`local/screenshots/m8b-redesign/27-…` to `35-…` at 1920 × 930, light and dark: the overview, the three dialogs, the
covers painted white (`32`, `33`), and a guest's overview and dialog. Script: `local/screens-m8b-review3.cjs`. PR #12's
description is updated (through the REST API: `gh pr edit` fails on the retired Projects (classic) API). Next: the
owner's review of PR #12. Open, for the owner:
- Beside the ten rows the square is narrower than its column (285 px in 356 px), so it is left-aligned with empty
  space to its right. Centring it instead is a one-line change.
- The lead keeps its sub-line over the art (the album's artist, the track's credit) besides the name and plays.
- H4's commit, "test(e2e): …", also carries the fix it found: the `on-art`/`art-shade` tokens.

#### Owner review 4 (2026-12-15)

Fluid sizes on large screens, the lead art as wide as its column, settings as pages, the custom range beside the
picker. Re-checked against ADR-0005 (skeletons keep the loaded layout; reduced motion), ADR-0012 and ADR-0015 (a
guest keeps one settings page; the admin's sections stay admin-only, the API unchanged) and docs/design.md (updated
first); no API change. The full-width art takes priority over the fit (owner): if the overview no longer fits, the
fit tests take the new measured height, and the art and rows stay.

- [x] I1 the heatmap in rem: its cell, gap and labels' sizes in rem, the weeks that fit measured in the root's rem
  (`weeksFor(width, rootPx)`), the tooltip placed in rem. Tests: `Heatmap.test.tsx` (`weeksFor` at 16 px and at
  21.33 px gives the same weeks for a 4/3 wider card). Done: web suite green.
- [x] I2 fluid root size and rem everywhere: `html` font size `clamp(100%, 100vw / 120, 400% / 3)` (16 px to a 1920 px
  window, 21.33 px from 2560 px), the radii in rem, every arbitrary px size in the components in rem. Tests:
  `styles/units.test.ts` (the root's clamp; no arbitrary px size in any component's classes); e2e `home.spec.ts`
  (every `[data-geometry]` box at 2560 × 1300 is its 1920 × 930 box × 4/3 within 1 % or 2 px (1 px borders don't
  grow), the heatmap's weeks the same;
  the fit tests at 1920 × 930 and 2560 × 1300). Done: `make check` green.
- [x] I3 the lead art as wide as its column: the artists' and albums' #1 on the overview and every list's #1 in the
  dialog are a square as wide as their column (no fill-the-height sizing, no 24 rem cap); the tracks' ten-row
  minimum and the dialog's 480 px row go. Tests: `TopList.test.tsx` (the art box is `w-full aspect-square`, no
  container sizing), e2e `home.spec.ts` (the art's width is its column's, square, overview and dialog, a short list
  too; the fit tests take the measured height at both viewports, the overflow recorded here). Done: `make check`
  green. Measured with full lists (the fit tests now fake five albums too): with the heatmap 990.3 px at 1920 × 930
  (60 px over) and 1,318.8 px at 2560 × 1300 (19 px over); without it 918.3 px and 1,222.9 px (fits). The artists'
  and albums' cards are the row's tallest now (at 1920 px a 356 px square above four rows), the top tracks' card
  stretched to them.
- [x] I4 the custom range beside the picker: the from/to inputs and Apply to the right of the segmented control, one
  row (labels before their inputs) from 768 px; on phones the form wraps to the next row. Tests:
  `TimeframePicker.test.tsx` (the form is in the picker's row, after the nav), e2e `home.spec.ts` (at 1920 × 930 the
  inputs' row is the segments' row and the picker as tall with a custom range as without; no sideways scroll on a
  phone; the skeleton's geometry for a custom range). Done: `make check` green.
- [x] I5 settings pages and their old links (I5 and I6 of the first plan in one slice: apart, the old links and the
  import's address would have landed on the wrong page in between):
  `/settings/{appearance,timezone,guest-access,sync,schedule,data,account}` (Account: the ListenBrainz account and
  signing out; Schedule out of Sync, its own card "Sync schedule"), the index on the left as route links
  (`aria-current="page"`), `/settings` → the first section for the admin, the document title naming the section; a
  guest's every settings address is the single page (Appearance and Sign in, back to the same address); old links:
  `/settings#sync` → `/settings/sync` (each old section id, `#listenbrainz` → `/settings/account`),
  `/settings?job=N#data` → `/settings/data?job=N`, `/import?job=N` → `/settings/data?job=N`; the overview's empty state
  and the import's job address use the new paths; `SetupGate` keeps every `/settings/` page open. Tests:
  `SettingsPage.test.tsx` (each page shows its own section alone and its title; the index; old links; a guest's page
  at any section's address; unknown section not found; open before setup), `AppRoutes.test.tsx` (`/import`),
  `ImportSection.test.tsx`, `staleSession.test.tsx` and `SetupPage.test.tsx` (on the pages that load the settings),
  e2e `settings-index.spec.ts` (index, old link, each page scrolls only by its own content, short pages don't scroll
  at 1280 × 700), `skeleton.spec.ts` (each page that loads the settings), `a11y.spec.ts` (axe on every page), and
  the specs that open settings. Done: `make check` green.
- [x] I6 later polish recorded (iteration 3, under Iterations 2 and 3), the code-review note in the handoff, `make
  docker-test`, screenshots at 1920 × 930 and 2560 × 1300 (`local/screenshots/m8b-redesign/36-…` to `43-…`), the PR
  description, handoff.

**Handoff (owner review 4, 2026-12-15).** I1–I6 are done and pushed, each slice with `make check` green (347 web
tests, 117 Playwright tests); `make docker-test` is green. Screenshots (local, not committed):
`local/screenshots/m8b-redesign/36-…` to `43-…`, at 1920 × 930 and 2560 × 1300, light and dark: the admin's overview
(`37` the whole page, below the window too), the top tracks' dialog, a custom range, the Sync and Guest access
settings pages, a guest's overview and settings. Script: `local/screens-m8b-review4.cjs`. PR #12's description is
updated. Next: the owner's review of PR #12.

- **The overview no longer fits with the heatmap** (the full-width art took priority, owner): with full lists it is
  990.3 px tall at 1920 × 930 (60 px over) and 1,318.8 px at 2560 × 1300 (19 px over); without the heatmap it fits
  (918.3 and 1,222.9 px). At 1920 × 930: main's padding 32 + 32, the top row 182 (the heatmap card), 24 to the picker,
  the picker 38, 16 to the lists, the list cards 626 (the artists' 356 px square, its four rows 196, the card's
  padding, border, header and gaps 74), the footer 40. The top tracks' ten rows take 489 px, so their card has 63 px
  free under them. Owner's decision: where to save space.
- **Code review pending** for all commits since 971d632 ("docs: M8b done, PR #12", the last commit `/code-review`
  covered): the overview redesign (R1–R5, F1–F12), owner review 2 (G0–G6), plays units, rank removal, square art
  layout A, contrast tokens, fluid scaling, full-width art, settings pages, inline custom range. Run `/code-review`
  over them before PR #12 merges.
- Open, for the owner: the lead art is as wide as its column everywhere, also where the column is wide: at
  768–1279 px on the overview (two columns) and in the dialog's one column at 768–1023 px (up to about 900 px
  square). A cap there (centred) would bring back space beside the art; not done, as the rule says no space beside it.
- Found on the way: the root's clamp first read `0.8333vw` (21.3325 px at 2560 px, not 4/3); it is `100vw / 120` and
  `400% / 3` now, exact. 1 px borders don't grow, so the 2560 px layout is up to 1 % short of 4/3 (ten rows' borders:
  3 px), which the e2e scale test allows.

#### Owner review 5 (2026-12-15)

Large screens and level top lists, test first, on the reference's proportions (`local/design-reference/`, 2560 px
wide: content 1,345 px, rail 64 px, columns 392 : 392 : 509 with 57 px rows, the art six rows plus the cards'
frame difference). Re-checked against ADR-0005 (skeletons keep the loaded layout) and docs/design.md (updated first:
Scale on large screens, Ranked list rows, Lead entry, "Show more", Home); no API change. If the overview still
overflows 1920 × 930 or 2560 × 1300 after J1–J2, nothing is removed: the overflow and the options go to the owner.

- [x] J1 large screens: the root at the browser's default size at every width (no growth past 1920 px); the content
  `clamp(87.5rem, 87.5rem + (100vw − 120rem) / 8, 92.5rem)` (1,400 px at 1920 px, 1,480 px from 2560 px); so the
  rail is 64 px everywhere. Tests: `styles/units.test.ts` (the root is 100 %), `Page.test.tsx` (main and the footer
  take the content's width), e2e `home.spec.ts` replacing "4/3 larger": at 1920 × 930 and 2560 × 1300 the rail is
  64 px, main 1,400 / 1,480 px and centred beside the rail, no `[data-geometry]` box outside main's content box; the
  fit tests take the 2560 px height measured. Done: `make check` green. Measured at 2560 × 1300 with full lists:
  1,014.5 px with the heatmap, 942.5 px without (it fits; 1,318.8 and 1,222.9 px before). 1920 × 930 is unchanged.
- [x] J2 the overview's columns end level: each row exactly `--row` tall (its border inside), `--row` =
  `max(3rem, 3.59cqw)` of the lists' width, the artists' and albums' columns `6 × row + 1.5rem + 2px`, the tracks the
  rest (from 1280 px). Tests: `TopList.test.tsx` (rows and the row skeleton take `--row`), `HomePage.test.tsx` (the
  lists' grid), e2e `home.spec.ts`: the three lists' last rows end level (within 1 px) at the cards' padding at
  1920 × 930 and 2560 × 1300, artists = albums < tracks; the fit tests: fits without scrolling at both sizes (or the
  overflow recorded for the owner). Done: `make check` green. Measured with full lists: at 1920 × 930 the columns
  314 : 314 : 660 px, rows 48 px, the cards 546 px, the overview 910.0 px with the heatmap (20 px to spare; 990.3
  before) and 838.0 px without; at 2560 × 1300 331 : 331 : 706 px, rows 50.83 px, the cards 574.3 px, the overview
  938.3 px and 866.3 px. It fits both, so no overflow question for the owner.
- [x] J3 the dialog's columns end level: the first column `6 × row − 0.5rem`, the other two the rest, rows 3 rem.
  Tests: `TopModal.test.tsx` (the grid), e2e `home.spec.ts`: the three columns' last rows level (within 1 px) at
  1920 × 930 and 2560 × 1300 for each list, the lead square as wide as its column. Done: `make check` green. The
  dialog is 75 rem at both sizes: columns 280 : 416 : 416 px, each 480 px tall.
- [x] J4 `make docker-test`, screenshots at 1920 × 930 and 2560 × 1300 (overview admin and guest, the three dialogs;
  `local/screenshots/m8b-redesign/44-…` on, beside the reference), the measured sizes in docs/design.md, handoff.

**Handoff (owner review 5, 2026-12-15).** J1–J4 are done and pushed, each slice with `make check` green (121
Playwright tests); `make docker-test` is green. No API change.

- **Large screens:** the root stays at the browser's default size (no growth past 1920 px); the content grows by an
  eighth of the extra width, 1,400 px at 1920 px to 1,480 px at 2560 px (58 % of the window, was 73 %; the
  reference: 52 %), so about 500 px of margin either side; the rail is 64 px everywhere (85 px before). The overview's
  parts follow the content: the top lists' row is a container unit of the lists' width (48 px to 1,336 px of lists,
  50.8 px at 2560 px), which also sizes the lead columns; the heatmap shows as many weeks as fit. The e2e test
  "4/3 larger" is replaced by one checking the content's width, the rail, and every part inside main.
- **Level columns:** derived from the reference, whose 390 px art is six of its 57 px rows plus the difference of its
  cards' frames. Here every row is exactly one row tall (its border inside), and the artists' and albums' columns
  are six rows plus their card's frame less the 8 px under the art, so the art and four rows are as tall as ten
  rows; the tracks take the rest: 314 : 314 : 660 px at 1920 px, 331 : 331 : 706 px at 2560 px. The row height is
  the same in all three lists. The fit at 1920 × 930 leaves room for tracks' rows of up to 50 px, so per-list heights
  (taller track rows, wider lead columns) could only gain about 20 px of column width before the page scrolls. The
  dialog: 280 : 416 : 416 px, each column 480 px. e2e: the three lists' bottoms are level within 1 px, at the cards'
  padding, at both sizes, on the overview and in the dialog (all three lists).
- **Fit:** with full lists the overview fits both windows, with and without the heatmap, for the admin and a guest:
  910 px at 1920 × 930 (990 before), 938 px at 2560 × 1300. Nothing was removed, so there is no overflow question.
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/44-…` to `50-…` at 1920 × 930 and
  2560 × 1300, light and dark: the admin's overview (`44`), a guest's (`45`, the default guest access), the three
  dialogs (`46` artists, `47` albums, `48` tracks), and the reference beside the overview (`49` admin, `50` guest,
  dark). Script: `local/screens-m8b-review5.cjs`.
- **Not done:** PR #12's description isn't updated for this review (it still describes the 4/3 scale of review 4).
- **Code review pending** for all commits since 971d632 ("docs: M8b done, PR #12"), now including owner review 5:
  run `/code-review` over them before PR #12 merges.
- **Next:** the owner's review of PR #12. Open, for the owner: whether the 2560 px view should keep a little growth
  in type (now the reference's default size); the content's 58 % at 2560 px is between the reference's 52 % and the
  old 73 %.

#### Owner review 6 (2026-12-15)

The overview's columns back to the reference's proportions, the dialog sized to its own columns, test first. The
reference's layout code (read only): its top lists are a grid of `1fr 1fr 1.3fr` with 24 px gaps in a 1,336 px
row (its page `max-width` 1,400 px less 2 × 32 px padding, the same at 1920 and 2560 px), so 390 : 390 : 507 px;
every row 57 px (10 px padding, a 36 px thumbnail, a 1 px divider); the lead art as wide as its column. It has no
"Show more" dialog, so the dialog takes the same lead-to-list ratio (1 : 1.3) from the overview. Priorities (owner):
(1) proportions close to the reference (the tracks at most 1.5 × a lead column, never beyond 2), (2) columns end
level (the e2e level tests stay), (3) the fit at 1920 × 930 and 2560 × 1300; if (3) fails, nothing is dropped: the
overflow and the options go to the owner. Re-checked against ADR-0005 (skeletons keep the loaded layout) and
docs/design.md (updated in each slice); no API change.

- [x] K1 the overview's columns 1 : 1 : 1.3, level by the tracks' row height: from 1280 px a lead column is
  `(100cqw − 3rem) / 3.3` of the lists' width, the tracks the rest (1.3 ×); the artists' and albums' rows 3 rem
  (no longer growing with the width); the tracks' rows `(lead − 1.5rem − 2px + 4 × 3rem) / 10`, so their ten rows
  are as tall as the lead's art and four rows. Tests: `styles/units.test.ts` (the lead column and the tracks' row
  in the CSS), `TopList.test.tsx` (rows still take `--row`), `HomePage.test.tsx` (the grid unchanged), e2e
  `home.spec.ts`: at 1920 × 930 and 2560 × 1300 the columns 1 : 1 : 1.3 (within 1 px), the lead rows 48 px, the
  tracks' rows the derived height, the three lists end level (within 1 px) at the cards' padding; the fit tests
  (fits, or the overflow measured and recorded for the owner). Done: `make check` green. Measured with full lists:
  at 1920 × 930 390.3 : 390.3 : 507.4 px, tracks' rows 55.6 px, the overview 986.3 px with the heatmap (56 px over;
  the fit test pins that bound) and 914.3 px without; at 2560 × 1300 414.5 : 414.5 : 538.9 px, rows 58.1 px,
  1,010.5 px and 938.5 px (fits).
- [x] K2 the dialog sized to its columns, 1 : 1.3 : 1.3: from 1024 px the first column (the lead square and four
  rows) six rows less the 8 px under the art (280 px), the other two 1.3 × that (364 px), rows 48 px, the dialog as
  wide as its columns and padding (68.5 rem) and never wider than the window less 4 rem (then the two list columns
  narrow). Tests: `styles/units.test.ts`, `TopModal.test.tsx` (the grid and the dialog's width), e2e `home.spec.ts`:
  at 1920 × 1080 the columns 280 : 364 : 364 and the dialog 1,096 px; level at 1920 × 930 and 2560 × 1300 for each
  list; fits both windows. Done: `make check` green. Measured: 1,096 × 577 px, 280 : 364 : 364, at 1920 × 930 and
  2560 × 1300 (centred, no scrolling); in a 1,100 px window 1,036 px, 280 : 334 : 334; at 1,024 px 960 px,
  280 : 296 : 296, level in each.
- [x] K3 `make docker-test`, screenshots at 1920 × 930 and 2560 × 1300 (the admin's overview, the three dialogs,
  each beside the reference; `local/screenshots/m8b-redesign/51-…` on), the measured sizes in docs/design.md,
  handoff (code review still pending).

**Handoff (owner review 6, 2026-12-15).** K1–K3 are done and pushed, each slice with `make check` green (121
Playwright tests); `make docker-test` is green. No API change.

- **The reference's layout** (read only; it scales nothing: the same pixels at 1920 × 1080 and 2560 × 1440, only the
  side margins grow): the page `max-width` 1,400 px with 32 px padding, so a 1,336 px row; the top lists a grid of
  `minmax(0,1fr) minmax(0,1fr) minmax(0,1.3fr)` with 24 px gaps: 390 : 390 : 507 px. The artists' and albums' cards
  have their title above the card and the art edge to edge, `aspect-square w-full` (388 px inside the border), then
  four rows; the tracks' card is padded 20 px with its title inside, then ten rows. Every row is 57 px (10 px padding
  around a 36 px thumbnail, a 1 px divider). Nothing sizes the columns to end level: the padding and title of the
  tracks' card make up for the art being about 6.8 rows tall, so they end within 6 px (645 and 639 px).
  **It has no "Show more" dialog** (none in its code, branches, stash or build); its only large modal (settings,
  tabs) is a fixed `max-w-5xl` (1,024 px) × 80 % of the height. The dialog therefore takes the overview's ratio.
- **The overview:** 1 : 1 : 1.3 (was 1 : 1 : 2.1): 390.3 : 390.3 : 507.4 px at 1920 px, 414.5 : 414.5 : 538.9 px
  at 2560 px. Level within 1 px because the tracks' rows grow (55.6 px at 1920 px, 58.1 px at 2560 px; the
  reference's 57 px) while the artists' and albums' rows stay 48 px.
- **The dialog:** 1 : 1.3 : 1.3, 280 : 364 : 364 px with 48 px rows, the dialog 1,096 × 577 px at both sizes (was
  1,200 px with 280 : 416 : 416); level, no scrolling.
- **Open for the owner: the overview overflows 1920 × 930 with the heatmap**: 986.3 px, 56 px over (without the
  heatmap 914.3 px; at 2560 × 1300 1,010.5 px, fits). The fit test pins that bound (`OVER` in e2e `home.spec.ts`).
  Nothing was removed. Options (computed at 1920 px; the tracks' card height is set by the lead art): (a) 1 : 1 : 1.5
  (the owner's cap): 964 px, still 34 px over; (b) about 1 : 1 : 1.86, the narrowest tracks column that fits:
  930 px; (c) tighter vertical rhythm, which must save 56.3 px (main's 32 px padding top and bottom to 16: 32 px;
  the gaps around the picker 24 + 16 to 16 + 8: 16 px; the footer's 40 px to 32: 8 px; together 56 px, still
  0.3 px short, so one more pixel elsewhere); (d) 44 px lead rows (the
  reference's thumbnail is 36 px): 970 px, 40 px over, so only with (c); (e) accept a scroll at 1920 × 930 (a
  maximized window on a 1080 px screen is about 930–970 px tall).
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/51-…` to `56-…` at 1920 × 930 and
  2560 × 1300: the admin's overview (`51`, light and dark), the three dialogs (`52` artists, `53` albums, `54`
  tracks), and beside the reference (dark): `55` the overview, `56-…-{artists,albums,tracks}` each dialog (beside
  the reference's overview, as it has no dialog). Script: `local/screens-m8b-review6.cjs` (a server built from this
  branch on a copy of the screenshot data; `MEASURE=1` prints the sizes).
- **Not done:** PR #12's description (still review 4's).
- **Code review pending** for all commits since 971d632 ("docs: M8b done, PR #12"), now including owner reviews 5
  and 6: run `/code-review` over them before PR #12 merges.
- **Next:** the owner's review of PR #12 and the fit decision above.

#### Owner review 7 (2026-12-15)

The fit decided (option (e): a small scroll at 1920 × 930 with the heatmap), the footer gone into Settings › Info,
one tabbed settings layout for everyone, the dialog's columns equal, and three phone fixes; test first. Re-checked
against ADR-0005 (skeletons keep the loaded layout; reduced motion), ADR-0012 and ADR-0015 (a guest's tabs hold
nothing of the admin's, and never ask for `GET /api/settings`; the admin's sections stay admin-only, the API
unchanged), ADR-0025 (the landmarks change: no `contentinfo`) and docs/design.md (updated in each slice); no API
change.

- [x] L1 one tabbed settings layout for everyone: the admin's tabs Appearance, Account, Sync, Schedule, Timezone,
  Guest access, Data (in that order, `/settings` the first); a guest's Appearance and Sign in
  (`/settings/sign-in`: the sign-in form in the tab); a guest at an admin-only address is sent to
  `/settings/sign-in?next=` that address (its search kept), and signing in there goes back to it; the admin at
  `/settings/sign-in` goes to its `next` (else the first tab); no request for the admin's settings for a guest. The
  sign-in form is shared by `/login` and the tab. Tests: `SettingsPage.test.tsx` (each viewer's index and order;
  a guest at every admin address lands on Sign in with `next`, nothing of the admin's, no `GET /api/settings`;
  signing in on the tab goes back to `next`; the admin's sign-out and an ended session land on Sign in;
  the admin at sign-in goes to `next`), `LoginPage.test.tsx` (unchanged behaviour), e2e `settings-index.spec.ts` (a
  guest's index, an admin address → sign in → back). Done: `make check` green.
- [x] L2 Settings › Info and no footer: an Info tab last for both viewers (`/settings/info`): the app's name, its
  version (`readBootstrap().version`, "dev" in a development build), a short description, the link to the GitHub
  repository, a place for the license (R1); the footer and its `contentinfo` removed. The fit tests pin each
  overview's height (admin and guest, heatmap on and off, 1920 × 930 and 2560 × 1300, within 1 px) and keep "no
  scrolling" where it fits. Tests: `AppShell.test.tsx` (no footer), `SettingsPage.test.tsx` (Info for both, its
  version, the link), e2e `home.spec.ts` (fit), `settings-index.spec.ts` (heights without the footer). Done:
  `make check` green. Measured (admin = guest): 1920 × 930 946.3 px with the heatmap (scrolls 16 px), 874.3 px
  without; 2560 × 1300 970.5 px and 898.5 px.
- [x] L3 the settings tab bar scrolls the current tab into view (phones: a horizontal row), on a tap, a key or the
  page's load: `scrollIntoView({ block: "nearest", inline: "nearest" })`, smooth unless reduced motion. Tests:
  `SectionIndex.test.tsx` (called on the current link, `behavior` per reduced motion), e2e `settings-index.spec.ts`
  at 390 px (a tab partly out of the bar is fully inside after choosing it; a page loaded at its address shows its
  tab). Done: `make check` green.
- [x] L4 the dialog's columns 1 : 1 : 1, level by the row height: from 1024 px three equal columns of the dialog's
  body (a container), every row `(column + 0.5rem) / 6` so the square art (as wide as the column) and four rows are
  as tall as ten rows; the dialog stays 68.5 rem (at most the window less 4 rem). Tests: `styles/units.test.ts`,
  `TopModal.test.tsx` (the grid, the body a container), e2e `home.spec.ts` (equal columns, level, the rows, fits
  1920 × 930 and 2560 × 1300 without scrolling). Done: `make check` green.
- [x] L5 the dialog's one column (below 1024 px): the separator before the 6th and the 16th entry, like every other
  pair. Tests: `TopModal.test.tsx` (those rows' class), e2e `home.spec.ts` at 390 px (every row after the first has
  the same top border; none at 1920 px on a column's first row). Done: `make check` green.
- [x] L6 the all-time stats on a phone: the desktop's 2 columns × 4 rows, row by row, the longest streak bottom
  right, with and without the heatmap. Tests: e2e `home.spec.ts` at 390 px (replacing "the first five on the
  left"). Done: `make check` green. One list (`dl`) is the grid at every width now. Found on the way: in a 163 px
  column a label drops under its figure when the figure is long (the skeleton's block, or "47.8"), which the
  grid's shared rows made visible (the skeleton test failed by 20 px); so on a phone the label is always under its
  figure (e2e: each label under its figure).
- [x] L7 the listening time's figure in `accent` (owner, 2026-12-15, added to this round), no underline; still a
  real button (its name, the pointer cursor, the focus-visible ring); the accent text at least 4.5 : 1 on the page's
  background in both themes. Tests: `StatsBlock.test.tsx` (no underline, the accent class, the button's name), e2e
  `home.spec.ts` (the figure's contrast in light and dark, the cursor, the ring on keyboard focus). Done:
  `make check` green. Measured: 5.2 : 1 on `bg` in light, 8.4 : 1 in dark; on the hover's `surface-2` 4.8 and 7.0
  (a new pair in `tokens.test.ts`).
- [x] L8 the heatmap's tooltip floats above the page (owner, added to this round; as in the reference): on hover,
  on a tap (phones) or on keyboard focus, a popup over the square, not clipped by the heatmap card, kept inside the
  window; two lines: the date without the weekday ("4 Dec 2026") and the plays ("1,234 plays", "1 play"); a tap
  elsewhere or Esc closes it; the square's accessible name keeps the full information (weekday included). Tests:
  `Heatmap.test.tsx` (the two lines, singular, Esc, the accessible name), e2e `home.spec.ts` (hover, focus and tap
  show it over the square, outside the card's box where it reaches past it, inside the window at the edges; a tap
  elsewhere closes it on a phone). Done: `make check` green. The reference's mechanism (a portal to the body,
  `position: fixed` from the square's box, above unless there's no room, clamped to the window) with the
  tooltip's measured size instead of the reference's estimates; the old fixed placement table (`tipPlace`) is gone.
- [x] L9 `make docker-test`, screenshots at 1920 × 930 and 2560 × 1300 (the admin's overview, the three dialogs, a
  guest's settings tabs, the admin's Info; `local/screenshots/m8b-redesign/57-…` on), handoff (code review still
  pending). Done: `make docker-test` green on the last commit; the screenshots below. The screenshots showed the
  tooltip in the window's top-left corner for one frame under reduced motion (the global 0.01 ms transition on a
  freshly placed element), so the tooltip has `transition-none` (unit test; the e2e hover test runs with reduced
  motion).

**Handoff (owner review 7, 2026-12-15).** L1–L9 are done and pushed, each slice with `make check` green (133
Playwright tests, 376 web tests); `make docker-test` is green. No API change.

- **The fit (option (e)):** without the footer, the overview is 946.3 px at 1920 × 930 with the heatmap (scrolls
  16 px, accepted), 874.3 px without; at 2560 × 1300 970.5 and 898.5 px (fits). Admin and guest are the same. The
  four heights are pinned within 1 px (`HEIGHT` in e2e `home.spec.ts`), and "no scrolling" is checked wherever it
  fits.
- **Settings:** one tabbed layout. The admin's tabs are Appearance, Account, Sync, Schedule, Timezone, Guest
  access, Data and Info; a guest's are Appearance, Sign in and Info, each its own route. A guest at an admin-only
  route lands on `/settings/sign-in?next=…` and goes back there after signing in. A guest never requests
  `GET /api/settings` (unit and e2e). `/login` still exists and shares the form. Info shows the name, the version
  ("dev" in a development build), a short description and the repository link; the license joins in R1.
- **The dialog:** three equal columns, 336 px each in a 1,096 × 670 px dialog at both sizes. The rows are 57.3 px,
  derived from the column width, so the columns end level at any width (at 1,100 px: 316 px columns, 54 px rows).
  It fits without scrolling. On phones, the separators before the 6th and 16th entries are back.
- **Phones:** the all-time stats use the 2 × 4 grid with the longest streak at bottom right. **My choice, for
  review:** on a phone, each label sits under its figure. In a 163 px column, a long figure pushed its label under
  it anyway, so the rows were uneven and the skeleton didn't match. The settings tab bar scrolls the selected tab
  fully into view.
- **The listening time:** the figure is in `accent` with no underline and is still a button (focus ring, pointer
  cursor, name). Contrast: 5.2 : 1 (light) and 8.4 : 1 (dark) on `bg`; 4.8 and 7.0 on the hover's `surface-2`.
- **The heatmap's tooltip:** works like the reference: a portal to the body, `position: fixed`, placed from the
  square's box, above it unless there's no room, clamped to the window. It shows two lines (date without weekday,
  plays), opens on hover, focus or tap, and closes on Esc or a tap elsewhere. The square's accessible name keeps
  the weekday.
- **Screenshots** (`local/screenshots/m8b-redesign/`, light and dark at each size; script
  `local/screens-m8b-review7.cjs`): 57 admin overview, 58–60 the three dialogs, 61–63 a guest's Appearance, Sign in
  and Info, 64 the admin's Info, 65 the heatmap tooltip, 66 the overview at 390 × 844, 67–69 side by side with the
  reference.
- **Still pending:** `/code-review` (and `/security-review`: this round touches sign-in routing) on every commit
  since 971d632, reviews 5–7 included, before the merge. PR #12's description doesn't cover reviews 5–7 yet. The
  timezone no-op is recorded under Maintenance for later.
- **Next:** the owner's review of PR #12.

#### Final review before the merge (2026-12-15)

No new features, except the owner's stats order (added to this round). Each fix test first, one commit each.

- [x] M1 `/code-review` over every commit since 971d632 (the redesign, owner reviews 1–7): five findings, three
  accepted and fixed below, two recorded for the owner (open questions under the handoff).
- [x] M2 the admin's top lists page past rank 500: `period.TopListLimit` gives the admin `NoTopListCap` (the viewer
  still reports 500, one page; ADR-0012: the admin's charts are uncapped). Test: `TestAdminTopListsPagePastTheLimitMaximum`
  (offset 500 of 520: 20 entries, total 520). Done: `make check` green.
- [x] M3 the last 24 hours aren't cached (their key moved every second and pushed out entries that are read again).
  Test: `TestCacheSkipsTheLast24Hours` (the warm all-time totals survive two such reads in a 1-entry cache). Done:
  `make check` green.
- [x] M4 signing in from Settings › Sign in while setup isn't done leads to setup (the page redirected to `next` and
  unmounted the form before its setup check navigated). The page owns the login and holds the tab only at the
  address the sign-in succeeded at. Tests: `SettingsPage.test.tsx` "goes straight to setup …" (visits exactly
  Sign in, then setup) and "leads the admin on when the sign-in's next is Sign in itself" (from the second, short
  `/code-review`). Done: `make check` green.
- [x] M5 the all-time stats order (owner, final review): minutes, plays, tracks, average daily plays, artists, days
  active, albums, longest streak; the longest streak bottom right in every layout (albums starts the 3-column last
  row). Tests: `StatsBlock.test.tsx` (order, the 3-column offset on albums), e2e `home.spec.ts` (each layout's rows,
  phones included); docs/design.md. Done: `make check` green. Replaces G2's order.
- [x] M6 a short `/code-review` of M2–M5: the sign-in hold lasted while the page stayed mounted (fixed in M4's
  second test), two stale comments fixed; the rest nits.
- [x] M7 `/security-review` over 971d632..HEAD, focus on the sign-in routing (guest tabs, `?next=` and `safeNext`,
  admin-only redirects, `/login`) and on what guests can request or see: no finding.
- [x] M8 PR #12's description rewritten for the final state; `local/` cleaned (older screenshots, scripts and
  screenshot databases deleted; 57–69 and `screens-m8b-review7.cjs` kept); `make docker-test` green.

**Handoff (final review, 2026-12-15).** Both reviews are done: `/code-review` (three fixes, test first, plus the
second pass) and `/security-review` (no finding). `make check` green (378 web tests, 133 Playwright tests),
`make docker-test` green. PR #12's description matches the final state. The screenshots 57–69 predate M5's order.

- **Open questions for the owner** (not fixed: ADR-0014 decides them):
  - the average daily plays of `last-24-hours` divide by two days (the window's start day and today), as ADR-0014's
    rule for a current period reads; the UI only asks for all-time streaks. Should the 24 hours count as one day?
  - on a DST fall-back night the last 24 hours (a local wall-clock range) leave out, during the repeated hour,
    listens from its first pass (their `local_ts` lies after now's). Accept, or read `listened_at` for this kind?
- **Next:** the owner's review and merge of PR #12.

#### Owner review 8 (2026-12-15)

The stats order once more, column fill without the heatmap, and the owner's answers to the final review's two
ADR-0014 questions; test first. Re-checked against ADR-0005 (skeletons keep the loaded layout), ADR-0014 and
docs/design.md (updated in each slice); the spec's `averageDailyPlays` description changes, no schema change.

- [x] N1 the all-time stats order: minutes listened, plays, tracks, average daily plays, albums, days active,
  artists, longest streak (artists and albums swapped); the longest streak bottom right in every layout (artists
  starts the 3-column last row). Tests: `StatsBlock.test.tsx` (order, the 3-column offset on artists), e2e
  `home.spec.ts` (each layout's rows, phones included). Done: `make check` green.
- [x] N2 without the heatmap on a desktop, the stats fill column by column: 4 × 2 (minutes, plays | tracks, average |
  albums, days active | artists, longest streak: the heatmap-on layout's pairs), and the 3-column fallback 3 × 3 by
  columns (minutes, plays, tracks | average, albums, days active | an empty cell, artists, longest streak), the
  longest streak bottom right; rows keep their own height (no tile grows). Phones unchanged (2 × 4, row by row).
  Tests: `StatsBlock.test.tsx` (the grid's flow and rows, the artists' placement), e2e `home.spec.ts` (the rows at
  1920 px and 900 px; the fit tests' pinned heights unchanged). Done: `make check` green.
- [x] N3 ADR-0014: a rolling window's average daily plays divide by its length in days (the last 24 hours 1, the
  last 7, 30 and 365 days 7, 30, 365); "days so far" only for a timeframe of calendar days that includes today.
  Tests: `TestWindowDays` (timeframe), `TestStreaksAverageOverARollingWindow` (the last 24 hours over 1 day, also when
  they start yesterday; the last 30 and 365 days). Done: `make check` green; ADR-0014, the spec's description.
- [x] N4 ADR-0014: the last 24 hours on a DST fall-back night can leave out listens from the repeated hour's first
  pass (their `local_ts` lies after now's): an accepted limit, no code change. Done: ADR-0014 and the range's
  comment say so.
- [x] N5 screenshots at 1920 × 930, light (`local/screenshots/m8b-redesign/70-…` the admin's overview with the
  heatmap, `71-…` a guest's without it), `make docker-test`, PR #12's description, handoff.

**Handoff (owner review 8, 2026-12-15).** N1–N5 are done and pushed, each slice with `make check` green (378 web
tests, 133 Playwright tests); `make docker-test` is green. PR #12's description covers review 8.

- **Stats order:** minutes listened, plays, tracks, average daily plays, albums, days active, artists, longest
  streak. Beside the heatmap and on phones 2 × 4 row by row; without the heatmap on a desktop column by column:
  4 × 2 with the heatmap-on layout's pairs in its columns, or 3 × 3 with the third column's first cell empty
  (artists `row-start-2` in a column-flow grid; the longest streak follows it to the bottom right). Rows are auto,
  so the fit tests' pinned heights didn't change.
- **ADR-0014 amendment (2026-12-15):** a rolling window's average daily plays divide by its length
  (`timeframe.Kind.WindowDays`: 1, 7, 30, 365); only `last-24-hours` changed (2 days → 1), the other windows
  already ended today. "Days so far" stays for a calendar period or a custom range that includes today (custom
  ranges confirmed by the owner, 2026-12-15; open question 40). The DST fall-back limit of
  the last 24 hours is recorded as accepted (no code change). Open questions 38 and 39 settled; the digest updated.
- **Screenshots** (local, not committed): `70-admin-overview--1920x930-light.png` (heatmap on) and
  `71-guest-overview-no-heatmap--1920x930-light.png` (guest access set to heatmap off for the shot, then put back),
  on a fresh database with the owner's export imported (50,000 listens, Europe/Ljubljana; the database was deleted
  afterwards). Script: `local/screens-m8b-review8.cjs`.
- **`/code-review`** of review 8's code commits (981bdcd to 0c76bd7; owner, 2026-12-15): three findings, all nits
  in the docs, no code defect, so no failing test to write; all three fixed in one docs commit: the spec's
  `getStreaks` description no longer says `activeDays` and `averageDailyPlays` count over the same days (they
  differ for a rolling window; `make gen`); the README's `/streaks` sentence states the 2026-12-15 rule; N3 names
  its test, `TestStreaksAverageOverARollingWindow`. `make check` green.
- **Next:** the owner's review and merge of PR #12.

#### Owner review 9 (2026-12-15)

The "Show more" dialog bigger, so long names are cut less; test first. Re-checked against ADR-0005 (the skeleton keeps
the loaded layout: its rows take the same `--row`), docs/design.md (updated in each slice); no API change. Phones
unchanged.

- [x] P1 the dialog sized to the window, from 1024 px: its columns (still 1 : 1 : 1, the square art as wide as its
  column, every row `(column + 0.5rem) / 6`, so the three end level) as wide as the window's height allows with a
  2 rem margin above and below: column `0.6 × (100dvh − 4rem − header − 2.5rem) − 0.5rem`, the header a fixed
  `3.5rem + 1px`; the dialog three columns, two gaps and its padding wide, never wider than the window less 4 rem
  (then the columns narrow and stay level), never narrower than today's 68.5 rem (21 rem columns: a shorter window
  scrolls the body, as before). Tests: `styles/units.test.ts` (the formula), `TopModal.test.tsx` (the header's
  height), e2e `home.spec.ts`: at 1920 × 930 and 2560 × 1300 the columns' widths pinned, the dialog's top and bottom
  margins 32 px, equal, level, no scrolling, the art square (all three lists); a window bound by its width (1920 ×
  1200: the dialog the window less 64 px, level, fits); a short window (1280 × 700: 21 rem columns, the body
  scrolls); 1920 × 1080 updated. Done: `make check` green; the widths in docs/design.md. Measured: at 1920 × 930
  columns 453.4 px (were 336), rows 76.9 px, the dialog 1,448 × 866 px; at 2560 × 1300 columns 675.4 px, rows
  113.9 px, the dialog 2,114 × 1,236 px; level, no scrolling.
- [x] P2 names that don't fit: the single-line ellipsis, the full name (and sub-line) in `title` for the hover, the
  full text in the accessible tree; rows and the lead tile's overlaid text. Tests: `TopList.test.tsx` (a row's and a
  lead's name and sub-line: the whole text, `title` the whole text, `truncate`), e2e `home.spec.ts` (a long name in
  the dialog at 1920 × 930: cut, its `title` and the list item's aria snapshot the whole name; the lead's too).
  Done: `make check` green. Already so since the lists were first written (6eb5ad0: `title` on every name and
  sub-line, CSS `truncate`); now pinned by both tests (checked: dropping the lead's `title` fails the unit test).
  The list item's aria snapshot holds each text exactly once.
- [x] P3 `make docker-test`, `/code-review` of this round, screenshots of the three dialogs at 1920 × 930 and
  2560 × 1300 (`local/screenshots/m8b-redesign/72-…` on), PR #12's description, handoff.
  - [x] `/code-review` of 87e359b..4ce257d (P1, P2): five findings. (1, "important") the body sized with no slack
    could overflow by a rounding pixel and bring up a classic scrollbar (Firefox, fractional scaling): **dropped, no
    failing test**: Chromium with classic scrollbars shown, at 1 ×, 1.25 × and 1.5 ×, every window height from 740
    to 1,300 px at 1920 px wide: the body never scrolls (a throwaway probe, not committed); Firefox isn't installed
    for Playwright and the e2e suite is Chromium-only, so not checked there. (5) the fixed header also on phones: on
    a touch phone it was 57 px, not the 65 px it was before (the 40 px close button), against "phones unchanged":
    **fixed** test first (e2e `home.spec.ts` "the top 25 on a touch phone": 57 → 65), the fixed height only from
    1024 px. Three nits fixed: (2) docs/design.md said "never narrower than 68.5 rem", but the window less 64 px
    wins below 1,160 px; (3) the short-window test pinned 336 px columns, which holds only where the scrollbar takes
    no room (331 px with scrollbars shown, measured): it now derives them from the body's width; (4) the 1920 × 1080
    test now checks the body doesn't scroll. `make check` green.
  - [x] `make docker-test` green on the last code commit; screenshots `72`–`74`; PR #12's description.

**Handoff (owner review 9, 2026-12-15).** P1–P3 are done and pushed, each slice with `make check` green (379 web
tests, 137 Playwright tests); `make docker-test` is green. No API change; phones unchanged.

- **The dialog sized to the window:** from 1024 px its three equal columns are as wide as the window's height allows
  with 32 px above and below (the header a fixed 57 px from 1024 px). Rows are still a sixth of a column and the
  8 px under the art, so the columns end level and the body doesn't scroll. Measured with full lists:
  | Window | Columns | Rows | Dialog |
  |---|---|---|---|
  | 1920 × 930 | 453.4 px (were 336) | 76.9 px | 1,448 × 866 px |
  | 2560 × 1300 | 675.4 px (were 336) | 113.9 px | 2,114 × 1,236 px |
  | 1920 × 1080 | 543.4 px | 91.9 px | 1,718 × 1,016 px |
  | 1920 × 1200 | 589.3 px (width-bound: the window less 64 px) | 99.6 px | 1,856 × 1,093 px |

  It is at least 68.5 rem where the window allows it (21 rem columns; a window shorter than about 735 px scrolls the
  body, as before). On the owner's data, cut names and sub-lines went from 5 of 125 (336 px columns) to 1 at
  1920 × 930 and none at 2560 × 1300.
- **For the owner to look at:** at 2560 × 1300 the rows are 114 px tall around 40 px thumbnails, which follows from
  "rows derived from the column width" with equal columns. If that reads too airy, options are a cap on the column
  width (the dialog then narrower), or larger thumbnails and type in the dialog's rows.
- **Long names:** already cut with an ellipsis and their full text in `title` since the lists were first written;
  now pinned by unit and e2e tests (the aria snapshot holds each text once: the `title` adds no second reading),
  for rows and the #1 tile's overlaid text.
- **`/code-review`:** five findings (P3 above): one fixed test first (the touch phone's header), three nits fixed,
  one dropped without a failing test (Chromium only; Firefox not checked).
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/72-show-more-artists--…`, `73-…-albums--…`,
  `74-…-tracks--…`, at 1920 × 930 and 2560 × 1300, light and dark, on a fresh database with the owner's export
  imported (50,000 listens, Europe/Ljubljana; deleted afterwards). Script: `local/screens-m8b-review9.cjs` (it also
  prints the sizes and how many lines are cut).
- **Next:** the owner's review and merge of PR #12.

#### Owner review 10 (2026-12-15)

Undo review 9's "the dialog sized to the window": back to the fixed-size "Show more" dialog (1 : 1 : 1 columns, the
square #1 art as wide as its column, rows from the column width, the columns level), but about 10 % wider than the
overview's content (`max-w-content`, so 1,540 px at 1920 px, 1,628 px from 2560 px), never closer than 32 px to the
window's sides, and shrunk to fit the window's height as in review 9 where it is too tall. Long names (P2) and phones
unchanged; test first. Re-checked against ADR-0005 (the skeleton takes the same `--row`) and docs/design.md (updated
in the slice); no API change.

- [x] Q1 the dialog's width: column `max(21rem, min((1.1 × content − 5.5rem) / 3, 0.6 × (100dvh − 4rem − header −
  2.5rem) − 0.5rem))`, the dialog three columns, two gaps and its padding wide, at most the window less 4 rem (the
  columns then narrow, still level). Tests: `styles/units.test.ts` (the formula), e2e `home.spec.ts`: 1920 × 930
  (height-bound: 453.4 px columns, 32 px above and below), 2560 × 1300 (1.1 × the overview's 1,480 px content: the
  dialog 1,628 px, columns 513.3 px), 1440 × 900 (width-bound: the window less 64 px, columns 429.3 px), 1920 × 1080
  (1,540 px, columns 484 px, more than 32 px above and below); level, square art, no scrolling in each; the short
  window (1280 × 700) still 21 rem columns that scroll. Done: `make check` green; the widths in docs/design.md.
  One CSS line (`--top-column` in index.css); the fixed header (review 9, from 1024 px) stays, as the height fit
  needs it. At 1920 × 930 the height bounds it (1,540 px would be 917 px tall, 51 px more than fits), so that
  window's dialog is review 9's 1,448 × 866 px; 1,540 px needs a 981 px tall window.
- [x] Q2 `make docker-test`, screenshots of the three dialogs and the overview at 1920 × 930 and 2560 × 1300
  (`local/screenshots/m8b-redesign/75-…` on), PR #12's description, handoff.

**Handoff (owner review 10, 2026-12-15).** Q1 and Q2 are done and pushed, `make check` green (379 web tests, 137
Playwright tests), `make docker-test` green. No API change; phones and long names (P2) unchanged.

- **The dialog's size:** from 1024 px, three equal columns in a dialog 1.1 × the overview's content wide, never
  closer than 32 px to the window's edges, shrunk to fit the height (32 px above and below) where it would be too
  tall; at least 21 rem columns (a shorter window scrolls the body), as before. One CSS line, `--top-column` in
  index.css; review 9's fixed 57 px header from 1024 px stays, as the height fit needs it. Measured with full lists:
  | Window | Bound by | Columns | Rows | Dialog |
  |---|---|---|---|---|
  | 1920 × 930 | the height | 453.4 px | 76.9 px | 1,448 × 866 px |
  | 1920 × 1080 | 1.1 × content | 484 px | 82 px | 1,540 × 917 px |
  | 2560 × 1300 | 1.1 × content | 513.3 px | 86.9 px | 1,628 × 966 px |
  | 1440 × 900 | the window's width | 429.3 px | 72.9 px | 1,376 × 826 px |
- **Open question for the owner:** at 1920 × 930 the height is the limit. The 1,540 px dialog would be 917 px
  tall, 51 px over what fits with 32 px margins, so that window's dialog is the same as review 9's (1,448 px). A
  1920 px window needs 981 px of height for 1,540 px. If the owner wants 1,540 px there, the options are smaller
  margins above and below (about 6 px each), or rows that no longer derive from the column width (the columns would
  then not end level), or a shorter header or padding.
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/75-overview--…`, `76`–`78` the three
  dialogs (light and dark), and `79-overview-and-<kind>--…` each dialog next to the overview, at 1920 × 930 and
  2560 × 1300, on a fresh database with the owner's export imported (50,000 listens, Europe/Ljubljana; deleted
  afterwards). Script: `local/screens-m8b-review10.cjs`. Cut lines: 1 of 125 at 1920 × 930, none at 2560 × 1300.
- No `/code-review` was run on this round (one CSS formula and its tests).
- **Next:** the owner's review and merge of PR #12.

#### Owner review 11 (2026-12-15)

The "Show more" dialog's rows smaller and filled like the overview's: rows of about 70 px at 1920 × 930 (the
overview's track rows are 55.6 px), so columns of about 420 px (1.25 × the original 336 px) and the dialog narrower,
scaled the same way at other sizes and never wider than review 10's; and the rows' parts in the overview's
proportions. Columns 1 : 1 : 1, the square #1 art as wide as its column and the level ends stay; phones unchanged;
test first. Re-checked against ADR-0005 (the skeleton's rows take the same sizes) and docs/design.md (updated in
each slice); no API change.

Measured on the overview (the owner's data, 1920 × 930): the top tracks' rows 55.6 px with a 40 px thumbnail (0.72;
58.0 px and 0.69 at 2560 px), the artists' and albums' rows 48 px (0.83); name 14 px, sub-line and plays 13 px, rank
12 px in 20 px, gap 12 px, padding 4 px, thumbnail radius 4 px, its initials 13 px.

- [x] R1 the column 0.3 × the overview's content (`--container-content`): 420 px at 1920 px (rows 71.3 px), 444 px
  at 2560 px (rows 75.3 px), in the same rule (at most the height fit, at least 21 rem, the dialog at most the window
  less 4 rem); 0.3 × content is less than review 10's (1.1 × content − 88 px) / 3 for any content over 440 px, so
  never wider. Tests: `styles/units.test.ts` (the formula), e2e `home.spec.ts`: 1920 × 930 and 2560 × 1300 bound by
  the content (420 px, 444 px; the dialog 0.9 × content + 88 px), 1920 × 800 by the height (375.4 px), 1280 × 900 by
  the window's width (376 px); 1920 × 1080 (1,348 × 810.3 px); level, square art, no scrolling in each; the short
  window (1280 × 700) still 21 rem columns that scroll. Done: `make check` green; the sizes in docs/design.md.
  The new 1920 × 930, 2560 × 1300 and 1920 × 1080 sizes failed on review 10's CSS (checked); the height- and
  width-bound windows pass on both, as that part of the rule is unchanged.
- [x] R2 the rows filled: from 1024 px, in the dialog's columns, a square thumbnail 0.8 × the row (`--row-art`,
  between 2.5 rem and 4 rem: the owner's ~80 %; the overview's rows are 0.72 and 0.83), vertically centred, and the
  rank, name, sub-line, plays, gap, padding and initials the overview's track-row sizes × row / 56 px
  (`--row-rem`, the row clamped to 3.5–5 rem, so never smaller than the overview's); the skeleton's rows the same.
  Below 1024 px (phones) and on the overview the sizes are unchanged (the variables are set only there; the classes
  fall back to today's). Tests: `styles/units.test.ts` (the variables), `TopList.test.tsx` (the classes and their
  fallbacks), e2e `home.spec.ts`: at 1920 × 930 a dialog row 71.3 px, its thumbnail 57.1 px square and centred, name
  17.8 px, sub-line and plays 16.6 px, rank 15.3 px, gap 15.3 px; the skeleton's row the same; the overview's and a
  phone's rows unchanged (40 px, 14 px). Done: `make check` green (142 Playwright tests); docs/design.md. The
  thumbnail keeps radius `sm` (4 px). The new dialog checks failed before the change (thumbnail 40 px; the unit
  tests against the old TopList.tsx too); the overview's and the phone's pass on both.
- [x] R3 `make docker-test`, screenshots of the three dialogs next to the overview at 1920 × 930 and 2560 × 1300
  (`local/screenshots/m8b-redesign/80-…` on), cut names counted, PR #12's description, handoff.

**Handoff (owner review 11, 2026-12-15).** R1–R3 are done and pushed, `make check` green (382 web tests, 142
Playwright tests), `make docker-test` green on 9f8ca80. No API change; phones and the overview unchanged.

- **The dialog's size:** a column is 0.3 × the overview's content (one CSS line, `--top-column`): 420 px at 1920 px
  (1.25 × 336 px), 444 px from 2560 px; the height fit, the 21 rem floor and the window cap as in review 10, never
  wider than review 10. Measured with full lists:
  | Window | Bound by | Columns | Rows | Dialog |
  |---|---|---|---|---|
  | 1920 × 930 | the content | 420 px | 71.3 px | 1,348 × 810.3 px |
  | 2560 × 1300 | the content | 444 px | 75.3 px | 1,420 × 850.3 px |
  | 1920 × 800 | the height | 375.4 px | 63.9 px | 1,214.2 × 736 px |
  | 1280 × 900 | the window's width | 376 px | 64 px | 1,216 × 737 px |
- **The rows:** from 1024 px a square thumbnail 0.8 × the row (`--row-art`), centred, and every other part the
  overview's track-row size × row / 56 px (`--row-rem`, the row clamped to 56–80 px). The overview's measured ratio:
  0.72 for the top tracks' rows (55.6 px, 40 px thumbnail; 0.69 at 2560 px), 0.83 for the artists' and albums'
  (48 px); used: 0.8, the owner's target, between them. At 1920 × 930: thumbnail 57.1 px, name 17.8 px, sub-line
  and plays 16.6 px, rank 15.3 px, gap 15.3 px, padding 5.1 px; at 2560 × 1300 thumbnail 60.3 px, name 18.8 px.
- **Cut lines** (owner's data): 6 of 125 at both 1920 × 930 and 2560 × 1300 (5 names, 1 sub-line: albums 3 names,
  tracks 2 names and a sub-line, artists none); review 10 had 1 and 0.
- **For the owner to look at:** the #1 tile's overlaid text (20 px name, 13 px sub-line and plays) is unchanged, so
  its sub-line is now smaller than the rows' (16.6 px). Not changed, as it wasn't asked.
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/80-overview--…`, `81`–`83` the three
  dialogs (light and dark), `84-overview-and-<kind>--…` each dialog next to the overview, at 1920 × 930 and
  2560 × 1300, on a fresh database with the owner's export imported (50,000 listens, Europe/Ljubljana; deleted
  afterwards). Script: `local/screens-m8b-review11.cjs`.
- No `/code-review` was run on this round.
- **Next:** the owner's review and merge of PR #12.

#### Owner review 12 (2026-12-15)

The "Show more" dialog's final sizing: columns 1.18 × the original 336 px (about 396 px at 1920 × 930, rows about
66 px, still from the column width, so the square #1 art and the level ends hold), scaled from the overview's content
in the same rule (the height fit with 32 px margins, never wider than review 11's); the rows' text, gap and padding
exactly the overview's track rows' (no scaling with the row), a thumbnail of about 46 px (the overview's 40 px),
square and centred; the #1 tile's overlaid text the overview's #1 tile's. Phones unchanged; test first. Re-checked
against ADR-0005 (the skeleton's rows take the same sizes) and docs/design.md (updated in each slice); no API change.

- [x] S1 the column 1.18 × 0.24 = 0.2832 × the overview's content (0.24 × 1,400 px is the original 336 px):
  396.5 px at 1920 px (rows 67.4 px), 419.1 px at 2560 px (rows 71.2 px), the rest of the rule as in review 11
  (0.2832 < 0.3: never wider). Tests: `styles/units.test.ts` (the formula), e2e `home.spec.ts`: 1920 × 930 and
  2560 × 1300 bound by the content (the dialog 0.8496 × content + 88 px: 1,277.4 and 1,345.4 px), 1920 × 800 still by
  the height (375.4 px), 1280 × 900 by the window's width (376 px); 1920 × 1080 (1,277.4 × 771.1 px); level, square
  art, no scrolling. Done: `make check` green; the sizes in docs/design.md. The units test failed on review 11's
  formula; review 11's rows test now takes the new row (67.4 px) until S2 replaces it.
- [x] S2 the rows: from 1024 px only the thumbnail changes, a fixed 2.875 rem (46 px) square (`--row-art`), centred;
  `--row-rem` goes, so rank, name, sub-line, plays, initials, gap and padding are the overview's (12, 14, 13, 13,
  13 px, gap 12 px, padding 4 px); the skeleton's rows the same; the #1 tile's overlaid text already the overview's
  (one component), now pinned. Tests: `styles/units.test.ts` (`--row-art: 2.875rem`, no `--row-rem`),
  `TopList.test.tsx` (the overview's classes, the thumbnail's variable), e2e `home.spec.ts`: at 1920 × 930 a dialog
  row 67.4 px, the thumbnail 46 px square and centred, the text, gap and padding the overview's, the skeleton's rows
  the same; the #1 tile's name, sub-line and plays the overview's #1 tile's sizes; the overview's and a phone's rows
  unchanged. Done: `make check` green (382 web tests, 143 Playwright tests); docs/design.md. The thumbnail and
  text checks failed on review 11's rows (a 53.9 px thumbnail); the #1 tile's check passed before and after (the
  same component on both).
- [x] S3 `make docker-test`, screenshots of the three dialogs next to the overview at 1920 × 930 and 2560 × 1300
  (`local/screenshots/m8b-redesign/85-…` on), cut names counted, PR #12's description, handoff.

**Handoff (owner review 12, 2026-12-15).** S1–S3 are done and pushed, `make check` green (382 web tests, 143
Playwright tests), `make docker-test` green on 723ed5a. No API change; phones and the overview unchanged.

- **The dialog's size:** a column is 0.2832 × the overview's content (1.18 × 0.24; one CSS line, `--top-column`):
  396.5 px at 1920 px, 419.1 px from 2560 px; the height fit, the 21 rem floor and the window cap as before, never
  wider than review 11. Measured with full lists:
  | Window | Bound by | Columns | Rows | Dialog |
  |---|---|---|---|---|
  | 1920 × 930 | the content | 396.5 px | 67.4 px | 1,277.4 × 771.1 px |
  | 2560 × 1300 | the content | 419.1 px | 71.2 px | 1,345.4 × 808.9 px |
  | 1920 × 800 | the height | 375.4 px | 63.9 px | 1,214.2 × 736 px |
  | 1280 × 900 | the window's width | 376 px | 64 px | 1,216 × 737 px |
- **The rows:** the overview's track-row text, gap and padding exactly; a 46 px thumbnail (`--row-art`, the only
  dialog-specific size; 0.68 of the row at 1920 × 930, 0.65 at 2560 × 1300), square and centred; `--row-rem` is
  gone. The #1 tile's overlaid text was already the overview's #1 tile's (one component); now pinned by e2e.
- **Cut lines** (owner's data): 3 of 125 at both 1920 × 930 and 2560 × 1300, all names (albums 2, tracks 1, artists
  none); review 11 had 6, review 10 had 1 and 0.
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/85-overview--…`, `86`–`88` the three
  dialogs (light and dark), `89-overview-and-<kind>--…` each dialog next to the overview, at 1920 × 930 and
  2560 × 1300, on a fresh database with the owner's export imported (50,000 listens, Europe/Ljubljana; deleted
  afterwards). Script: `local/screens-m8b-review12.cjs`.
- **`/code-review`** of b1862d4..ababb9d (owner reviews 10–12, the dialog's sizing): three findings.
  (1, "important") where the window narrows the columns (1024 px to about 1,340 px) the rows shrink but the
  thumbnail stayed 46 px, 0.92 of a 49.8 px row at 1024 × 768: **fixed** test first (e2e `home.spec.ts` "the top
  25's rows in a 1024 px window" failed with 46 px; `styles/units.test.ts`), `--row-art: clamp(2.5rem, 0.72 ×
  row, 2.875rem)`: 0.72 of the row (the overview's top-track share), at most 46 px, never less than the overview's
  40 px; every size from 1280 × 900 up keeps 46 px (0.72 × 64 px = 46.1 px). Same pattern elsewhere: none (the
  rows' fixed text, 38.6 px of lines, still fits a 49.8 px row). Two nits fixed in docs/design.md: (2) the Modals
  section gave the dialog's 1,277.4 px as a column's width; (3) "below 1024 px (phones)" now says one column:
  tablets and phones. `make check` green (382 web tests, 144 Playwright tests).
- **Split into two PRs** (owner, 2026-12-15): GitHub's "Rebase and merge" handles at most 100 commits, and PR #12
  had 135 (GitHub reported it as "conflicts"; the commits replay onto `main` cleanly). PR #13
  (https://github.com/tilnp/cassetta/pull/13, branch `feat/m8b-homepage-part1`) holds the first 100, up to e7a54ed
  ("docs: owner review 7 done, handoff"; `make check` green on that commit in a clean worktree, 133 Playwright
  tests). PR #12 now targets that branch and shows the remaining commits (owner reviews 8–12, the code review).
- **Done:** the owner rebase-merged PR #13 (2026-12-15); `feat/m8b-homepage` was rebased onto the new `main`
  (`git rebase --onto origin/main e7a54ed`: the remaining 36 commits, the files identical to before) and
  force-pushed with `--force-with-lease` (the owner's go-ahead); PR #12 targets `main` again, rebaseable.
- **Next:** the owner rebase-merges PR #12.

## Iteration 1 review

The end-of-iteration-1 full-area review (CLAUDE.md, "Bug and code review procedure"), branch
`chore/iteration-1-review`: findings only, no fixes yet. The results follow below.

### Areas

The 18 areas with what each covers, taken from the 2026-12-18 session's reviewer prompts and checked on 2026-12-20
against the tracked files and the graphify graph (built at 761e38a; no code has changed since): every hand-written
source file is in exactly one area, except the one listed below the table. A directory means its non-test files;
A14 also includes the test files of `archtest` and `buildtest`, because their rules live there. `{a,b}` lists files.
Lines are what a reviewer reads.

| Area | Covers | Lines | Review |
|---|---|---|---|
| A1 startup, CLI, config, health | `cmd/cassetta/`, `internal/config/`, `internal/version/`, `internal/services/{health,check,setup}/`, `internal/api/{health,setup}.go` | 1,332 | done 2026-12-20 |
| A2 HTTP core | `internal/api/{accesslog,binding,clientip,handler,headers,problem,recover,requestid,router,server,spa,strictjson,validate}.go` | 1,515 | done 2026-12-20 |
| A3 HTTP handlers and the auth gate | `internal/api/{gate,imports,session,settings,stats,syncs,timezone,upload,viewer}.go` | 929 | done 2026-12-20 |
| A4 auth, passwords, sessions | `internal/services/auth/`, `internal/domain/{password,access,account}/`, `internal/ratelimit/`, `internal/persistence/sessions.go`, `internal/persistence/sqlite/sessions.go`, `internal/persistence/sqlite/queries/sessions.sql` | 999 | done 2026-12-18 |
| A5 identity keys, credits, resolution | `internal/domain/{keys,search,credits,resolve}/` | 1,281 | done 2026-12-20 |
| A6 listens, local time, timeframes, guest periods | `internal/domain/{listen,time,timeframe,errs}/` (`time/zoneinfo.zip` is generated data), `internal/services/period/` | 1,204 | done 2026-12-20 |
| A7 ingest and catalog writes | `internal/services/ingest/`, `internal/persistence/{listens,names,bulk}.go`, `internal/persistence/sqlite/{listens,names,bulk,catalog}.go`, `internal/persistence/sqlite/queries/{listens,names,catalog}.sql` | 1,630 | done 2026-12-20 |
| A8 ListenBrainz export import | `internal/lbexport/`, `internal/services/importexport/`, `internal/persistence/imports.go`, `internal/persistence/sqlite/imports.go`, `internal/persistence/sqlite/queries/imports.sql` | 1,670 | done 2026-12-20 |
| A9 sync service, job lock | `internal/services/lbsync/`, `internal/joblock/` | 1,287 | done 2026-12-20 |
| A10 outbound HTTP, LB client and fake, sync persistence | `internal/{outbound,lbclient,lbfake}/`, `internal/persistence/{syncs,staging}.go`, `internal/persistence/sqlite/{syncs,staging}.go`, `internal/persistence/sqlite/queries/{syncs,staging}.sql` | 1,573 | done 2026-12-20 |
| A11 stats | `internal/services/stats/`, `internal/persistence/stats.go`, `internal/persistence/sqlite/stats.go`, `internal/persistence/sqlite/queries/stats.sql` | 1,078 | done 2026-12-20 |
| A12 settings, timezone | `internal/services/{settings,timezone}/`, `internal/gen/tzdata/`, `internal/persistence/{settings,accounts}.go`, `internal/persistence/sqlite/{settings,accounts}.go`, `internal/persistence/sqlite/queries/{settings,accounts}.sql` | 1,042 | done 2026-12-18 |
| A13 persistence core, migrations, check, cleanup | `internal/persistence/{persistence,tx,check,cleanup}.go`, `internal/persistence/sqlite/{open,migrate,tx,store,errors,check,cleanup}.go`, `internal/persistence/sqlite/migrations/`, `internal/persistence/sqlite/queries/{check,cleanup}.sql`, `internal/persistence/sqlite/sqlc.yaml` | 1,165 | done 2026-12-20 |
| A14a lint rules | `internal/archtest/` (tests included, `testdata/` not) | 1,158 | done 2026-12-20 |
| A14b build, hooks, image, test helpers | `internal/buildtest/` (tests included, `testdata/` not), `internal/synth/`, `internal/testutil/golden/`, `Makefile`, `Dockerfile`, `.dockerignore`, `.golangci.yml`, `.githooks/`, `scripts/docker-test.sh`, `web/embed.go` | 1,295 | done 2026-12-20 |
| W1 web API layer and shell | `web/src/api/` (not `schema.d.ts`, generated), `web/src/components/`, `web/src/{main,App,AppRoutes}.tsx`, `web/src/{bootstrap,theme,format}.ts`, `web/index.html`, `web/vite.config.ts` | 1,426 | done 2026-12-18 |
| W2 web sign-in, setup, settings, import, error pages | `web/src/features/{auth,setup,settings,import,errors}/` | 1,511 | done 2026-12-20 |
| W3a web overview | `web/src/features/home/{HomePage,TimeframePicker,StatsBlock,Heatmap}.tsx`, `web/src/timeframes.ts` | 1,205 | done 2026-12-18 |
| W3b web top lists, styles, e2e config | `web/src/features/home/{TopList,TopModal}.tsx`, `web/src/styles/index.css`, `e2e/playwright.config.ts`, `e2e/playwright.docker.config.ts`, `e2e/docker/smoke.spec.ts` | 903 | done 2026-12-20 |

Files in no area:

- **Source:** `internal/bench/doc.go` (a package comment only; the rest of `internal/bench/` is tests).
- **Spec:** `docs/api/openapi.yaml`, read by A2 (validation, problem types) and A3 (the operations) as their contract.
- **Generated:** `internal/api/gen/gen.go` (config `oapi-codegen.yaml`), `internal/persistence/sqlite/sqlcgen/`,
  `web/src/api/schema.d.ts`.
- **Test code:** every other `*_test.go` and `*.test.ts(x)`, `internal/*/testdata/`, `internal/domain/*/testdata/`,
  `web/src/test/`, `e2e/tests/`.
- **Tool configuration and lockfiles:** `go.mod`, `go.sum`, `tools/go.{mod,sum}`, `web/eslint.config.js`,
  `{web,e2e}/{package.json,package-lock.json,tsconfig.json,.prettierrc.json,.prettierignore}`, `.env.example`,
  `.gitattributes`, `.gitignore`, `.graphifyignore`, `.claude/`.

A8, A7 and A10 are over the procedure's 1,500 lines (A2 and W2 by 15 lines or fewer); kept as defined on
2026-12-18. A14 (2,684 lines as first counted, 2,453 by `wc -l` on 2026-12-20) was split by package on 2026-12-20:
A14a the lint rules, A14b the rest.

### Status (2026-12-20): review complete
- Security review, whole codebase (3 scans: auth/HTTP, import/outbound/sync, SQL/stats/web): no findings at confidence ≥ 8. Below the bar: public /readyz shows when the last sync ran and whether it succeeded.
- **Bug review complete (2026-12-20): all 19 areas** (the 18 defined, A14 split into A14a and A14b) reviewed by one fresh `bug-reviewer` each, coverage manifests complete; no area over 2,000 lines, so no further split. **89 findings: 0 critical, 5 major, 84 minor**; 33 at confidence 50 or more (all 5 major and 28 minor); A4 and A12 had none. One is marked security (the A5 hidden-artist leak, major). W2's reviewer first read four of its nine ADRs only in part, then read them in full and re-checked the area (one more finding). The findings come from reading the code: none has a failing test in the repo yet (the first three A5 findings were reproduced with throwaway tests on 2026-12-20, not committed). Recorded findings met again only in new places (W2: the W3a aria finding, in the sign-in form), not in worse forms; W2's missing guest access hint is the planned docs item, not a finding. W3b's port collision finding bears on the planned pre-push worktree check.
- **Fix phase planned (2026-12-20):** 40 findings in 10 PRs (the 33 at confidence 50 or more, 5 the owner accepted
  below it, 2 the owner placed in a planned PR); the other 49 are deferred to GitHub issues in R1. See "Fix phase
  plan" below; open questions 45 to 49.

### Findings
| Area | Finding | Severity | Confidence | Fix phase |
|---|---|---|---|---|
| A1 startup, CLI, config, health | `CASSETTA_TRUSTED_PROXIES` accepts an IPv4-mapped CIDR (`::ffff:10.0.0.0/104`) that never matches, so the proxy isn't trusted and all clients share one login backoff (`internal/config/config.go:209`) **Accepted (owner, 2026-12-20)** for fixing despite its confidence | minor | 45 | `fix/startup-config` (6) |
| A1 startup, CLI, config, health | `serve` on a database migrated by a newer version (image rolled back) still seeds settings, cleans up, syncs and imports with the old SQL, only `/readyz` is 503; **Decided (owner, 2026-12-20): it refuses to start (ADR-0029)**, fix phase (`cmd/cassetta/main.go:218`) | minor | 40 | `fix/startup-config` (6) |
| A1 startup, CLI, config, health | `healthcheck` with `CASSETTA_LISTEN_ADDR=[::]:8080` dials only `[::1]`, so a container without IPv6 loopback is reported unhealthy (`cmd/cassetta/healthcheck.go:61`) | minor | 40 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A1 startup, CLI, config, health | SIGTERM during startup (e.g. in a migration) logs an error and exits 1 instead of a clean stop (`cmd/cassetta/main.go:101`) | minor | 40 | reproduced: `fix/startup-config` (6) (question 48's rule) |
| A1 startup, CLI, config, health | `serve`, `healthcheck` and `version` silently ignore extra arguments: `serve --listen-addr 127.0.0.1:9090` listens on the default address on all interfaces (`cmd/cassetta/main.go:68`; also `fakelb_e2e.go:32`) | minor | 40 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A1 startup, CLI, config, health | A client that hangs up on `/readyz` is logged as a "not ready" warning and a 503, not as an aborted request (`internal/services/health/health.go:66`) | minor | 35 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A1 startup, CLI, config, health | Ctrl-C at the `hash-password` prompt leaves the terminal without echo (`cmd/cassetta/hashpassword.go:85`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A1 startup, CLI, config, health | `hash-password` on a terminal silently cuts a password over 4,095 bytes, so the hash can be of a truncated password (`cmd/cassetta/hashpassword.go:69`) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A1 startup, CLI, config, health | `cassetta check` writes to an empty database file or one in rollback-journal mode (switches it to WAL), though it promises only to read (`cmd/cassetta/check.go:41`) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A2 HTTP core | `CONNECT host:443` gets the ServeMux's text/plain 404 and `GET *` its empty 400, not problem+json (`internal/api/router.go:17`) | minor | 90 | `fix/http-core` (5) |
| A2 HTTP core | An admin's `PUT /api/settings/guest-access` with a huge `timeframes` array (about 500,000 invalid items, under 1 MiB) costs O(n²) work and a 400 of tens of MB (`internal/api/validate.go:143`) | minor | 75 | `fix/http-core` (5) |
| A2 HTTP core | An unclean path of an operation with a path parameter (`//api/syncs/5`) gets a 400 instead of the redirect; also `/api/imports/{id}` (`internal/api/validate.go:64`) | minor | 70 | `fix/http-core` (5) |
| A2 HTTP core | The request method is logged as sent, whatever its text and length (up to about 1 MiB), without sign-in (`internal/api/accesslog.go:56`; also `problem.go:114`, `:122`, `:134`, `recover.go:28`) | minor | 50 | `fix/http-core` (5) |
| A2 HTTP core | `OPTIONS *` is answered by net/http itself: no security headers, request id or access log line (`internal/api/server.go:31`; fix together with the ServeMux finding) | minor | 45 | `fix/http-core` (5), reproduced (question 48) |
| A2 HTTP core | A malformed query (`limit=%zz`, or a `;`) is silently dropped instead of a 400 (`internal/api/validate.go:358`) | minor | 45 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A2 HTTP core | A response write that fails after it started is logged as a completed 200, not `aborted=true` (`internal/api/problem.go:119`) | minor | 35 | `fix/http-core` (5), reproduced |
| A3 HTTP handlers and the auth gate | `GET /api/settings` reads the settings before the rebuild status: while a timezone change ends, one answer can carry the old zone with `timezoneRebuild` `ok` for the new one, and the web client, which polls only while it is running, keeps the old zone (`internal/api/settings.go:24`) | minor | 55 | `fix/http-core` (5) |
| A3 HTTP handlers and the auth gate | `POST /api/syncs` with a leap second (`"from":"2026-12-31T23:59:60Z"`, also `to`) gets a 400 that names no field (`path` empty, rule `invalid`) (`internal/api/syncs.go:26`; the mapping is `binding.go:57`) | minor | 50 | `fix/http-core` (5) |
| A3 HTTP handlers and the auth gate | The API spec says the guest heatmap is off on a new installation; it is on (ADR-0014, the settings seed) (`docs/api/openapi.yaml:684`; same in the `AuthorizeHeatmap` comment in `internal/services/period/period.go`). **Decided (owner, 2026-12-20): on is right; fix the spec** (fix phase) | minor | 45 | `fix/http-core` (5) |
| A3 HTTP handlers and the auth gate | An upload refused before its body is read (400, 401, 409, 429) can lose its answer without a buffering proxy: the connection closes with unread data, or a stalled chunked body delays the answer up to 60 s; only a 413 sets `Connection: close` (`internal/api/upload.go:44`, `imports.go:25`). The delay is reproduced and fixed in `fix/import-hardening` (4) | minor | 30 | the delay: `fix/import-hardening` (4); the lost answer: `fix/http-core` (5), reproduced |
| A3 HTTP handlers and the auth gate | A JSON body that stalls (a guest's `POST /api/session` is enough) holds a shutdown up for the full 8 s, and `serve` exits 1; uploads get an immediate 503 since `fix/import-hardening` (reproduced in its review, older than it) | minor | 60 | `fix/http-core` (5) (owner, 2026-12-22) |
| A3 HTTP handlers and the auth gate | A sign-out (a guest's `DELETE /api/session` with any well-formed cookie is enough) waits for the writer without a limit: during a timezone rebuild of a very large database it holds a shutdown up for 8 s and `serve` exits 1; a sign-in with the right password too (`internal/services/auth/auth.go`, `endSession`; `login.go`). `serve` waits for such a rebuild anyway. Reproduced with a throwaway test in PR 5's re-review. **Decided (owner, 2026-12-23):** a 503 after 30 s, at once at a shutdown | minor | 65 | `fix/startup-config` (6) |
| A2 HTTP core | A refused client that sends `Connection: close` and `Expect: 100-continue` but doesn't wait for the 100 gets a connection reset after its answer; the answer arrived in 20 of 20 tries (`internal/api/body.go`) | minor | 50 | deferred: becomes a GitHub issue in R1 (no lost answer reproduced) |
| A2 HTTP core | Many guest requests for uncached statistics that queue for the read connections could outlast a shutdown: nothing cancels them (`internal/api/server.go`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A3 HTTP handlers and the auth gate | Two timezone changes that overlap can give one answer with the new zone and the older change's status (`internal/api/settings.go`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A3 HTTP handlers and the auth gate | The `job-running` problem names an upload, an import, a sync or a timezone change, but the lock can also be held by work at startup (the recount of leftover names, the timezone rules' check), so the text names jobs that aren't running (`internal/api/problem.go:60`; also `docs/api/problems.md`); the status and the advice are right | minor | 45 | deferred: becomes a GitHub issue in R1 (found in PR 10's review, below the bar) |
| A14b build, hooks, image, test helpers | Nothing checks `web/src/api/schema.d.ts` against the spec, though ADR-0004 says a stale generated file fails the gate | minor | 95 | **dropped, a false positive:** `web/src/api/schema.test.ts` does, since 2026-12-12; seen to fail on a changed spec in `fix/lint-coverage` (7) |
| A14b build, hooks, image, test helpers | `TestPrePushCleansUpAfterASignal/INT_then_INT` fails when two gates run at the same time ("calls.cleaning" doesn't appear in time); alone it passes (`internal/buildtest`) | minor | 60 | deferred: becomes a GitHub issue in R1 |
| A4 auth, passwords, sessions | A session signed in while the host clock was ahead stays valid longer than 7 days idle or 30 days by as much as the clock was ahead, once it is corrected: its stored times lie in the future (`internal/services/auth/auth.go:168`, `:181`) | minor | 35 | deferred: becomes a GitHub issue in R1 (found in PR 8's pattern search, needs verification) |
| A4 auth, passwords, sessions | Test only, flake risk: `endedWait` sleeps a fixed 100 ms and assumes that the request is waiting for the writer by then; on a busy machine it may not be. Replace the sleep with a real signal, e.g. a store wrapper that reports when the write is reached (`internal/services/auth/writer_test.go:96`; the same sleep in `login_test.go:340` and `internal/services/settings/writer_test.go:64`) | minor | – | deferred: becomes a GitHub issue in R1 (owner, 2026-12-23) |
| A4 auth, passwords, sessions | **Decided (owner, 2026-12-23): no change.** Background polls count as session activity; the 30-day absolute limit (ADR-0015) caps the session. The finding: the idle limit slides, and the web app's own polls count as activity. ADR-0015 ends a session 7 days after its last request or 30 days after the sign-in, whichever comes first, and makes no difference between a poll and a use. A visible admin tab asks for the viewer every minute (since `fix/web-session` for the session too), which moves `last_seen_at`, so the 7-day limit never ends it, only the 30-day one does; a hidden tab doesn't poll. (`internal/services/auth/auth.go:168`, `web/src/api/viewer.ts:18`, `web/src/api/session.ts`) | – | – | accepted, no change (owner, 2026-12-23) |
| A5 identity keys, credits, resolution | One listen line under 1 MiB with long `artist_names` and `mbid_mapping.artists` lists costs O(n × m) in the never-split suggestions (measured: 2,000 × 2,000 entries take 1.1 s, four times as long per doubling; minutes at the line limit) and can't be cancelled, while the import holds the job lock and the write transaction; many title feat. parts do the same; a sync response reaches the same code (`internal/domain/credits/credit.go:31`, `:36`; `split.go:81`) Planned in `fix/import-hardening` | major | 80 | `fix/import-hardening` (4) |
| A5 identity keys, credits, resolution | **Security (guest data exposure):** a guest sees a hidden artist's name in a title whose feat. part has a form `WithoutFeats` doesn't match: fullwidth brackets `（feat. X）`, `( feat. X )`, an unclosed `(feat. X`, a nested or later part `(Remix feat. X)`, no space `feat.X`, a part right after a removed one `(feat. A)feat. X`, a bracketed name `feat. (X)` (`internal/domain/keys/feat.go:11`, `:13`, `:53`; `display.go:14`) **Decided (owner, 2026-12-20): fixed in the shared parser**, so keys and credits change too, still key version 1 (ADR-0010 amendment), in `fix/a5-keys` | major | 70 | `fix/a5-keys` (1) |
| A5 identity keys, credits, resolution | A title that starts with two feat. parts, each followed by a dash, keeps the second dash: `(feat. X) - (feat. Y) - Song` gets another key than `Song`, and a guest sees `- Song`; **decided (owner, 2026-12-20): fix it, still key version 1 (ADR-0010 amendment)**, in `fix/a5-keys` (`internal/domain/keys/feat.go:128`) | minor | 80 | `fix/a5-keys` (1) |
| A5 identity keys, credits, resolution | An artist separator with a no-break space or an invisible character (`A,\u00a0B`) doesn't split (`internal/domain/credits/split.go:132`; ADR-0008 lists the separators literally, and M2's review dropped it at 25) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A6 listens, local time, timeframes, guest periods | With the heatmap off for guests, one visit can still isolate a single day by subtracting two allowed periods: on 2026-12-31 the month minus the last 30 days is the plays of 1 December, and the last 365 days against a year work the same way; with `week` also on, a month minus its whole weeks does it for past months. ADR-0012 says single days are hidden from a single visit; the API accepts the calendar kinds outside Rewind too. **Accepted, docs fix (owner, 2026-12-20):** ADR-0012 corrected (amendment 2026-12-20); a hint in the guest access settings follows (fix phase) (`internal/services/period/period.go:79`) | minor | 55 | `fix/web-views` (10) |
| A6 listens, local time, timeframes, guest periods | A `guest_timeframes` setting of JSON `null` (a hand edit or a future restore) reads as an empty list (a guest gets a 403, the viewer an empty list) instead of failing as malformed with a logged 500, as the boolean guest settings do (`internal/services/period/period.go:97`; also `internal/services/settings/read.go:72`) | minor | 35 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A6 listens, local time, timeframes, guest periods | A blank but not empty `release_artist_name` (`" "`) keeps `release_artist_names` from being used, so the release is filed under the primary artist (`internal/domain/listen/lbjson.go:130`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A6 listens, local time, timeframes, guest periods | In a zone that skipped a date (Pacific/Apia, 2011-12-30) a streak breaks across the day that never existed and averages count it; ADR-0014 doesn't mention skipped dates (`internal/domain/timeframe/spec.go:177`, used by `internal/services/stats/streaks.go`) | minor | 20 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A7 ingest and catalog writes | Import memory isn't bounded: a display-name recount loads every distinct spelling of an entity into memory, so an export with thousands of differently spelled, near 1 MiB titles of one track (about 2 GiB uncompressed, small when zipped) grows the heap with the whole import until the container is killed (`internal/services/ingest/names.go:36`, `internal/persistence/sqlite/names.go:12`; the same for releases, credited names and album artists in `queries/names.sql`, and for `ReleaseInputs` in `queries/listens.sql:48`, on a sync only) Planned in `fix/import-hardening` | major | 70 | `fix/import-hardening` (4) |
| A7 ingest and catalog writes | Every batch with a non-winning spelling of an entity recounts all its stored listens, so an import costs O(listens² / batch size) for a much-played entity with two spellings: estimated at 10 to 15 extra minutes for 1M listens of one artist, track and release, while the job lock is held; `make bench` has no spelling variants (`internal/services/ingest/names.go:31`, `:86`; similar per release in `compilation.go:17`) Planned in `fix/import-hardening` | minor | 50 | `fix/import-hardening` (4) |
| A7 ingest and catalog writes | Re-resolving a listen compares its old and new credit lists in O(n²) without checking for cancellation (100,000 names: about 5 × 10⁹ comparisons), inside the write transaction (`internal/services/ingest/ingest.go:337`) Planned in `fix/import-hardening` | minor | 20 | `fix/import-hardening` (4) |
| A7 ingest and catalog writes | A crafted batch holds the one writer for over ten seconds: about 800 listens that each credit 1,240 artists of their own fill one transaction (measured 13 to 17 s a batch, for as many batches as the export has). Reads, `/readyz` and the 409 of a second job answer at once. Every other write waits for the batch to end: signing in and out, the sync schedule and the guest access took 13.6 s and then succeeded. What fails meanwhile is the update of a session's last-seen time, given up after 1 s and logged, so each admin request while it is due takes 1 s longer; an expired session's deletion has the same limit (not measured). The recount of one name with very many long spellings is one transaction too, so it can hold the writer longer (not measured); an answer that waits over 60 s, the write timeout, is lost (`internal/services/ingest/ingest.go`, `IngestTx`; `recount.go`, `recountSome`; `internal/services/auth/auth.go`, `touchTimeout`) | minor | 100 | deferred: becomes a GitHub issue in R1 (owner, 2026-12-22; reproduced) |
| A8 ListenBrainz export import | The import's outcome shares one 30 s deadline with the `ANALYZE` before it: if `ANALYZE` uses it up (a very slow disk; 1.1 s at 1M listens on the development machine), storing the outcome fails and isn't retried, so a successful import stays `running` until the next restart marks it failed (`internal/services/importexport/job.go:71`; one root cause with the A9 finding on `lbsync/job.go:96`: the finalization timeout also covers follow-up work; fixed together in `fix/job-finalization`) | minor | 60 | `fix/job-finalization` (3) |
| A8 ListenBrainz export import | An upload cut off after 0 to 3 bytes is answered as "not a zip" (400 `zip`): a client that hung up isn't logged as an aborted request, and a half-closed one doesn't get the 400 `read` (`internal/services/importexport/upload.go:30`) | minor | 60 | `fix/import-hardening` (4) |
| A8 ListenBrainz export import | A shutdown doesn't end an upload still being received: it waits the full 8 s, cuts the connection without an answer and exits 1; ADR-0018 promises the immediate 503 only for the lock wait (`internal/services/importexport/upload.go:55`) | minor | 25 | reproduced and fixed in `fix/import-hardening` (4), slice 11 |
| A8 ListenBrainz export import | An entry name with a C1 control character (U+0080 to U+009F) is accepted, though ADR-0018 refuses control characters; no known harm, names are never used as paths or logged (`internal/lbexport/entries.go:63`) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A8 ListenBrainz export import | A process killed between the last batch and the end of `ANALYZE` leaves old statistics: importing the same export again inserts nothing and so skips `ANALYZE`, and the startup cleanup doesn't run it; charts may be slower (not measured). Since `fix/job-finalization` a normal shutdown during an import, or during the `ANALYZE` of an import or a full or range sync, does the same: it cancels `ANALYZE` (`internal/services/importexport/job.go:73`, `cleanup.go:51`) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A8 ListenBrainz export import | A panic in the warm-up, `ANALYZE` or the outcome's write after an import ends the server: only the import itself is recovered; no input that causes one is known (`internal/services/importexport/job.go:120`) | minor | 10 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A9 sync service, job lock | A successful full sync can stay `running` until the next restart marks it failed: the 30 s deadline for storing the outcome starts before the request for LB's listen-count, whose retries alone wait 30 s (a 5xx on every try, or one request LB doesn't answer). The listens are stored, but the run's outcome and counts aren't; until then `/readyz` shows the sync before it and the next incremental sync starts from an older bound. ADR-0017: the run stays ok and unreconciled (`internal/services/lbsync/job.go:96`, `:116`, `:125`; M6's review dropped only the slow-`ANALYZE` form; one root cause with the A8 finding on `importexport/job.go:71`: the finalization timeout also covers follow-up work; fixed together in `fix/job-finalization`) | major | 92 | `fix/job-finalization` (3) |
| A9 sync service, job lock | If the host clock is ahead when the server starts and is then corrected, scheduled syncs stop without a log line until the clock reaches the old time or the server restarts: the hourly clock check never plans again, against ADR-0017 ("a clock change is caught") (`internal/services/lbsync/scheduler.go:148`, `:159`; M6's review dropped it below 50) | minor | 50 | `fix/sync` (8) |
| A9 sync service, job lock | Without an import, one empty page from LB in the middle of the first sync ends it as ok, and incremental syncs never fetch the older history; only a full sync does. ADR-0017 ends a walk at an empty page, so it may be an accepted limit (`internal/services/lbsync/job.go:168`) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A9 sync service, job lock | A schedule or timezone change in the minutes after a suspended host wakes, before the hourly look at the clock, drops a scheduled sync that came due meanwhile: the change plans from now, and the next scheduled time runs (`internal/services/lbsync/scheduler.go:189`) | minor | 30 | deferred: becomes a GitHub issue in R1 (found in PR 8's review, needs verification) |
| A10 outbound HTTP, LB client and fake, sync persistence | One listen in an LB page with a lone surrogate escape, invalid UTF-8 or a duplicate member name fails the whole page as `upstream` instead of being counted as `malformed`, so every sync that reaches it fails until LB changes it (major if LB ever sends one, not checked; ADR-0017 is ambiguous: the body is also "decoded strictly") (`internal/lbclient/listens.go:47`) **Accepted (owner, 2026-12-20)** despite its confidence: skip it, log it, count it (ADR-0017 amendment) | minor | 35 | `fix/sync` (8) |
| A10 outbound HTTP, LB client and fake, sync persistence | The fake's `ListenJSON` drops the whole `mbid_mapping` when only `ArtistMBIDs` or `CAAReleaseMBID` is set, so a test of such a re-mapping would test nothing (tests and `e2e` builds only) (`internal/lbfake/lbfake.go:257`) | minor | 35 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A10 outbound HTTP, LB client and fake, sync persistence | After five 429s the last one's `X-RateLimit-Reset-In` is forgotten (unless it also says `X-RateLimit-Remaining: 0`), so a sync started right after asks again inside the window (`internal/lbclient/listens.go:102`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A10 outbound HTTP, LB client and fake, sync persistence | An `X-RateLimit-Reset-In` beyond int64, or fractional, counts as absent instead of being capped at 60 s or rounded up (`internal/lbclient/listens.go:170`) | minor | 20 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A10 outbound HTTP, LB client and fake, sync persistence | A full sync's first request has no `max_ts`; if LB reads that as "now" (not checked), stored listens dated in the future count as vanished and up to max(10, 1 %) of them are deleted (`internal/lbclient/listens.go:35`) | minor | 20 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A10 outbound HTTP, LB client and fake, sync persistence | A page over 16 MiB (1,000 listens in a row of about 17 KB each) is always asked for again at the same size, so every sync that crosses it fails; ADR-0017 sets the cap, so it may be an accepted limit (`internal/lbclient/listens.go:214`) | minor | 15 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A10 outbound HTTP, LB client and fake, sync persistence | A sync that ran ok with the host clock more than 7 days ahead counts as covering what lies between once the real time is past its start; if no sync ended ok until then and the next one fails after its first pages, incremental syncs never fetch the older rest, only a full or range sync does (`internal/persistence/sqlite/queries/syncs.sql:41`) | minor | 35 | deferred: becomes a GitHub issue in R1 (found in PR 8's review, needs verification) |
| A10 outbound HTTP, LB client and fake, sync persistence | A username of `.` or `..` isn't escaped in LB's URL path (`url.PathEscape` keeps dots), so a server that removes dot segments reads another path; likely a 404 (`internal/lbclient/listens.go:140`) | minor | 20 | deferred: becomes a GitHub issue in R1 (found in PR 8's review, needs verification) |
| A11 stats | **Guest data exposure:** a guest sees a hidden artist named inside another artist's name: `Alpha (feat. Hush)`, `Alpha [feat. Hush]` or `Alpha feat Hush` as `artist_name`, without `artist_names`, doesn't split (the separators need spaces on both sides), stays one shown artist, and its name goes out as stored in all three top lists; only titles lose feat. parts. Not covered by the A5 leak's fix. By ADR-0008 the string is one artist, which the admin can hide, so whether guests' artist names are filtered too is the owner's decision (`internal/services/stats/stats.go:243`, `:218`) **Decided (owner, 2026-12-20): split such names into separate credited artists** with the shared parser (ADR-0008 amendment), in `fix/a5-keys` | minor | 35 | `fix/a5-keys` (1) |
| A11 stats | The average daily plays of a current calendar period or a custom range that includes today count the plays of later days (a listen dated in the future) but not those days, so the average is too high (`internal/services/stats/streaks.go:88`, `:59`) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A11 stats | Top artists and top releases read the page and the total outside one transaction: while an import or sync commits in between, one answer can have a total that doesn't fit its page; admin only, the next request is right (`internal/persistence/sqlite/stats.go:29`, `:122`) | minor | 20 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A11 stats | A timezone change that commits between the read of the zone and the statistic's gives one answer with the old zone's range on the new local times; the next request is right (`internal/services/stats/stats.go:107`) | minor | 15 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A12 settings, timezone | none | — | — | — |
| A13 persistence core, migrations, check, cleanup | Removing an unused artist costs a full scan of `credits`, `tracks` and `releases` (no index on `credits.primary_artist_id`, `tracks.artist_id`, `releases.artist_id`), twice: `ArtistUsed`'s EXISTS and SQLite's RESTRICT check on the DELETE. O(unused artists × catalog size) inside the write transaction under the job lock; estimated (not measured) at seconds for a sync swap that leaves hundreds of artists unused, minutes for an account deletion of thousands; no bench deletes artists (`internal/persistence/sqlite/queries/cleanup.sql:16`, `cleanup.go:205`; `migrations/00001_init.sql:24`, `:33`, `:78`) | minor | 35 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A13 persistence core, migrations, check, cleanup | Migration 00003 drops and recreates `listens_track` without `ANALYZE`; dropping an index clears its `sqlite_stat1` rows, so on a database that had statistics the new index has only SQLite's default estimate and the planner may prefer it for short ranges and the heatmap until the next import or full sync (ADR-0003, ADR-0013); plan change not verified (`internal/persistence/sqlite/migrations/00003_listens_track_credit.sql:6`) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A14a lint rules | The layer test lists packages with `go list` without build tags, so files behind a constraint (the `e2e` files, e.g. `internal/lbclient/endpoint_e2e.go`) are ignored: an e2e-tagged file in `internal/api` importing `internal/persistence`, or in a domain package importing a service, passes; `bin/cassetta-e2e` is built and run by `make check` (ADR-0002) (`internal/archtest/archtest_test.go:37`; also `checkDomain`'s Deps, `archtest.go:87`) | minor | 85 | `fix/lint-coverage` (7) |
| A14a lint rules | `zones-only-in-domain-time` matches only the identifier `time.Local`: `t.Local()` and `time.Now().Location()` outside `internal/domain/time` use the host's zone and pass (no such use today) (ADR-0014) (`internal/archtest/fold.go:70`) | minor | 60 | `fix/lint-coverage` (7) |
| A14a lint rules | A filtered run of the layer test (`go test ./internal/archtest -run Layer`) can pass from Go's test cache after a file was changed: `go list`, a child process, reads the files. The gate uses `-count=1` (`internal/archtest/archtest_test.go`) | minor | 35 | deferred: becomes a GitHub issue in R1 (found in PR 7's review, reproduced there by hand) |
| A14a lint rules | The layer rules see direct imports only: a new package outside the four layers, e.g. `internal/shared`, could import `internal/persistence` and be imported by `internal/api`; no such package today (`internal/archtest/archtest.go`, `checkImports`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification; whether ADR-0002 forbids it is the owner's call) |
| A14a lint rules | cfcheck scans file contents only, not paths: a tracked or untracked file named with a raw Cf (a bidi override or zero-width space) passes (ADR-0023) (`internal/archtest/formatchars.go:54`) | minor | 35 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A14a lint rules | The rules scan fixed directories: the layer test lists only `./cmd/... ./internal/...`, so `web/embed.go` (package `web`, imported by `cmd/cassetta`) could import `internal/persistence/sqlite` unchecked; the fold and zone lints walk only `cmd/`, `internal/`, `web/`, so a Go package in a new top-level directory would escape them (latent) (`internal/archtest/fold.go:102`, `archtest_test.go:37`) | minor | 30 | the `web` half: `fix/lint-coverage` (7), reproduced (question 48); the new top-level directory stays deferred: a GitHub issue in R1 (needs verification) |
| A14a lint rules | cfcheck and the Go-literal check read the working tree, not the index or the commits pushed: a committed raw Cf removed only in the working tree (or a partly staged file) passes the pre-push `make check`; `RepoFiles`' doc claims commit coverage; the pre-commit hook doesn't run cfcheck (`internal/archtest/formatchars.go:83`, `goliterals.go:54`; root cause arguably in the hooks, A14b) | minor | 30 | push half: `fix/pre-push-gate` (2), reproduced by a failing test (question 48); the commit half (pre-commit runs no cfcheck) stays deferred: a GitHub issue in R1 |
| A14a lint rules | The fold lint forbids only the `x/text` packages ADR-0010 names: `x/text/collate` with `IgnoreCase`, `x/text/search` or `x/net/idna` mapping profiles derive folded comparison keys outside `internal/domain/keys` and pass; ADR-0010's list is explicit, so extending it is the owner's call (`internal/archtest/fold.go:29`) | minor | 20 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A14b build, hooks, image, test helpers | The pre-push hook runs `make check` on the working tree, not on the commits pushed: code that needs an untracked or unstaged file passes and the pushed commit doesn't build; so does `git push origin other-branch` or `HEAD~2:refs/heads/x`. The general, worse form of the A14a cfcheck finding: every check in the gate (CLAUDE.md Rules, ADR-0023, ADR-0026) (`.githooks/pre-push:10`) | major | 70 | `fix/pre-push-gate` (2) |
| A14b build, hooks, image, test helpers | The pre-commit hook builds its file list with `--name-only` without `-z` and uses it unquoted: a staged name with a space or non-ASCII characters (quoted by `core.quotePath`) is never searched for the predecessor reference, a `:(` name is read as pathspec magic and its exit 128 counts as no match; the same skips Go lint (`\.go$`) and prettier, eslint and typecheck (`^web/`), and a name like `web/--write` reaches prettier as an option; `make refcheck` at pre-push still catches the content (`.githooks/pre-commit:49`; `:53`, `:59`, `:63`, `:67`) | minor | 85 | `fix/pre-push-gate` (2) |
| A14b build, hooks, image, test helpers | A staged type change (a tracked symlink replaced by a 2 MiB binary file) skips the pre-commit hook: its file list uses `--diff-filter=ACMR` without T, so a commit of only that change exits before the size and binary loop (which does list T); with other files staged it still skips the reference, lint and prettier checks (ADR-0026) (`.githooks/pre-commit:7`) | minor | 75 | `fix/pre-push-gate` (2) |
| A14b build, hooks, image, test helpers | `docker-test.sh`'s check that `serve` refuses to start without `CASSETTA_ADMIN_PASSWORD_HASH` runs the container in the foreground with no timeout: on that very regression the server serves forever and `make docker-test` hangs instead of failing (ADR-0015, ADR-0024) (`scripts/docker-test.sh:37`) | minor | 70 | `fix/pre-push-gate` (2) |
| A14b build, hooks, image, test helpers | `make sqlc-check` doesn't see an orphaned generated file: `sqlc diff` compares only the files it would generate and `sqlc generate` deletes nothing, so after removing `queries/cleanup.sql` the stale `sqlcgen/cleanup.sql.go` still compiles, runs and passes `make check`; `TestSQLCCheckFailsWhenStale` only appends a query (ADR-0003) (`Makefile:73`, `internal/buildtest/sqlc_test.go:24`) | minor | 60 | `fix/lint-coverage` (7) |
| A14b build, hooks, image, test helpers | `web/embed.go` is never format-checked, linted or vetted: `.golangci.yml`'s formatter exclusion `web/` (an unanchored regex, which also matches any later path containing `web/` or `local/`) skips it, and lint and vet run only on `./cmd/... ./internal/...`; node_modules is skipped by golangci-lint anyway. A new form of the A14a finding on the layer test (`.golangci.yml:8`, `:13`, `:20`) | minor | 55 | `fix/lint-coverage` (7) |
| A14b build, hooks, image, test helpers | A pre-push hook test can leave its stand-in `gate.sh` running: when the test binary is killed, `t.Cleanup` doesn't run, the hook has its own process group, and the waiting loop never ends (`internal/buildtest/prepush_test.go:646`, `start` at `:326`). Found 2026-12-23: an orphan from a deleted pre-push checkout had run about 20 h | minor | 90 | `fix/lint-coverage` (7), reproduced by hand |
| A14b build, hooks, image, test helpers | The commit-msg hook doesn't check commit messages for the predecessor reference, and neither does `make refcheck` (files and paths only), though CLAUDE.md forbids it in commits (`.githooks/commit-msg:1`, `Makefile:80`) | minor | 45 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A14b build, hooks, image, test helpers | The commit-msg hook accepts any subject starting with `Merge `, `Revert `, `fixup! ` or `squash! ` without the format and 72-character checks: it goes by the text, not by a real merge or git's `Revert "…"` form, and fixup!/squash! commits can reach `main` with a rebase merge (ADR-0026) (`.githooks/commit-msg:5`) | minor | 40 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A14b build, hooks, image, test helpers | `golden.NeedsEscape` covers Pd, Pi, Pf and a few code points: U+2212 MINUS SIGN (Sm, a dash to `keys/fold.go:111`) or U+201A (Ps) is written raw into a golden table, looks like `-` or `,` in a diff and passes the no-raw check; latent until the `fix/a5-keys` re-pin adds such inputs (`internal/testutil/golden/escape.go:41`) | minor | 40 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A14b build, hooks, image, test helpers | `make refcheck` passes without scanning when git fails (no `.git`, a `safe.directory` refusal, a broken index): exit 128 inside the `if` reads as no match (`Makefile:80`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A14b build, hooks, image, test helpers | `docker-test.sh` leaves a stopped container behind when `docker cp` fails or the script is interrupted between `docker create` and `docker rm`: the cleanup trap is installed only later (`scripts/docker-test.sh:25`, `:33`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| A14b build, hooks, image, test helpers | `make check` never compiles the release configuration (default tags, `CGO_ENABLED=0`): go-test uses cgo and e2e-bin adds `-tags e2e`, so a `//go:build !cgo` file that doesn't compile passes until `make docker-test`; latent (`Makefile:43`) | minor | 20 | deferred: becomes a GitHub issue in R1 (needs verification) |
| W1 web API layer and shell | An upload that gets a 401 shows "Something went wrong" instead of the sign-in page | minor | 75 | `fix/web-session` (9) |
| W1 web API layer and shell | With / open after the session expires, the page keeps the admin view while the data turns to guest data | minor | 50 | `fix/web-session` (9) |
| W2 web sign-in, setup, settings, import, error pages | A failed full or range sync stopped by the vanished guard shows "5,000 removed" above "Failed: … nothing changed": the run's `vanished` counts the listens that would have gone (spec), but the counts line reads it as removed (ADR-0017) (`web/src/features/settings/SyncCard.tsx:48`) | minor | 70 | `fix/web-views` (10) |
| W2 web sign-in, setup, settings, import, error pages | A manual sync before setup is done (no current account, 409) says "Another job is running … Try again when it ends", which never helps; an upload's 409 for no current account or a changed account says the same of uploads (`web/src/features/settings/SyncCard.tsx:79`; also `import/ImportSection.tsx:62`) | minor | 60 | `fix/web-views` (10) |
| W2 web sign-in, setup, settings, import, error pages | "Schedule saved." stays after the admin changes the choices again without saving, so an unsaved choice reads as saved; `GuestAccessCard` clears it on a change; "Sync started." likewise stays after the run ended or failed (`web/src/features/settings/ScheduleForm.tsx:64`; also `SyncCard.tsx:131`) | minor | 60 | `fix/web-views` (10) |
| W2 web sign-in, setup, settings, import, error pages | `/login?next=%2Flogin` keeps the admin on the sign-in form after a successful sign-in: `safeNext` accepts `/login` and the mounted page's redirect is skipped once `login.isSuccess` (`web/src/features/auth/LoginPage.tsx:16`, `next.ts:4`) | minor | 50 | `fix/web-session` (9) |
| W2 web sign-in, setup, settings, import, error pages | A 400 on saving the schedule whose field error isn't `/intervalHours` (path `""`, rule `read` or `required`) shows nothing: the generic message needs an empty error list (`web/src/features/settings/ScheduleForm.tsx:25`) | minor | 45 | deferred: becomes a GitHub issue in R1 (needs verification) |
| W2 web sign-in, setup, settings, import, error pages | The sign-in error isn't linked to the password field (no `aria-invalid` or `aria-describedby`); a new place for the W3a aria finding (`web/src/features/auth/SignInForm.tsx:73`) | minor | 40 | `fix/web-views` (10) if a failing test reproduces it (owner, 2026-12-23) |
| W2 web sign-in, setup, settings, import, error pages | One failed poll of the settings during a timezone rebuild replaces the card with the error view, which stops the polling; after "Try again" the end of the rebuild isn't noticed, so statistics and the viewer aren't invalidated; a failed background refetch also drops an unsaved guest access or schedule form (`web/src/features/settings/SettingsPage.tsx:77`, `TimezoneCard.tsx:45`) | minor | 35 | `fix/web-views` (10) if a failing test reproduces it (owner, 2026-12-23) |
| W2 web sign-in, setup, settings, import, error pages | Between the sign-in's success and the setup check the form is enabled again with the password filled, so a second Enter signs in twice and leaves an extra session until it expires (`web/src/features/auth/SignInForm.tsx:50`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| W2 web sign-in, setup, settings, import, error pages | A sign-out that fails after the admin has left Settings › Account (it can wait up to 30 s for the writer) says so nowhere: the error lives in the card, though ADR-0015 has the app say that it failed; the admin view staying is the only hint (`web/src/features/settings/AccountCard.tsx:28`) | minor | 40 | deferred: becomes a GitHub issue in R1 (found in PR 9's review, needs verification) |
| W2 web sign-in, setup, settings, import, error pages | A second sign-in while the role is already the admin's (a second Enter, the finding above) drops every cached answer, but the role's object stays the same, so mounted views don't ask again: skeletons stay until something else renders, on / at most a minute (`web/src/api/session.ts`, `switchRole`) | minor | 40 | deferred: becomes a GitHub issue in R1 (found in PR 9's re-review, needs verification) |
| W2 web sign-in, setup, settings, import, error pages | The setup form, sent without a connection, waits about 3 s for the refetches that follow and then says "Something went wrong" instead of that Cassetta can't be reached (`web/src/api/setup.ts:18`, `web/src/features/setup/SetupPage.tsx:89`) | minor | 40 | deferred: becomes a GitHub issue in R1 (found in PR 10's review, below the bar) |
| W3a web overview | The heatmap tooltip stays on the hovered day while arrow keys move focus | minor | 70 | `fix/web-views` (10) |
| W3a web overview | The custom range's error message isn't linked to its fields (aria) | minor | 45 | `fix/web-views` (10) (owner, 2026-12-23) |
| W3a web overview | A guest's open custom range keeps its text when an admin signs in in another tab (or the reverse): the inputs change between months and days and show blank until filled again (`web/src/features/home/TimeframePicker.tsx:43`) | minor | 40 | deferred: becomes a GitHub issue in R1 (found in PR 10's review, below the bar) |
| W3b web top lists, styles, e2e config | The top-25 dialog closes when a press starts inside it and ends over the scrim (drag-selecting a name, dragging the scrollbar): the click lands on the `<dialog>` and counts as a scrim click (`web/src/features/home/TopModal.tsx:122`) | minor | 60 | `fix/web-views` (10) |
| W3b web top lists, styles, e2e config | Top lists never refresh while the overview stays open: their query key has neither `today` nor the generation and nothing refetches them, so a rolling timeframe keeps yesterday's window after midnight and a scheduled sync's listens don't show until a remount (ADR-0014); the same for the totals, streaks and heatmap (`web/src/features/home/TopList.tsx:78`; also `HomePage.tsx:29`) | minor | 50 | `fix/web-views` (10) |
| W3b web top lists, styles, e2e config | The e2e servers inherit the caller's environment: a `CASSETTA_ADMIN_PASSWORD_HASH_FILE` exported in the shell (e.g. after sourcing `.env`) makes `cassetta-e2e serve` refuse its config and the gate times out; `CASSETTA_TIMEZONE` changes the zone the tests assert against (`e2e/playwright.config.ts:71`) | minor | 40 | `fix/pre-push-gate` (2): reproduced by a failing test (question 48) |
| W3b web top lists, styles, e2e config | A double click on "Show more top tracks" on a wide screen (1920 px) closes the dialog it just opened: the second click lands on the new backdrop (`web/src/features/home/TopModal.tsx:122`) | minor | 35 | `fix/web-views` (10) if a failing test reproduces it (question 48) |
| W3b web top lists, styles, e2e config | The Docker smoke test checks the counts as substrings: "New listens30" or "Plays300" also pass (`e2e/docker/smoke.spec.ts:37`; also `:40`, `:53`) | minor | 30 | deferred: becomes a GitHub issue in R1 (needs verification) |
| W3b web top lists, styles, e2e config | Fixed e2e ports (18080, 18081) make two gate runs on one machine collide, e.g. the planned pre-push worktree check next to a `make check` in the main checkout; it fails loudly, never passes wrongly (`e2e/playwright.config.ts:12`) | minor | 30 | `fix/pre-push-gate` (2) |
| W3b web top lists, styles, e2e config | A cover placeholder's initials can be up to four letters (`ß` uppercases to `SS`) or half a grapheme (a flag); cosmetic, `aria-hidden` (`web/src/features/home/TopList.tsx:96`) | minor | 25 | deferred: becomes a GitHub issue in R1 (needs verification) |
| W3b web top lists, styles, e2e config | A click on the scrim closes nothing when the overview renders anew between press and release: the press is forgotten; a second click closes the dialog (`web/src/features/home/TopModal.tsx:124`) | minor | 35 | deferred: becomes a GitHub issue in R1 (found in PR 10's review, below the bar) |
| W3b web top lists, styles, e2e config | A press on the scrim that is released inside the top-25 dialog closes it (`web/src/features/home/TopModal.tsx:129`) | minor | 25 | deferred: becomes a GitHub issue in R1 (found in PR 10's review, below the bar) |

### Owner decisions (2026-12-20)

- **Single days (A6): accepted.** The "day view" is the overview's "Day" timeframe (the last 24 hours) in the guest
  timeframes setting; Rewind's "Day" period (M10) follows the same rule. Turning either off removes that timeframe for
  guests; it doesn't guarantee that a single day can't be derived by differencing periods (ADR-0012 amendment
  2026-12-20, corrected the same day).
- **Guest defaults: heatmap on, "Day" off** (both the overview's and Rewind's). Checked in the code, both match, so no
  new finding: the seed (`internal/services/settings/seed.go:33`) and the settings form's fallback turn the heatmap on;
  `timeframe.DefaultGuestKinds` (`internal/domain/timeframe/timeframe.go:34`) has neither `last-24-hours` nor `day`.
- **A newer schema (question 41): `serve` refuses to start**, with an error naming both schema versions and no
  override flag (ADR-0029).
- **The A5 dash bug (question 42): fixed now**, in one PR with the hidden-artist leak. Key version 1 stays, existing
  keys aren't recomputed and the golden table is re-pinned (ADR-0010 amendment 2026-12-20, a pre-v0.1.0 exception).
- **The exception covers every feat.-parsing fix in `fix/a5-keys`.** The hidden-artist leak (A5) is fixed in the shared
  parser, so keys, credits and display stay consistent, not as a filter for guests only (ADR-0010, second amendment of
  2026-12-20). No version bump; golden table re-pinned.
- **Feat. parts in artist names (A11, question 43): yes.** "Alpha (feat. Hush)" becomes two credited artists, through
  the same parser and under the same exception (ADR-0008 amendment 2026-12-20).
- **An undecodable LB listen (A10, confidence 35): accepted.** Skipped, logged, counted in the sync status (ADR-0017
  amendment 2026-12-20).
- **IPv4-mapped trusted proxies (A1, confidence 45): accepted** for fixing.
- **Unbracketed "feat" without a dot (question 44): never splits**, neither artist names nor titles: "Little Feat"
  and "A Feat of Strength" would be false positives. Only "feat." and the bracketed forms split; a rare real case is
  fixed with M11's edits.
- **The pre-push hook (A14b, major): CI is the real gate, later.** R1 adds it as one of its last items, just before the
  repo goes public: while the repo is private, GitHub's Free plan gives 2,000 Actions minutes a month and no branch
  protection; on a public repo standard runners are free. For now (fix phase) the pre-push hook runs the checks on a
  clean checkout of the pushed commits (a `git worktree`).
- The two findings accepted below the confidence of 50 (ADR-0023) still start with a failing test.

### Fix phase plan (2026-12-20)

Planned on 2026-12-20 from the findings above; nothing is implemented yet. It replaces the two lists that were here
("PRs planned so far" and "docs items"): each of their items is in one of the PRs below.

**Scope: 40 findings and one docs item.**

- The 33 findings at confidence 50 or more.
- The 5 the owner accepted below 50: A1 IPv4-mapped trusted proxies (45), A1 a newer schema (40, ADR-0029), A3 the
  spec's guest heatmap default (45), A10 an undecodable LB listen (35), A11 feat. parts in artist names (35).
- 2 below 50 that the owner put into a planned PR: A7 re-resolving with a huge artist list (20, in
  `fix/import-hardening`) and W3b's fixed e2e ports (30, with the pre-push fix).
- The docs item `docs/deploy.md`, upgrading (ADR-0029). Question 44's golden cases go with `fix/a5-keys`.

The other 49 findings are marked in the table's last column: "deferred: becomes a GitHub issue in R1 (needs
verification)". None of them has a failing test yet, so each issue starts at step 5 of the procedure: a test that
reproduces it, or it is dropped as a false positive. Question 48 (decided): five of them that sit on the same lines
as a planned fix (listed there) join that PR only if a failing test reproduces each; otherwise they stay deferred.

**Rules for every fix PR** (CLAUDE.md: bug review steps 5 to 8, Workflow, Session scope):

- Branched from `main`, one PR at a time: the next branch starts once the previous PR is merged. Each opened PR
  pauses for the owner's review.
- The first commit re-checks the PR's slices against its ADRs and docs/schema.md and fixes them here. Every slice
  names its test and its done criterion.
- Each finding is a slice: the failing test first (seen to fail), then the fix, then the whole suite and `make check`
  green, one commit, push, tick it here. Then search for the same pattern elsewhere; every further instance is a
  slice with its own test.
- Before opening the PR: `/code-review` on the diff, `/security-review` where the PR says so, `make docker-test`, and
  one fresh `bug-reviewer` pass on the changed areas, also when the PR fixes only minor findings (owner, 2026-12-22).
  Another pass follows only if the fixes from these reviews addressed a critical, major or security finding (steps 7
  and 8). Record the result under the PR here.
- The commit estimates include the plan commit, the review fixes and the closing bookkeeping commit. All are well
  under 80 (`git rev-list --count main..HEAD` before opening).
- Model: Sonnet, unless the PR says Opus because the implementer has a design decision to make within the ADRs.

**Order.** Security and majors first, then the minors by risk:

| # | Branch | Findings | Severity | Commits (est.) | Model | Waits for |
|---|---|---|---|---|---|---|
| 1 | `fix/a5-keys` | A5 hidden-artist leak, A5 dash, A11 artist names | 1 major (security), 2 minor | 20–25 | Opus | – |
| 2 | `fix/pre-push-gate` | A14b pre-push, W3b e2e ports, A14b pre-commit ×2, A14b `docker-test.sh` hang | 1 major, 4 minor | 12–15 | Opus | question 46 |
| 3 | `fix/job-finalization` | A9 a full sync stays `running`, A8 `ANALYZE` uses up the deadline | 1 major, 1 minor | 7–9 | Sonnet | – |
| 4 | `fix/import-hardening` | A5 slow listen line, A7 import memory, A7 two spellings, A7 re-resolve, A8 short upload, the 10,240-byte listen limit, the total-size cap check | 2 major, 3 minor | 26–37 | Opus | question 45 (decided) |
| 5 | `fix/http-core` | A2 ×4, A3 ×4 | 8 minor | 11–14 | Sonnet | – |
| 6 | `fix/startup-config` | A1 newer schema, A1 trusted proxies, A3 the wait for the writer; `docs/deploy.md` | 3 minor, docs | 15–19 | Sonnet | – |
| 7 | `fix/lint-coverage` | A14a ×2, A14b `sqlc-check`, A14b `web/embed.go`, A14b hook test orphan, A14b `schema.d.ts` | 6 minor | 9–11 | Sonnet | – |
| 8 | `fix/sync` | A10 undecodable listen, A9 clock corrected | 2 minor | 10–13 | Opus | – |
| 9 | `fix/web-session` | W1 ×2, W2 `next=/login` | 3 minor | 9–11 | Sonnet | – |
| 10 | `fix/web-views` | W2 ×3, W3a tooltip and custom range aria, W3b ×2, A6 guest access hint, the 409 problem types (ADR-0025); with a failing test: W2 sign-in aria and settings poll, W3b double click | 8 minor, up to 3 more | 16–20 | Sonnet | questions 47, 49 (decided) |

Done (a PR's closing commit ticks its box):

- [x] 1. `fix/a5-keys`, [#15](https://github.com/tilnp/cassetta/pull/15)
- [x] 2. `fix/pre-push-gate`, [#16](https://github.com/tilnp/cassetta/pull/16)
- [x] 3. `fix/job-finalization`, [#17](https://github.com/tilnp/cassetta/pull/17)
- [x] 4. `fix/import-hardening`, [#18](https://github.com/tilnp/cassetta/pull/18)
- [x] 5. `fix/http-core`, [#19](https://github.com/tilnp/cassetta/pull/19)
- [x] 6. `fix/startup-config`, [#20](https://github.com/tilnp/cassetta/pull/20)
- [x] 7. `fix/lint-coverage`, [#21](https://github.com/tilnp/cassetta/pull/21)
- [x] 8. `fix/sync`, [#22](https://github.com/tilnp/cassetta/pull/22)
- [x] 9. `fix/web-session`, [#24](https://github.com/tilnp/cassetta/pull/24)
- [x] 10. `fix/web-views`, [#25](https://github.com/tilnp/cassetta/pull/25)

About 95 to 125 commits in all. `fix/pre-push-gate` comes second, before the other majors, because every later PR
is pushed through its gate; A PR waiting for
a question starts with its other slices and leaves the waiting slice for last.

Decided in this plan (the owner can overturn them in the PR review):

- The grouping and the order above. `fix/a5-keys` stays one PR: the artist-name split shares the parser and the
  golden re-pin (the ADR-0008 amendment allowed a PR of its own).
- The A8 short upload goes into `fix/import-hardening` (the same service and upload path).
- `fix/import-hardening` first fixes the algorithms (no O(n × m) or O(n²) work, no list of every spelling in memory).
  The one new import limit is question 45's 10,240-byte listen cap.
- IPv4-mapped trusted proxies: startup refuses them, with a message to write the IPv4 form; the slice left the choice
  between refusing and translating to the plan. Refusing is one rule, rewrites nothing silently, and the message
  names the fix.
- A fresh `bug-reviewer` reviews each PR's changed areas once before that PR opens, not once at the end.

#### 1. `fix/a5-keys` (Opus; `/security-review`: guest visibility) — done, [PR #15](https://github.com/tilnp/cassetta/pull/15)

Opus because the parser's grammar for the new forms is a design choice inside ADR-0010's amendments: where an
unclosed or nested part ends, what of `(Remix feat. X)` stays, and how an artist name's feat. part fits ADR-0008's
source order.

Findings:

- A5 hidden-artist leak, major, security, 70 (`internal/domain/keys/feat.go:11`, `:13`, `:53`; `display.go:14`).
- A5 dash after two leading feat. parts, minor, 80 (`internal/domain/keys/feat.go:128`).
- A11 a feat. part in an artist name, minor, 35, owner-accepted (`internal/services/stats/stats.go:243`, `:218`; the
  fix is in `internal/domain/credits/`).
- Question 44's golden cases (not a finding).

The grammar (decided in the plan check, within ADR-0010's amendments of 2026-12-20):

- **Brackets:** round and square, ASCII and fullwidth (`（）［］`), nesting together; a closer closes the innermost
  open bracket of either kind.
- **A bracketed part:** a group at any depth (not only top level) whose content, trimmed, starts with "feat.",
  "feat", "ft." or "featuring" and names someone. After "feat." the name may follow without a space (`feat.X`);
  after "feat", "ft." and "featuring" a space is still needed ("Ft.Worth", "Featuringly" stay).
- **Unclosed:** an opening bracket that never closes, whose content starts like a bracketed part, runs to the end of
  the title (`Song (feat. X - Remix` credits "X - Remix").
- **Unbracketed:** " feat.", " ft. " or " featuring " at any depth, after a space or a closing bracket (a part
  right after a removed one); it runs to the next bracket (opening or closing) or dash separator, so `(Remix feat. X)`
  keeps `(Remix)`. A leading one stays display-only (question 32); "feat" without a dot never (question 44).
- **A bracketed name:** an unbracketed part whose name is a bracket group (`feat. (X)`) takes that group, and the
  name is its content; a bracketed part's name that is one whole group (`(feat. (X))`) is unwrapped the same way.
- **What is left:** a removed part and the spaces around it vanish after an opening bracket, before a closing one and
  at either end; elsewhere they become one space ("Song(feat. X)Remix" → "Song Remix").
- **Dashes:** a part that only removed text precedes counts as leading, so the dash after each leading part goes.
- **Artist names:** `credits.Split` takes the feat. parts off first (one exported `keys` function, the parser the
  title uses, leading parts excluded); the rest splits by the separators and never-split list, then the parts' names
  by the title-feat rules (separators plus " & ") follow, deduped by fold: "Alpha (feat. Hush), Beta" → Alpha, Beta,
  Hush. An override still wins over everything. A name that would be empty stays whole. One level only: a part's
  name isn't parsed again (bounded work for a 1 MiB name; ADR-0018).
- **Work stays linear** in the input (`TestHugeTitlesAreLinear` gains the new forms).

Slices:

- [x] Plan check against ADR-0008, -0009, -0010 and -0012 (the 2026-12-20 amendments) and docs/schema.md: the
      grammar above; the pattern-search slice names `keys.WithoutFeats` (there is no `keys.TrackDisplay`) and the new
      caller `credits.Split`; question 48's `golden.NeedsEscape` slice added before the re-pin. docs/schema.md needs
      no change (`credits.title_feats` and `credit_artists` keep their shape).
- [x] The leak, one slice per form: fullwidth brackets `（feat. X）`, `( feat. X )`, an unclosed `(feat. X`, a nested
      or later part `(Remix feat. X)`, `feat.X`, `(feat. A)feat. X`, `feat. (X)`. Tests in
      `internal/domain/keys/{track,display}_test.go`: `keys.Track` gives the plain title's key and returns X as a
      feat. name, and `WithoutFeats` drops X. Fails today: the key keeps the part, X isn't returned, the guest title
      keeps X.
- [x] The leak end to end: with X hidden, a guest's top tracks show no title or credit with X for any of the forms
      (a `services/stats` test with the guest viewer). Fails today.
- [x] The dash: `(feat. X) - (feat. Y) - Song`, also with three leading parts and each dash variant the keys accept,
      has the key of `Song` and a guest sees `Song`; a dash that is the title's own stays. Fails today: the key is
      `- song`.
- [x] Artist names: `Alpha (feat. Hush)` and `Alpha [feat. Hush]` as `artist_name` without `artist_names` are
      credited as Alpha (primary) and Hush; the same as an `artist_names` entry, and as `release_artist_name` (the
      album artist is Alpha). Tests in `internal/domain/credits/` and `internal/domain/resolve/`. Fails today: one
      artist named `Alpha (feat. Hush)`.
- [x] Artist names end to end: with Hush hidden, a guest sees Hush in none of the three top lists (the A11 finding's
      case, a `services/stats` test). Fails today.
- [x] Question 44: golden cases "Little Feat" (an artist name, one credited artist) and "A Feat of Strength" (a title:
      key and guest title unchanged). They pass today and pin that the new parser leaves them alone.
- [x] Question 48 (A14b, deferred, confidence 40): `golden.NeedsEscape` escapes U+2212 MINUS SIGN (a dash to the
      fold) and U+201A (looks like ","), before the re-pin adds such inputs. Test: `NeedsEscape` of each is true and
      `Escape` writes them as `\u` escapes (`internal/testutil/golden/escape_test.go`). Fails today: both written raw.
- [x] The golden table re-pinned (`internal/domain/keys/testdata/`); the commit lists each changed row and why. Key
      version stays 1.
- [x] Pattern search: every caller of the feat. parser (`credits.TitleFeats`, `credits.Split`, `keys.WithoutFeats`
      for track and release titles a guest sees) checked against the new forms, each gap a slice with its own test.
      One gap: a part's name was read one level deep only, so "Alpha (feat. Beta (feat. Hush))" and a title three
      parts deep credited "Beta (feat. Hush)", naming a hidden Hush inside a visible artist (`credits.TitleFeats`,
      `credits.Split`). Fixed in the parser: parts nest as a tree read in one pass, each named apart
      (`TestNestedFeatParts`, `TestSplitNestedFeatParts`). `keys.WithoutFeats` (the only display caller, in
      `stats.forGuests` for track and release titles) shares the cut, so no gap there; the guest's artist names
      (top artists, a track's credit, a release's album artist) are credits, split now. `FuzzFeats` added: the
      perf test found a panic in the tree's first version, and a panic here would stop an import or sync.

Docs: the status lines of ADR-0008 and ADR-0010 say implemented; the amendments already say what changes. Done:
both status lines, ADR-0008's amendment says how `credits.Split` does it, ADR-0010's records the grammar above.

Handoff (2026-12-21):

- **Done:** every slice above, test first, each seen to fail (the two end-to-end tests and question 44's rows
  against main's code), `make check` green on every push. Findings fixed: A5 hidden-artist leak (all seven forms),
  A5 dash after leading parts, A11 feat. parts in artist names; question 44's golden cases; question 48's
  `golden.NeedsEscape` (U+2212, U+201A), reproduced by a failing test. The pattern search found one more gap
  (nested parts' names), fixed with its own tests; `FuzzFeats` added. Golden tables re-pinned, key version 1.
- **PR:** [#15](https://github.com/tilnp/cassetta/pull/15); `make check` and `make docker-test` green.

Reviews (2026-12-21, a later session; bug review steps 5 to 8):

- **Run:** `/code-review` on the branch (6 findings), `/security-review` (guest visibility; 3 findings, 1 at 8/10),
  and fresh `bug-reviewer` passes on the area (keys `feat.go`, `display.go`, `track.go`, `title.go`, `release.go`,
  `fold.go`; credits `split.go`, `artists.go`, `credit.go`; `stats.go`'s guest path), each with a complete coverage
  manifest. Pass 1: 1 major (80), 5 minor. Pass 2: 1 major (70), 1 minor (75), 3 minor below 50. Pass 3: 1 major
  (75), 2 minor below 50. Pass 4: 1 major (65), 1 minor (50). Pass 5: no critical or major; 3 minor (70, 60, 55),
  all memory, and 2 below 50 (about 2.3 million random titles and names found no hidden artist shown to a guest).
  Pass 6 (the fixes since pass 5): no critical or major, outputs unchanged against the code before them (2.2 million
  random inputs); 2 minor (85, 75), memory, and 1 below 50.
  Pass 7 (the last two fixes): no critical or major, none at 50 or above that they introduced; outputs unchanged
  (2 million Split comparisons over five rule sets, 300,000 titles), the new memory rows failing on the code before.
- **Verified through the guest API**, not only the parser: `internal/api/stats_feat_test.go` (first commit of the
  review) ingests every form, the seven A5 ones, nesting, the A11 artist names and each form found since, hides the
  artist and checks that no guest response body of top artists, tracks or releases names it, with every entry still
  listed and the admin's tracks all crediting it. Fails on main (all three lists leak).
- **Accepted and fixed** (each a failing test, then the fix, one commit, `make check` green on push):
  - Parser memory (`/code-review`): 1 MiB of "(" took 494 MiB (main 18); then, by the pattern search, titles with
    parts 98 to 258 MiB; then dense " ft." parts 70 MiB (pass 2, measured). Now at most 48 MiB, peak live 30 to
    36 MiB (`TestHugeTitlesBoundedMemory`, `TestCutFeatsBoundedMemory`). Under `-race` the per-group and per-match
    regexps allocated gigabytes (pooled machines are dropped), so `featWord` and `featInline` are scanners, each
    checked against its old regexp. `TestHugeTitlesAreLinear` under `-race`: 8 s (24 s before, 4.6 s on main).
  - "Song feat. A feat. (X)" (pass 1 major 80, `/security-review`): X uncredited and left in a guest's title, or
    "(X)" in the title while X was credited; the parts the group follows now end with it.
  - "Song feat. feat. Hidden" (pass 1, 60; `/code-review`; `/security-review`; also on main): an artist "feat.
    Hidden" shown to guests; a repeated word is a part. Then "feat.feat.Hidden" (pass 2 major 70): a word run into
    "feat." starts a part.
  - A separator at a feat. name's edge (`/security-review` 8/10, `/code-review`): "Alpha feat. Hush, " credited
    "Hush,", "(feat. Hidden & (feat. Other))" "Hidden &" (regressions from main). The pattern search found the same
    at the end of an artist name's rest ("Beta,").
  - An artist name's unbracketed part stopped at a title's tails (`/code-review`): "Alpha ft. Hush (Live)" made the
    primary artist "Alpha (Live)" (main: Alpha). In a name it runs to its group's or the name's end; then pass 2's
    off-by-one (75): "Alpha (Beta feat.) Gamma" ran past its bracket.
  - An unbracketed part inside a bracketed one stopped at a title's tail (pass 3 major 75, a regression):
    "Song (feat. Hidden ft. Other (Live))" credited an artist "Hidden (Live)" (main: Hidden, "Other (Live)"). It
    now ends at its group's end, as in a name.
  - A group a part takes as its name (pass 4 major 65): "Song feat. (Hidden ft. Other (Live))" credited
    "Hidden (Live)"; such a group holds names, as a bracketed part does.
  - The parser's memory on chained words (pass 4, 50; pass 5, 70): "feat." repeated, each run into the next, 87 MiB;
    then "( feat.feat.X" groups, whose chain was followed twice, 69 MiB under `-race`. The chained starts are counted
    first and each chain followed once.
  - The leading-part regexp ran in every mode (pass 5, 60): crediting a title of 81,513 parts parses each part's name,
    792 MiB under `-race` (main 70); it runs for a guest's title only, 82 MiB
    (`TestTitleFeatsManyPartsBoundedMemory`).
  - `credits.Split` on a 1 MiB artist name (pass 5, 55): 111 to 240 MiB (main 42 to 51), the name cleaned and folded
    four times, the never-split names read for every part, a name ending in a space parsed twice. `clean` collapses
    spaces in one copy (checked against the old `Join(FieldsFunc)`), the never-split names are read once, the raw
    cut is skipped when the name differs from its cleaned form only in white space (3 million random inputs, no
    difference). 9 to 53 MiB (`TestSplitHugeNameBoundedMemory`).
  - A title or name that isn't clean was cut twice (pass 6, 85): one format character, dash variant or non-NFC
    spelling in front of a 1 MiB title of parts, 97 to 111 MiB under `-race`. A string over 64 KiB, no real title,
    now keeps its spelling only without parts; with them it is shown cleaned, once parsed
    (`TestWithoutFeatsHugeTitleCleaned`).
  - `credits.Split` on a 1 MiB name of distinct artists ending in a part (pass 6, 75): 104 MiB (main 62), its names
    folded and deduplicated twice; now one list, each name folded once (2 million random names and four rule sets,
    the same artists), and the parser's stack of kept bytes sized once.
  - Never-split suggestions read LB's names once per part (pass 1, 55): 20,000 parts and 9,000 LB names took
    2 min 25 s per listen; now once per credit (0.7 s).
- **Rejected** (reported, not fixed; the owner may overrule):
  - A never-split entry that holds a feat. word ("Alpha feat. Hush") no longer keeps a name whole, and the LB
    suggestion can offer one (`/code-review`; pass 1 at 30): the amendment takes parts off first. Below 50: LB's
    names are single artists' credit names, which don't hold " feat. ", and an override still keeps a name whole.
    **Decided (owner, 2026-12-22): the feat. part wins**, as implemented; question closed.
  - The edge padding with an admin's word separator such as " x " (pass 3, 35): "(feat. Malcolm X)" would credit
    "Malcolm". Latent: the separators are a setting with no way to change them yet; the default ones need a
    punctuation mark or a word that can't end a name. To revisit when the separators become editable.
  - "Song (feat. feat Hidden)", a dotless second word (pass 3, 25; same on main): "feat" without a dot is a part only
    at a group's start (question 44).
  - "Song (Remix - feat. X)" keys "song (remix -)" (pass 1, 40): the dash rule covers a part that ends the title,
    not one that ends a group. Below 50.
  - Leading forms such as "feat. - Hush" or "Song ft. ]Hush" that main stripped by accident (`/security-review`,
    dismissed by it): they credit nobody, so no hidden artist is named.
  - An artist name that is nothing but parts, "(feat. Hidden) ft. Other" (pass 5, 30): it stays whole, as ADR-0008
    says, then the " ft. " separator splits it, crediting "(feat. Hidden)" and Other. Contrived; below 50.
  - `TitleFeats` builds a splitter for every part (pass 6, 40): 78 MiB under `-race` for 81,513 parts (main 273), the
    never-split list being three names that can't be edited yet. Below 50.
  - `credits.Split` on 1 MiB of short distinct names (pass 7, 55): 66 to 69 MiB, its lists grown by copies. Not from
    this PR: main takes 68 to 84 MiB on them, and PR 4's per-listen limit (question 45, 10,240 bytes) makes it moot.
    Building a splitter per `artist_names` entry (pass 7, 35) is the same family, mostly as on main.
  - Not a defect, a question for the owner: CJK brackets (`【feat. X】`, `〔〕`) aren't brackets to the parser, so X is
    neither credited nor removed. **Decided (owner, 2026-12-22): `【】`, `〔〕` and `［］` are brackets** (`「」`, `『』`
    are quotes, not brackets); fixed below.
- **Accepted limits** (owner, 2026-12-22; ADR-0010, "Known limits"): for a malformed or contrived title or name,
  hiding an artist is best effort; the well-formed feat. forms are guaranteed. Reported, not fixed:
  - "Song feat. (Other) & Hidden" keys "song & hidden", credits Other, a guest sees "Song & Hidden" (pass 5, 35;
    "Song feat. Other & (Hidden)" the same on main): by the grammar, a part that names nobody before a group takes
    only the group.
  - "Alpha•feat. Hidden" credits "feat. Hidden" (pass 2, 30; same on main): "•" isn't a space before the word.
  - A bracketed part with text after it inside another: "(feat. Hidden (feat. Other) Remix)" credits "Hidden Remix"
    (pass 3, about 40; main credited "Hidden (feat. Other) Remix", which named Hidden too).
  - A name with a bracketed artist inside a part: "(feat. (X) & Y)" credits "(X)", "feat. ((X))" "(X)",
    "Alpha feat. (Hidden), Beta" "(Hidden)" (`/code-review` nit; pass 1 at 40, pass 2 at 30; same on main): the
    grammar unwraps only a name that is one whole group, and `review_test.go` pins it.
- **`FuzzFeats`** costs `make check` nothing (its seeds run in 0.04 s); fuzzing it ran 1 to 2.5 million inputs
  after each parser fix, no failure. The memory and linearity tests take the keys package from 6 s to 34 s under
  `-race` (credits 23 s to 30 s), but the packages run in parallel: the whole Go suite takes 52 s, main 54 s, so
  `make check` and the pre-push hook are no slower.
- **Commits:** 39 on the branch with this one, under the 80 limit; `make check` green on every push.
- **Next:** the owner's review of this PR; then PR 2, `fix/pre-push-gate`, from `main`.
- **Open questions:** the never-split question above; CJK brackets. Both decided by the owner on 2026-12-22 (below).

Owner decisions (2026-12-22), a later session on the same branch:

- Never-split vs a feat. part in an artist name: the feat. part wins (as implemented); question closed.
- CJK brackets: `【】`, `〔〕` and `［］` are brackets for feat. parts; `「」` and `『』` are quotes, not brackets.
- ADR-0010 records the known limits: for malformed or contrived titles hiding an artist is best effort, the
  well-formed feat. forms are guaranteed; the four leak cases above are accepted limits, not rejected findings.
- A title or name over 64 KiB shown cleaned when it has parts: accepted.

Slices:

- [x] Plan check against ADR-0010's grammar (brackets nest together, a closer closes the innermost of any kind; to
      the feat. parser only, not to tag groups) and ADR-0012: `［］` is a bracket already, `【】` and `〔〕` are new.
      Every place that knows the bracket set is in `internal/domain/keys/feat.go` (`bracketAt`, `scanInline`,
      `opensBefore`, `groupList.get`); `title.go`'s tag groups stay ASCII. docs/schema.md: no change.
- [x] The guest-API test runs its listens in chunks of at most 25 (the guest's top-list cap with `guest_show_more`),
      so new forms don't push entries past the cap. Test: `TestStatsFeatFormsNeverNameAHiddenArtistToGuests` stays
      green with every entry listed per chunk. No behaviour change.
- [x] CJK brackets: `【feat. X】`, `〔ft. X〕`, unclosed `【feat. X`, `【feat. A】feat. X`, `feat.【X】`, nested in
      another kind (`(Remix 〔feat. X〕)`, `【Mix ［feat. X］】`) and leading `【feat. X】 - Song` have the plain
      title's key, credit X and a guest doesn't see X; `「feat. X」` and `『feat. X』` stay as they are; `【Live】` is no
      tag group. Tests: `featForms` (`internal/domain/keys/review_test.go`), golden rows (re-pinned, key version 1),
      `credits.Split` of `Alpha 【feat. Hush】` and `Alpha 〔feat. Hush〕`, and the guest-API test with the forms in a
      title, a release title and an artist name. Fails today: the key keeps the part, X isn't credited, a guest's
      response names Hidden. Done: `wideBrackets` in `feat.go` (`bracketAt`, `scanInline`, `opensBefore` read it;
      a closing bracket's width is its rune's), `TestWideBracketsAreThreeBytes` guards the byte `bracketAt` looks
      at, the memory test and `FuzzFeats` gained CJK inputs (8.6 million fuzzed, no failure). Golden: six rows added
      (`【feat. X】`, `〔ft. X & Y〕 - Remix`, `［feat. X］`, `【Live】`, `「feat. X」`, `『feat. X』`), no existing row
      changed, key version 1. The guest-API test now runs in two chunks.
- [x] ADR-0010: a "Known limits" section (the four cases); ADR-0008/0010 grammar sentences list the new brackets.
      Done: ADR-0010's amendment of 2026-12-22 (guaranteed vs best effort, the four cases), its grammar's bracket
      line (in the CJK commit), the CLAUDE.md digest row. ADR-0008 names no bracket set: no change.
- [x] `/code-review` over this session's commits; accepted findings fixed test-first; `make check`, `make
      docker-test`, push, PR description and handoff. Done: `/code-review` on `e6a649c..HEAD` found no important
      findings, so nothing to fix; `make check` green on every push, `make docker-test` passes.
- [x] `/security-review` over `e6a649c..HEAD` (guest visibility, as CLAUDE.md requires); accepted findings fixed
      test-first. Done: no findings. The one production change (`wideBrackets` in `feat.go`) was traced through
      keys, credits (`credits.Split`) and the guest title (`WithoutFeats`); every former fullwidth-only path now reads
      `bracketAt` or `wideBrackets`; twelve well-formed and mixed forms with `【】`/`〔〕` (nested, adjacent, unclosed,
      leading, a closing bracket before an inline part, invalid UTF-8 around them) credit the hidden artist and keep it
      out of the guest title. Nothing to fix, so no code commit and no `make docker-test` rerun.

Handoff (2026-12-22):

- **Done:** the owner's four decisions. The never-split question is closed (a feat. part wins, as implemented). `【】`
  and `〔〕` are brackets to the feat. parser (`［］` already were); `「」` and `『』` stay quotes, pinned by tests. Each
  new form was seen to fail first in `TestFeatForms`, the golden table (six rows added, none changed, key version 1),
  `TestSplitFeatParts` and the guest-API test, which now runs in chunks of the 25-entry guest cap (two chunks, 30
  forms). ADR-0010 has a "Known limits" amendment (well-formed forms guaranteed, malformed ones best effort, the four
  cases), the four cases are accepted limits above, and the CLAUDE.md digest row says so. The 64 KiB cleaned
  spelling is accepted as implemented.
- **Review:** `/code-review` over this session's commits only: no important findings. `/security-review` over
  `e6a649c..HEAD` (a later session, 2026-12-22): no findings, nothing to fix. No fresh `bug-reviewer` pass was run.
- **PR:** [#15](https://github.com/tilnp/cassetta/pull/15), description updated; 44 commits with this one, under the
  80 limit (45 after the security-review bookkeeping commit).
- **Next:** the owner's review of PR #15; then PR 2, `fix/pre-push-gate`, from `main`.
- **Open questions:** none.

#### 2. `fix/pre-push-gate` (Opus) — done, [PR #16](https://github.com/tilnp/cassetta/pull/16)

Opus because of the hook's design: a temporary `git worktree` per pushed tip, its dependencies (question 46, decided: reuse `web/node_modules` and `e2e/node_modules` when the lockfile's hash matches the pushed commit's, else `npm ci`), its
cleanup after a failure or Ctrl-C, and free e2e ports that Playwright's workers agree on.

Findings:

- A14b the pre-push hook checks the working tree, not the pushed commits, major, 70 (`.githooks/pre-push:10`).
- W3b fixed e2e ports, minor, 30, owner-placed (`e2e/playwright.config.ts:12`).
- A14b the pre-commit file list without `-z`, minor, 85 (`.githooks/pre-commit:49`; `:53`, `:59`, `:63`, `:67`).
- A14b a staged type change skips the pre-commit checks, minor, 75 (`.githooks/pre-commit:7`).
- A14b `docker-test.sh` hangs on the regression it checks, minor, 70 (`scripts/docker-test.sh:37`).

Slices (plan check, 2026-12-22: the tests below replace two the plan named; a Go test that runs the 47 s
`make e2e` inside `make check` is too slow, and a fake `npm` would test a second copy of the Makefile's install
recipe):

- [x] Plan check against ADR-0023, ADR-0026 and R1's CI item: the hook is the gate until R1's CI; ADR-0023 gets the
      amendment, ADR-0026 needs none (it names only the pre-commit hook's rules).
- [x] Free e2e ports: without `E2E_PORT` and `E2E_LB_PORT`, the Playwright config picks two free ports once and puts
      them in the environment, so its workers inherit them (as `E2E_DATA_DIR` is now). Test: `e2e/ports.test.ts`
      (`node --test`, a new `test:unit` script that `make e2e-check` runs): with 18080 and 18081 held by a listener,
      the ports picked are free and differ; set ones are kept and nothing is picked. Fails today: no picker. Done
      when green, and a manual `make e2e` with 18080 and 18081 held passes (fails on `main`). Done: green; the
      manual run passed (144 tests) with both ports held.
- [x] The e2e servers don't inherit `CASSETTA_*` (W3b, deferred, confidence 40, question 48): a test loads the
      config with `CASSETTA_ADMIN_PASSWORD_HASH_FILE` and `CASSETTA_TIMEZONE` set and merges each server's
      environment as Playwright does (`{...process.env, ...env}`): neither is left. Fails today. Done: green
      (`e2e/config.test.ts`); `make e2e` with both exported passes.
- [x] The docker smoke keeps `CASSETTA_DOCKER_URL`: the slice above deleted every `CASSETTA_*` variable from
      `process.env`, and `e2e/docker/smoke.spec.ts` imports the config, so `make docker-test`'s smoke lost its URL
      (found by `make docker-test`, which `make check` doesn't run). Test: `e2e/config.test.ts` also checks that
      loading the config leaves the process's environment alone. Done: green; each server's env now sets the
      inherited names to undefined (left out by Node's spawn); `make docker-test` and `make e2e` with the caller's
      variables exported pass.
- [x] Pre-push checks the pushed commits: `internal/buildtest/prepush_test.go`, real `git push` runs to a bare
      remote with a stub `make` that runs a committed gate script: code that needs an untracked file, a committed
      failure fixed only in the working tree (A14a's push half, deferred, confidence 30, question 48),
      `git push origin other-branch` from a branch whose working tree passes, and `HEAD~2:refs/heads/x`; each fails
      the push, a clean push still passes, `make check` runs in a temporary worktree, and the worktree is gone after
      a failure and after Ctrl-C (SIGINT). Fails today: all four pass. Done: green
      (`TestPrePushChecksThePushedCommits`, `TestPrePushCleansUpAfterCtrlC`).
- [x] Worktree dependencies: the hook copies `web/node_modules` and `e2e/node_modules` from the checkout it runs in
      when that copy is fresh (its `.package-lock.json` newer than its lockfile) and the lockfile's hash equals the
      pushed commit's; else it copies nothing and `make check`'s own rule runs `npm ci`. Test (`prepush_test.go`,
      the stub `make` records what it finds): a matching hash finds `node_modules` fresh for make; a changed lockfile
      or a stale copy finds none. Fails today: no worktree. Done: green (`TestPrePushReusesNodeModules`); a real
      push without the copy ran `npm ci` in the worktree and passed, later ones copied both.
- [x] The hook is read whole before it runs: bash reads a script as it runs it, and the hook lives in the working
      tree, so editing `.githooks/pre-push` during a push broke that push with a syntax error (seen on this branch).
      Test (`prepush_test.go`, a copy of the hook that the gate rewrites mid-run): the push still passes. Fails
      today. Done: green (`TestPrePushIsReadWholeBeforeItRuns`; the body is one function called on the last line).
- [x] Pushing a deletion (`git push origin :x`) runs no checks; a push of several refs checks each tip once.
      Done: green (`TestPrePushChecksEachTipOnce`).
- [x] Pre-commit with `-z`: `internal/buildtest/precommit_test.go` with a staged name with a space, one with
      non-ASCII characters, one starting with `:(` and `web/--write`; each is checked as a path by the reference, Go
      and web checks (stub `make`, `go`, `npx`, `npm` record their arguments). Fails today. Done: green
      (`TestPreCommitChecksNamesAsPaths`); web paths reach prettier and eslint as `./name`, and a `git grep` error
      fails the hook instead of passing as no match.
- [x] Pre-commit and a type change: a tracked symlink replaced by a 2 MiB binary file, staged alone, is refused.
      Fails today. Done: green (a case in `TestPreCommitRejectsLargeOrBinaryFiles`); the file list includes T.
- [x] `docker-test.sh`: the check that `serve` refuses to start without the admin hash runs the container detached
      and fails when it still runs after a timeout (`DOCKER_TEST_REFUSAL_TIMEOUT`, default 30 s). Test
      (`internal/buildtest/dockertest_test.go`, a fake `docker` and `go` on `PATH`, the container never exits): the
      script fails within the timeout and names the reason. Fails today: it hangs. Done: green
      (`TestDockerTestScript`, also the passing refusal); `make docker-test` passes.

- [x] Docs: an ADR-0023 amendment (the pre-push hook runs `make check` on a clean checkout of each pushed tip, until
      CI in R1); CLAUDE.md's Commands and Rules lines on the hook and its ADR digest row, README (`make hooks`, `make
      e2e`) and docs/architecture.md, in the same change. Done.

Review slices (2026-12-22: `/code-review` over the PR, `/security-review`, and one fresh `bug-reviewer` pass with the
ADR-0023 amendment; one finding per commit, its test first; numbers in brackets are the confidence):

- [x] The gate's lint waits for another golangci-lint run instead of failing after 5 s (major, 80). Test:
      `internal/buildtest/golangci_test.go` holds golangci-lint's lock for 8 s.
- [x] Pre-commit runs on bash 3.2, macOS's default (owner decision, 2026-12-22): a `read -d ''` loop instead of
      `mapfile -d` (major, 95). Test: a lint of the hooks and scripts for bash 4 constructs, in `make check`.
- [x] Pre-push runs on bash 3.2: no empty array expanded under `set -u` (major, 90). Test: `make hooks-bash32`, the
      hook tests in a bash 3.2 container, part of `make docker-test`.
- [x] Pre-commit fails when `git diff` fails, instead of passing with nothing checked (minor, 55). Test: a stub `git`.
- [x] A symlink staged under `web/` isn't passed to prettier, which refuses one (major, 80). Test: `precommit_test.go`.
- [x] The gate's worktree is not under a world-writable directory: npm runs a `node` planted in
      `/tmp/node_modules/.bin` (security, medium, 80). Test: `prepush_test.go`, `make` runs under the user's cache
      directory, not `TMPDIR`.
- [x] Cleanup drops only the hook's own worktree entry: `git worktree prune` also dropped the owner's worktrees whose
      directory is missing for now, an unmounted drive (major, 90). Test: such a worktree survives a push.
- [x] A second Ctrl-C doesn't stop the cleanup (minor, 70). Test: signals sent during it, for INT, TERM and HUP.
- [x] A killed hook's worktree is removed by the next push, a running push's is not (minor, 85). Test: SIGKILL.
- [x] `node_modules` are reused only when `package.json` is the pushed commit's too (major, 75). Test:
      `TestPrePushReusesNodeModules`.
- [x] A commit pushed as a branch and as an annotated tag is checked once (minor, 85). Test:
      `TestPrePushChecksEachTipOnce`.
- [x] Only the tip of each pushed ref is checked, not every commit in the range: pinned by a test, and said so in the
      ADR amendment and the docs (minor, 80).
- [x] The hook tests pass with a temp directory behind a symlink, macOS's default (minor, 85): fixed by the move to the
      cache directory, which every pre-push test now reaches through a symlink.
- [x] Tests for hook behaviours whose removal no test noticed (minor, 75): each freshness condition, the `GIT_*`
      variables, a `git grep` error, each signal's trap. Each was checked by breaking the hook.
- [x] `docker-test.sh` leaves no container or volume of its `docker create` behind (minor, 70 and 60; older than this
      PR). Test: `dockertest_test.go`, which also covers the refusal check's exit code 0 and its cleanup.
- [x] Docs: ADR-0023 amendment, README, handoff; `make docker-test`; PR description.

Second review slices (2026-12-22: `/code-review`, `/security-review` and fresh `bug-reviewer` passes over the review
slices' commits; one finding per commit, its test first; numbers in brackets are the confidence):

- [x] `make hooks-bash32` builds its test binary for the container (Linux, Docker's architecture), not for the host: on
      macOS `make docker-test` couldn't start (major, 80). Test: `makefile_test.go`, a stub `go` records its target.
- [x] Pre-push reads the pushed object by its place from the end of the line: a source with spaces
      (`HEAD^{/b 0 c}`) shifted the fields, so a commit was pushed unchecked or a good push was refused (minor, 80).
      Test: `prepush_test.go`, both kinds.
- [x] A killed hook's directory that has no worktree entry is removed by the next push too (minor, 50). Test: such a
      directory, next to one of a running process, which stays.
- [x] A relative `XDG_CACHE_HOME` is ignored, as the XDG specification says: the worktree was made in the checkout
      (minor, 55). Test: `prepush_test.go`.
- [x] A second Ctrl-C doesn't stop `docker-test.sh`'s cleanup (minor, 55). Test: `dockertest_test.go`, a slow `docker rm`.
- [x] The hook tests pass when SIGHUP is ignored on entry (`nohup git push`) (minor, 85). Test: a case that ignores it.
- [x] A test notices when the reused `node_modules` look stale to make (minor, 75). Checked by breaking the hook.
- [x] A test notices when `docker-test.sh` leaves its main container behind (minor, 70). Checked by breaking the script.
- [x] From the second `bug-reviewer` pass: a second Ctrl-C doesn't reach the cleanup's `docker rm`, whose client handles
      signals even when they are ignored (minor, 75). Test: `dockertest_test.go`, an rm that does the same.
- [x] A test notices when `docker rm` without `-v` leaves a volume before the final cleanup (minor, 80). Checked by
      breaking the script.
- [x] The gate's worktree is complete when the checkout is sparse (minor, 55). Test: `prepush_test.go`.
- [x] Docs: ADR-0023 amendment, handoff; `make docker-test`; PR description.

Handoff (2026-12-22):

- **Done:** every slice above, each seen to fail first. Findings fixed: A14b the pre-push hook checks the working
  tree (major, 70), A14b the pre-commit file list without `-z` (minor, 85), A14b a staged type change skips
  pre-commit (minor, 75), A14b `docker-test.sh` hangs on its regression (minor, 70), W3b fixed e2e ports (minor, 30).
  Question 48: W3b the e2e servers inherit `CASSETTA_*` (40) and A14a's push half (30) were reproduced by failing tests
  and fixed; A14a's commit half (pre-commit runs no cfcheck) stays deferred, an R1 issue. Found on the way and fixed
  test-first: an edit to the hook during a push broke that push (bash reads a script as it runs it), and the first
  `CASSETTA_*` fix broke `make docker-test`'s smoke (fixed before the PR). Every push since the hook change ran
  `make check` in a clean worktree: the first with `npm ci`, the rest with copied `node_modules`.
- **Review (second session):** `/code-review` over the PR (9 findings), `/security-review` (1, medium) and one fresh
  `bug-reviewer` pass (14; complete manifest, ADRs 0015, 0020, 0021, 0023, 0024 and 0026 read in full). Many
  overlap; every one with confidence ≥ 50 is fixed test-first in the review slices above, one commit each. The one
  below 50 was a README row (corrected with the docs). No finding was dropped as a false positive.
- **Review of those fixes (third session, `1c4fec6..bca0eab`):** `/code-review` (4 findings), `/security-review` on the
  worktree's location and the cleanup (none of high or medium severity) and two fresh `bug-reviewer` passes (complete
  manifests, the same six ADRs read in full). Pass 1: 1 major, 8 minor. Pass 2, which also covered the fixes of pass 1:
  no critical or major finding, 5 minor, so the review ends there (ADR-0023). Every one with confidence ≥ 50 is fixed in
  the second review slices above. No reviewer has seen the last three of those.
- **Not fixed, with the reason:** BSD `tr` refuses invalid UTF-8 in a UTF-8 locale, so pre-commit on macOS may call a
  Latin-1 file binary (45, not reproducible here; it refuses, never passes; `LC_ALL=C` before `tr` would avoid it). A
  push in a container with its own process ids that shares the checkout and the cache looks dead to a push on the host,
  which removes its worktree (30-35; no such setup here, and it blocks a push, never passes one). Ctrl-C while
  `docker create` is in flight may leave that container (30, not reproduced). From `/security-review`, not
  vulnerabilities: the sweep removes a worktree of the developer's own named like the hook's
  (`cassetta/pre-push.<dead process id>.<x>`), and a worktree path with a newline can name such a directory.
- **Left as it is:** `kill <pid>` of the hook alone (not Ctrl-C, not SIGKILL) is acted on when `make check` ends, since
  bash waits for its command first; the worktree is then removed. A pushed tag of a tree or a blob is refused.
- **Bash 3.2:** the hooks and scripts run on it (owner decision, 2026-12-22); `make hooks-bash32` checks it.
- **PR:** [#16](https://github.com/tilnp/cassetta/pull/16), 42 commits with this one, under the 80 limit.
- **Next:** the owner's review of this PR; then PR 3, `fix/job-finalization`, from `main`.
- **Open questions:** none.

#### 3. `fix/job-finalization` (Sonnet; `/security-review`: import) — done, [PR #17](https://github.com/tilnp/cassetta/pull/17)

Findings, with one root cause: the 30 s deadline for storing a job's outcome (`finishTimeout`) starts before the
follow-up work (`ANALYZE`, clearing the staging, LB's listen-count request), which can use it up.

- A9 a successful full sync stays `running`, major, 92 (`internal/services/lbsync/job.go:96`, `:116`, `:125`). Found
  in the plan check: `ClearStaging` after a failed full or range sync shares the deadline too, so a slow one leaves the
  failed run `running`.
- A8 an import whose `ANALYZE` uses up the deadline stays `running`, minor, 60
  (`internal/services/importexport/job.go:71`).

Owner, 2026-12-22:

- Only the outcome's write outlives a shutdown. The follow-up work runs on the job's context with its own deadline, so a
  shutdown cancels it at once and the outcome is stored within `docker stop`'s default 10 s.
- The two deferred A8 findings on these lines (a panic after the import, 10; stale statistics after a kill, 25) don't
  join this PR (question 48): they stay R1 issues.

Slices:

- [x] Plan check against ADR-0003, -0013, -0017, -0018 and -0023.
- [x] Sync: the outcome is stored, with its counts, when a follow-up step outlasts the deadline: the listen-count
      request (failing late: ok and unreconciled; answering late: reconciled), `AfterBulkWrite` (full and incremental)
      and `ClearStaging` (the run fails with its own class) (`internal/services/lbsync/reconcile_test.go`,
      `failures_test.go`; a shorter deadline through an unexported field). A shutdown during `AfterBulkWrite` or
      `ClearStaging` cancels it at once and the outcome is still stored, `ok` or `failed` with its own class; the
      startup cleanup removes the staging left behind. Fails today: the run stays `running`, a shutdown waits 30 s.
      Done: green; ADR-0017 amended. On real SQLite (1M rows, a throwaway test) a canceled `ANALYZE` or `DELETE`
      returned in under 1 ms and the next write went through.
- [x] Import: the same for `ANALYZE`, with a shutdown case (`internal/services/importexport/job_test.go`). Fails today.
      Done: green; ADR-0018 amended.
- [x] Pattern search: every other deadline that covers a follow-up step and a final write (warm-ups, the startup
      cleanup and rebuild), and a checklist item for the pattern (CLAUDE.md, the `bug-reviewer` agent). Done: no other
      instance among the `WithTimeout`s of `internal/` and `cmd/`. Both warm-ups run after the outcome on a deadline of
      their own, the startup cleanups and the timezone rebuild have none (no write follows the rebuild's `ANALYZE`),
      `services/auth` has one per write.
- [x] Docs: when a re-review is needed (owner's rule, 2026-12-22): CLAUDE.md's review procedure, an ADR-0023
      amendment, the rules for every fix PR above.

Docs: short amendments to ADR-0017 and ADR-0018 (a shutdown skips the follow-up work), with their slices.

Handoff (2026-12-22):

- **Done:** every slice above, each test seen to fail first. Findings fixed: A9 a successful full sync stays `running`
  (major, 92), with the `ClearStaging` case found in the plan check, and A8 an import whose `ANALYZE` uses up the
  deadline (minor, 60). `make docker-test` passes.
- **Review (one area: job finalization in `services/lbsync` and `services/importexport`, one pass):** `/code-review`
  (1 finding: the stale statistics below, an accepted limit; the ADR wording on it corrected), `/security-review` (none)
  and one fresh `bug-reviewer` (complete manifest, ADRs 0003, 0013, 0017, 0018, 0020, 0023 and 0025 read in full): no
  critical or major finding, 2 minor below confidence 50. No code was fixed after it, so no further pass.
- **Not fixed:** a shutdown during a full sync's listen-count request logs "the sync is unreconciled" as a warning, not
  at info like the other follow-up steps (`internal/services/lbsync/reconcile.go:41`, `:47`; minor, 45; older than this
  PR, the outcome is right). The other one (30), two `Close` comments this PR made wrong, was corrected with the docs.
- **Behaviour to know about:** a full sync stays `running` and holds the job lock while it asks LB for its count, about
  5.5 minutes if LB hangs on every try (ADR-0017's retries, as before); it then ends as ok. A shutdown now cancels
  `ANALYZE`, so statistics can stay old until the next one (accepted, ADR-0017; the deferred A8 finding above has the
  wider trigger). An interrupted full or range sync leaves its staging to the next start's cleanup.
- **PR:** [#17](https://github.com/tilnp/cassetta/pull/17), 10 commits with this one, under the 80 limit.
- **Next:** the owner's review of this PR; then PR 4, `fix/import-hardening`, from `main`.
- **Open questions:** none.

#### 4. `fix/import-hardening` (Opus; `/security-review`: import) — done, [PR #18](https://github.com/tilnp/cassetta/pull/18)

Opus because of the design: bounded memory and a recount whose cost doesn't grow with the stored listens, without
counter columns (ADR-0013), and the one new limit (question 45: 10,240 bytes per listen).

Findings:

- A5 one listen line costs O(n × m) in the never-split suggestions, major, 80
  (`internal/domain/credits/credit.go:31`, `:36`; `split.go:81`).
- A7 the display-name recount loads every spelling, so import memory isn't bounded, major, 70
  (`internal/services/ingest/names.go:36`; `internal/persistence/sqlite/names.go:12`; `queries/names.sql`;
  `queries/listens.sql:48`).
- A7 every batch with a non-winning spelling recounts all the entity's listens, minor, 50
  (`internal/services/ingest/names.go:31`, `:86`; `compilation.go:17`).
- A7 re-resolving compares credit lists in O(n²) without checking for cancellation, minor, 20, owner-placed
  (`internal/services/ingest/ingest.go:337`).
- A8 an upload cut off after 0 to 3 bytes is answered as "not a zip", minor, 60
  (`internal/services/importexport/upload.go:30`).

Slices (rewritten in the plan check of 2026-12-22; each one: failing test, fix, whole suite and `make check`, commit):

- [x] 1. Plan check against ADR-0003, -0006, -0008, -0010, -0013, -0017, -0018, -0025 and -0028 and docs/schema.md; the
      owner's export measured again (below).
- [x] 2a. The 10,240-byte listen limit (question 45), import and sync. `listen.DecodeLB`, the one decoder of both,
      refuses a listen whose submitted `track_metadata` is over it: the compact JSON of `artist_name`, `track_name`,
      `release_name` and `additional_info`, strings in minimal escaping (an export's raw `é` and an API's `\u00e9`
      measure the same). It counts as `malformed`. Test: 10,240 bytes passes and 10,241 is refused, in
      `internal/domain/listen/lbjson_test.go`, an import (`importexport/job_test.go`) and an incremental and a full
      sync (`lbsync`); a 100 KB `mbid_mapping` passes. Fails today: no limit.
- [x] 2b. Skipped listens are logged: one line per sync page and per import, with the counts (malformed, of them over the
      limit), without content. Test: the line, and no submitted value in it; an import of 1,000 writes one. Fails
      today: no line. PR 8 (A10) reuses it.
- [x] 3. The 4 GiB total cap (ADR-0018) is enforced while reading (`internal/lbexport/bounded.go`): pinned at the service
      (`importexport/job_test.go`). Exactly the total imports; one byte more, over several entries, fails as `too_large`
      with no listen stored; the default is 4 GiB. Passes on main, as expected. Headers that claim less are refused as
      `invalid_archive` (`TestBoundedReaderCatchesALyingHeader`, which was there).
- [x] 4. A5, slow listen line and cancellation. The finding's O(n × m) was fixed by `9d5b9f7` (PR 1), which reads LB's names
      once per credit, and is pinned there with 20,000 parts and 9,000 names (`TestCreditManyPartsBoundedWork`): A5 is
      closed. New, major: a walk checked for a cancellation only every 256 lines, so an import of 200 lines of 1 MiB
      with dense mappings ran on for 105 s after a shutdown (under -race), past Docker's 10 s of grace. It checks every
      256 KiB read too. Tests: `TestWalkStopsAmongLongLinesWhenCanceled` (failed before),
      `TestAShutdownEndsAnImportOfDenseLines` (the ingest pass, a pin).
- [x] 5a to 5c. The display-name winner picked in SQL (`GROUP BY` the spelling, `LIMIT 1`, ties as before) for tracks, releases
      and credited names: one method, `WinningSpelling`. SQLite's temp storage was checked first (below); a test pins it
      (`TestSortsSpillToDisk`). Tests: the ties (`TestWinningSpelling`) and flat memory
      (`TestRecountingANameUsesFlatMemory`): the peak live heap (`runtime.GC`, then
      `ReadMemStats`, in a loop) with eight times the spellings, of about 9 KiB each, is less than 3 MiB higher. Measured with
      400 and 3,200: 4.5 and 31 MiB before, 1 MiB for both after.
- [x] 5d. The same for album artists (`WinningAlbumArtist`), through an SQL function that is a thin wrapper around the Go
      credit split, no second implementation of the rules (owner, 2026-12-22): it runs once per distinct string. Tests: it
      equals the Go split on every artist string of `resolve.golden`, with the default rules, an override and no rules,
      and gives the table's own album artists (`TestAlbumArtistFunctionIsTheGoSplit`); flat memory as above.
- [x] 5e. A release's compilation flag reads its listens' inputs one at a time (`EachReleaseInput`) and stops at the first
      that makes it one. Tests: `TestEachReleaseInput`; flat memory (`TestRecomputingACompilationUsesFlatMemory`: 1.7 and
      7.6 MiB with 100 and 800 inputs before).
- [x] 6a. Migration 00004, `stale_entities`: the queue of the derived values to recount (artist name, track title, release
      title, compilation flag), and its store methods (`TestStaleQueue`).
- [x] 6b. `ingest.Service.Recount` drains it: names and compilation flags, in transactions of at most 100 values or about 200 ms,
      so that other writers get in between. Tests (`recount_test.go`): canceled halfway, the rest stays queued; the
      generation moves only when something changed; a value that can't be recounted holds up no other.
- [x] 6c. The import job calls it before storing the outcome, also when it failed after a batch. Tests (`recount_test.go`): the
      names are right when the outcome is stored; a shutdown cancels it at once and the import ends as ok, the rest still
      queued; a panic in it is an error.
- [x] 6d. The sync job calls it, in every mode, also after a failed run that stored pages (`lbsync/recount_test.go`).
- [x] 6e. A start drains what a crash or shutdown left, under the job lock, in the background and without holding readiness
      (`RecountAtStartup`; `ingest/recount_test.go`, `cmd/cassetta/recount_test.go`).
- [x] 6f. Batches queue instead of recounting (A7, two spellings), and so do removals. Tests: 20 batches of one artist, track
      and release recount none of them, the job's end each once (`TestBatchesQueueInsteadOfRecounting`; 21 times each
      before); the property test drains once at the end, and the rebuilt catalog after every batch.
- [x] 7. Re-resolving compares credit lists through a set (A7). The listen limit doesn't bound a credit: LB's own list isn't part
      of it. Test: two credits of 100,000 names (`TestMovedBetweenHugeCredits`, 15 s before, 50 ms now), so a
      cancellation isn't held up either.
- [x] 8. An upload cut off within its magic bytes (A8) is an aborted request at info level (ADR-0025), no 400 `zip`; a
      complete body of 0 to 3 bytes stays that 400. Tests, on a real connection too: `TestAnUploadCutOffInItsMagicBytes`,
      `TestReceiveTellsACutBodyFromAShortOne`. A half-closed client is an aborted request as well, before and after
      the magic bytes: `net/http` gets the same end of file for it as for a hang-up, so the finding's 400 `read` isn't
      possible there.
- [x] 9a. Found by slice 9's bench, part of A7: the queries for a name (credited name, album artist) read every listen of the
      account for each entity while the database has no planner statistics, so during its whole first import.
      `CROSS JOIN` fixes the order. Test: the query plans (`TestNameQueriesLeadWithTheEntity`). 100,000 listens, 30 %
      of them in a second spelling: over 60 s before, 7.4 s now.
- [x] 9b. New, major, found the same way: an album artist's name was recounted by reading every release, since
      `releases.artist_id` had no index, so an export with many album artists, each spelled two ways, took quadratic
      time: 9 s for 16,000 of them (an 8 MB export), hours within the limits. Migration 00005 indexes the columns that
      name an artist, also in `tracks` and `credits`, which the deletion of an unused artist scanned. Tests:
      `TestNameQueriesLeadWithTheEntity`, `TestUnusedArtistsAreFoundByIndex`.
- [x] 9. `make bench`: 30 % second spellings (`synth.Config.Variants`), the recount part of the ingest rate: 12,453
      listens/s (floor 10,000). The worst case, `TestBenchWorstCaseImport`: 4 GiB, 416,512 spellings of one track of
      10,240 bytes each, imported in 5 min 17 s with a peak Go heap of 20 MiB (bound 64; also 20 with 64 and 512 MiB)
      and 85 MiB for the process; one byte over 4 GiB refused after 18 s, nothing stored. **This is the full pass that
      proves A7** (2026-12-22). It needs 12 GiB of free disk space (9 used), else it is skipped with a message; it never
      runs in `make check` or the pre-push hook (`TestCheckRunsNoBench`).
- [x] 10. Pattern search: other per-batch work that grows with the stored listens, other lists of every row. Found and fixed: 9a
      and 9b. Measured and kept: a sync batch that re-maps 1,000 listens cleans up and refreshes the MBIDs of what it
      touched in 0.7 s with 100,000 listens stored and 0.9 s with 400,000; only LB can cause it, at most a page a
      second. The multi-row queries either page (`check`, staging, the queue) or read one entity's or the admin's own
      rows.
- [x] 11. Same-line deferred finding: a shutdown doesn't end an upload being received (`importexport/upload.go:55`, 25).
      Reproduced: serve waited 8 s, cut the connection without an answer and exited 1. Owner, 2026-12-22: an immediate
      503, as for the lock wait, and a clean exit (ADR-0018 amendment). Tests: `TestServeAnswersAnUploadAtShutdown`
      (stalled and trickling, failed before), `TestCloseEndsAnUpload`, `TestInterruptAnUpload`.
- [x] 12. Docs closing: ADR digest (0010, 0013, 0017, 0018, 0028), `docs/architecture.md`, `docs/schema.md`, README. The image
      sets `SQLITE_TMPDIR=/data`, checked by `make docker-test`; not `/data/tmp`, which exists only after the first
      upload.

**Measured (2026-12-22), the owner's real export:** 50,000 listens, 0 undecodable, the largest submitted part 1,846 bytes, 0
over the 10,240-byte limit.

**Checked (2026-12-22), SQLite's temp storage** (slice 5a): the driver is built with `SQLITE_TEMP_STORE=1`, `temp_store` is 0 on
our connections, so sorts go to a temp file. A `GROUP BY` over 100,000 spellings of 9.9 KB wrote a 945 MiB file while the
process's peak memory stayed at 32 MiB. The file goes to `SQLITE_TMPDIR` when set, else `/var/tmp`.

Owner, 2026-12-22:

- **The recount moves out of the batch.** SQLite can't count a spelling without reading its rows, so a batch only queues the
  entities it made stale (`stale_entities`, a work queue and not a counter, ADR-0013), in its own transaction, and
  the job recounts each once at its end. The recount runs on the job's context (a shutdown cancels it; leftovers
  drain at the next start, under the job lock like any other job), before the outcome's write, which keeps its own
  deadline (PR 3). Names and compilation flags can be out of date while a job runs.
- **An over-limit listen counts as `malformed`** (A10's mechanism), so more than 1,000 of them fail an import.
- The two deferred A8 findings on `job.go` stay R1 issues, as in PR 3.

Docs: ADR-0006, -0010, -0013, -0017, -0018 (the limit, citing LB's docs) and -0028, docs/schema.md, the spec (what `malformed`
covers), README, and CLAUDE.md's digest and `make bench` line. Estimate: 26 to 37 commits.

Review (2026-12-22):

- **Areas and passes:** `/code-review` (high) and `/security-review` on the branch diff; one fresh `bug-reviewer` for ingest
  and names (`services/ingest`, `persistence`, migrations 00004 and 00005; ADRs 0003, 0007 to 0010, 0012, 0013, 0028) and one
  for import, sync and startup (`importexport`, `lbexport`, `domain/listen`, `lbclient`, `lbsync`, `main.go`; ADRs 0006,
  0017, 0018, 0020, 0021, 0023, 0025); then one fresh re-review of the fixes, since `/code-review` rated the first
  finding important. Every manifest is complete. `/security-review`: no finding.
- **Fixed**, each with a test that failed first:
  - A value SQLite can't recount because of a full disk rolls the whole transaction back; the values after it were then
    stored outside it or not recounted (97, found by both; `TestRecountGoesPastARolledBackTransaction`).
  - A batch's caches held an entry per credited artist: 264 MiB for 800 crafted listens (minor, 75;
    `TestABatchOfManyArtistsUsesFlatMemory`). They are emptied at 20,000 entries: 11 MiB.
  - A refused upload was answered only once its body ended or its read deadline passed (minor, 80;
    `TestARefusedUploadIsAnsweredAtOnce`), and so was the 503 of a shutdown just before the first read (minor, 65;
    `TestAShutdownBeforeTheFirstRead`).
  - From the re-review: after such an answer the connection stayed open up to 60 s and held a shutdown up, also after a
    413 for a JSON body (minor, 85; the same tests now wait for the hang-up).
  - From the re-review: removing vanished listens had the caches' problem, 101 MiB for 800 crafted listens (minor, 60;
    `TestRemovingManyArtistsUsesFlatMemory`).
  The re-review found only minor ones, so no further pass (ADR-0023).
- **Dropped:** a number or `null` spelled differently by LB and an export could change the size verdict (20): nothing shows that
  LB spells them differently.
- **Not fixed, older than this PR:** a stalled JSON body holds a shutdown up for 8 s (60, in the table above; PR 5).

Handoff (2026-12-22):

- **Done:** every slice above. A5, the three A7 findings and A8's short upload are closed, and so are A8's upload at a
  shutdown (deferred before) and half of the deferred A3 finding on refused uploads.
- **Checked with the owner's export:** 50,000 listens read, 0 malformed, a second import inserts 0, `cassetta check` is clean and
  the queue empty; every artist, track and release name equals main's. An import killed at 21,000 listens left 57 values
  queued; the restart recounted them, and importing again gave the same names.
- **`make bench`, all of it, passes** (some of it while tests ran): 12,052 listens/s ingested, 11,640 with the bounded caches
  (floor 10,000); the import of 1M listens peaks at 6 MiB of Go heap; every stats query is within its budget with
  migration 00005; the 4 GiB import again: 5 min 42 s, 24 MiB of Go heap, and **a peak RSS of 94 MiB** for
  the whole process (`VmHWM`; 35 MiB before the import; 85 MiB in the first run). It may grow by 256 MiB at most
  (`maxImportRSS`). `make docker-test` passes.
- **Behaviour to know about:** an import stays `running` while its names are recounted, about 5 s for 1M listens. Over 1,000
  listens over the limit fail an import. One crafted batch can still hold the writer for over ten seconds, and
  other writes, such as a sign-in, wait for it (deferred to R1, in the findings table).
- **PR:** [#18](https://github.com/tilnp/cassetta/pull/18), 30 commits, under the 80 limit.
- **Next:** the owner's review of this PR; then PR 5, `fix/http-core`, from `main`.
- **Open questions:** none. The stalled JSON body at a shutdown goes into PR 5 (owner, 2026-12-22).

#### 5. `fix/http-core` (Sonnet; `/security-review`: HTTP)

Findings:

- A2 `CONNECT host:443` gets the ServeMux's text/plain 404 and `GET *` its empty 400, minor, 90
  (`internal/api/router.go:17`).
- A2 a huge invalid `timeframes` array costs O(n²) and a 400 of tens of MB, minor, 75
  (`internal/api/validate.go:143`).
- A2 an unclean path with a path parameter (`//api/syncs/5`) gets a 400 instead of the redirect, minor, 70
  (`internal/api/validate.go:64`).
- A2 the request method is logged as sent, minor, 50 (`internal/api/accesslog.go:56`; `problem.go:114`, `:122`,
  `:134`; `recover.go:28`).
- A3 `GET /api/settings` reads the settings before the rebuild status, minor, 55 (`internal/api/settings.go:24`).
- A3 a leap second gets a 400 that names no field, minor, 50 (`internal/api/syncs.go:26`; `binding.go:57`).
- A3 the spec says the guest heatmap is off on a new installation, minor, 45, owner-accepted
  (`docs/api/openapi.yaml:684`; the `AuthorizeHeatmap` comment in `internal/services/period/period.go`).
- A3 a JSON body that stalls holds a shutdown up for 8 s, and `serve` exits 1, minor, 60 (`StrictJSON` in
  `internal/api`; found in PR 4's review).

Owner, 2026-12-22: the stalled JSON body is handled like an upload (ADR-0018, "an upload at shutdown"): it stops at once
when the server is told to stop, with a 503, and the exit is clean.

Owner, 2026-12-22 and 2026-12-23:

- An answer closes the connection whenever its request's body wasn't read to its end, not only for an upload.
- A 400 lists at most 100 failures; the rest is left out without a note.
- `OPTIONS *` keeps its empty 200; `GET *` is a 400 (RFC 9112, section 3.2.4).
- Two findings of the reviews, older than this PR, are fixed here too: a client that never reads its answers, and a sign-in
  queued at a shutdown.

Slices (each test failed first; docs/TODO.md was edited only in the closing commit, since `fix/web-session` ran in parallel):

- [x] 1. Plan check against ADR-0004, -0014, -0020 and -0025; amendments to ADR-0020 and -0025.
- [x] 2. An unread body never delays the answer, on any route (`TestARefusedBodyIsAnsweredAtOnce`,
      `TestABodyThatWasReadKeepsTheConnection`).
- [x] 3. A JSON body still being received at a shutdown gets an immediate 503 and `serve` exits 0; 8.3 s and exit 1 before
      (`TestServeAnswersAJSONBodyAtShutdown`, `TestStrictJSONAtAShutdown`).
- [x] 4. `CONNECT` and `GET *` get problem+json (404, 400) (`TestRequestTargetsOutsideTheRoutes`).
- [x] 5. `OPTIONS *` passes through the handler: headers, request id, log line (the same test; deferred before).
- [x] 6. A 400 of bounded size, in linear time: over 30 s before, 1.1 s for the whole test now; `maxItems: 100` in the spec.
- [x] 7. `//api/syncs/5` and `//api/imports/5` get the redirect (`TestUncleanPathsWithAParameter`).
- [x] 8. A method that isn't standard is logged as `other` (`TestLogsNameOnlyKnownMethods`).
- [x] 9. A failed response write is logged as aborted (`TestFailedWriteOfAStartedResponseIsNotA500`; deferred before).
- [x] 10. Settings: the rebuild status is read before the settings (`TestSettingsWhileARebuildEnds`).
- [x] 11. A leap second names `/from` or `/to` (`TestALeapSecondNamesItsField`).
- [x] 12. The spec says the guest heatmap is on by default.
- [x] 13. Pattern search: a page or file whose write fails is logged as aborted too (`TestFailedWriteOfAFileIsAborted`).
- [x] 14. From the review: a client that asked for the close itself still gets its refusal, complete at once; a reset before
      (`TestARefusedBodyOfAClosingClientIsReadOn`, `TestARefusalIsCompleteWhileTheServerReadsOn`,
      `TestAnAnswerWithoutALengthDoesntWaitForTheBody`). It closes the rest of the deferred A3 finding on uploads.
- [x] 15. From the review: the time to answer starts after the body (`TestASlowBodyLeavesTimeForTheAnswer`).
- [x] 16. From the review: writes still stuck 6 s into a shutdown are cut off; 8 s and exit 1 before
      (`TestRunCutsOffAStuckWrite`, `TestServeStopsForAClientThatNeverReads`).
- [x] 17. From the review: a sign-in queued for a verification slot gets its 503 at once at a shutdown, ADR-0015 amendment
      (`TestALoginWaitingForASlotAtAShutdownIsRefused`).
- [x] 18. From the re-review: the body of a request for a page is ignored, as for an API operation that takes none
      (`TestARefusedBodyIsAnsweredAtOnce`).

Docs: ADR-0015, -0020 and -0025, CLAUDE.md's digest, `docs/architecture.md`, `docs/api/openapi.yaml`.

Review (2026-12-23):

- **Areas and passes:** one fresh `bug-reviewer` for routing, validation, errors and logs (ADRs 0004, 0014, 0015, 0020, 0023,
  0025) and one for bodies and the shutdown (ADRs 0015, 0018, 0020, 0021, 0023, 0025); `/code-review` (high) and
  `/security-review` on the branch diff; one fresh re-review of `services/auth` and the shutdown (ADRs 0015, 0018, 0020, 0021,
  0025), since slice 17 touches the security area. Every manifest is complete. `/security-review`: no finding.
- **Findings:** 14, all minor except two that `/code-review` rated important, both in slice 14 before it was committed.
- **Fixed**, each with a test that failed first: slices 13 to 18; `/code-review`'s two and one of the re-review are part of
  slice 14. No re-review after those: the re-review ran on the first two, and the rest are minor (ADR-0023).
- **Not fixed:** the sign-out that waits for the writer (65), a reset with `Expect: 100-continue` (50), queued statistics (30),
  two overlapping timezone changes (30), and the unchecked `schema.d.ts` (95): the findings table has all five.

Handoff (2026-12-23):

- **Done:** every slice above; the eight planned findings are closed, and three deferred ones.
- **Behaviour to know about:** a request still being answered 6 s into a shutdown loses its answer (8 s before).
- **PR:** [#19](https://github.com/tilnp/cassetta/pull/19), 19 commits, under the 80 limit. `make check` and `make docker-test` pass.
- **Next:** the owner's review of this PR; then PR 6, `fix/startup-config`, from `main`.
- **Open questions:** none. The owner decided both on 2026-12-23: the sign-out that waits for the writer is fixed in PR 6,
  and the `schema.d.ts` check joins PR 7.

#### 6. `fix/startup-config` (Sonnet; `/security-review`: auth, trusted proxies) — done, [PR #20](https://github.com/tilnp/cassetta/pull/20)

Findings:

- A1 `serve` on a database with a newer schema, minor, 40, owner-decided (ADR-0029) (`cmd/cassetta/main.go:218`).
- A1 IPv4-mapped trusted proxies never match, minor, 45, owner-accepted (`internal/config/config.go:209`).
- A3 a sign-out, and a sign-in's session writes, wait for the database writer without a limit, minor, 65
  (`internal/services/auth/auth.go`, `login.go`).
- The docs item `docs/deploy.md`, upgrading (ADR-0029).

Owner, 2026-12-23:

- The sign-out's and the sign-in's wait for the writer: a 503 after 30 s, and at once at a shutdown. Import batches hold
  the writer for 13 to 17 s (measured), so 10 s would fail normal sign-ins during an import; 30 s stays under the 60 s
  write deadline, after which the answer is lost anyway. The 10 s wait for a verification slot stays (another resource).
- The saves of the sync schedule and the guest access wait the same way: the same two limits, in this PR if a failing
  test reproduces it. First-run setup keeps its wait: without an account no long job holds the writer.
- One mechanism: PR 5's bounded wait for a slot is generalized and reused, not copied.
- A deferred finding on the same lines joins only if a failing test reproduces it (question 48's rule): A1 SIGTERM during
  startup (40).

Slices (each test fails first, unless it says otherwise):

- [x] 1. Plan check against ADR-0015, -0021, -0024, -0025 and -0029. ADR-0024 doesn't list the trusted proxies' rules: no
      change there.
- [x] 2. A newer schema: `serve` exits 1 before any write; its one error line names both versions and no path; every
      table is unchanged (`TestServeRefusesANewerSchema`, `TestMigrateRefusesANewerDatabase`).
- [x] 3. The same version and an older one still start, the older one migrated
      (`TestServeStartsOnTheSameAndAnOlderSchema`). Passes before too.
- [x] 4. Reproduced: SIGTERM during startup exits 0 (`TestServeStoppedDuringStartupExitsZero`).
- [x] 5. Trusted proxies: an IPv4-mapped prefix (`::ffff:10.0.0.0/104`) is refused at startup with a message to write
      the IPv4 form (`TestIPv4MappedTrustedProxiesAreRefused`).
- [x] 6. A sign-out whose cookie names no session never waits for the writer
      (`TestLogoutOfAnUnknownTokenDoesntWaitForTheWriter`).
- [x] 7. The bounded wait for a verification slot becomes a shared helper, `internal/services/boundwait`, without a change
      in behaviour (its own tests; the sign-in's pass unchanged).
- [x] 8. A sign-out's wait for the writer is bounded, 503 in the spec (`TestLogoutWaitingForTheWriter`,
      `TestServerStopsWhileASignOutWaits`).
- [x] 9. A sign-in's session writes share one such wait (`TestALoginWaitingForTheWriter`).
- [x] 10. Reproduced: the saves of the schedule and the guest access (`TestSavesWaitingForTheWriter`).
- [x] 11. `docs/deploy.md` with an upgrading section: stop, copy the database (with `cassetta.db-wal` if it is there),
      upgrade; going back means the old image with that copy (ADR-0029). R1 writes the rest. Done when README links to it
      and every command has been run once on a throwaway volume.
- [x] 12. From the review: the guide compares the copy with the database, and going back moves the newer database aside
      instead of deleting it (a copy cut off by a full disk, reproduced on a throwaway volume).
- [x] 13. From the review: the sign-in form's 503 says that Cassetta is busy; it blamed too many sign-ins
      (`LoginPage.test.tsx`).
- [x] 14. From the review: a request's write that has the writer runs to its end, so a 503 means that nothing was stored,
      and a sign-in's session writes are one transaction (`TestAWriteThatHasTheWriterIsFinished`,
      `TestAFailedLoginKeepsThePreviousSession`, `TestStartSessionReplacesThePreviousOne`).
- [x] 15. From the review: a sign-out with an expired session never waits for the writer
      (`TestLogoutOfAnExpiredSessionDoesntWaitForTheWriter`).
- [x] 16. From the re-review: the limits also bound the wait for SQLite's write lock while another process holds it; it took
      the 5 s of `busy_timeout` (`TestAWriteWaitsForAnotherProcessOnlyAsLongAsItsContext`).
- [x] 17. From the re-review: a write that fails for its own reason after its wait has ended is reported as that failure, not
      as a wait that took too long or a client's hang-up (`TestDo`).
- [x] 18. From the second re-review: `TestAWriteThatHasTheWriterIsFinished` no longer depends on timing (3 of 480 runs failed
      on a loaded machine): the write itself says when it runs.
- [x] 19. From the second re-review: a write lock that another process holds for the 5 s of `busy_timeout` gives the generic
      503, not a 500 (`TestAWriteWaitsForAnotherProcessOnlyAsLongAsItsContext`).
- [x] 20. From the owner's review (2026-12-23): a sign-in whose cleanup of the expired sessions fails still succeeds, with a
      warning; slice 14 had put the cleanup into the sign-in's transaction. One whose previous session can't be deleted is
      still refused (`TestAFailedCleanupOfExpiredSessionsStillSignsIn`, `TestAFailedLoginKeepsThePreviousSession`,
      `TestLoginBoundsTheCleanup`).

Docs: ADR-0015 (amendment), ADR-0029, the ADR index, CLAUDE.md's digest, `docs/architecture.md`, `docs/deploy.md`, README,
`.env.example`.

Review (2026-12-23):

- **Areas and passes:** one fresh `bug-reviewer` for startup, configuration, migrations and the guide (ADRs 0003, 0015, 0021,
  0023, 0024, 0029) and one for `services/auth`, `boundwait`, the settings saves and the session API (ADRs 0004, 0015, 0020,
  0023, 0025); `/code-review` (high) and `/security-review` on the branch diff at slice 15; two fresh re-reviews of the
  sign-in, the sign-out and the writer (ADRs 0003, 0013, 0015, 0020, 0023, 0025), after slices 12–15 and after 16–17. Every
  manifest is complete. `/security-review`: no finding.
- **Findings:** 12, two of them found by both `/code-review` and a `bug-reviewer`. `/code-review` rated those two important
  (slice 14); the first re-review rated one major: a new test of slice 14 that always failed, which also blocked the push.
  The rest are minor.
- **Fixed**, all 12: slices 12 to 19, that test in a commit of its own, and two texts (the README said "address" for a CIDR;
  the guide now says that going back brings old sessions back). Each code fix has a test that failed first. No re-review
  after slices 18 and 19: both are minor and neither is in `services/auth` or `boundwait`.
- **After the owner's review:** a third fresh re-review, of slice 20 (ADRs 0015, 0020, 0023, 0025), manifest complete: no code
  defect, one minor finding (two texts still said that the cleanup waits 30 s), fixed.
- **Dropped or not fixed:** none.

Handoff (2026-12-23):

- **Done:** every slice above; the three planned findings are closed, and the deferred SIGTERM one. `docs/deploy.md` was walked
  through with real images: upgrade, a refused start, going back, a full disk and a missing copy.
- **Behaviour to know about:**
  - a login whose password is still being verified at a shutdown has 1 s for its session writes, so it still gets its answer;
    a request that already waits for the writer gets the 503 at once;
  - a sign-in whose previous session can't be deleted is refused (it only logged a warning before); a failed cleanup of the
    expired sessions still only logs one;
  - a write lock held by another process gives the 503 after SQLite's own 5 s, not after 30 s.
- **PR:** [#20](https://github.com/tilnp/cassetta/pull/20), 24 commits, under the 80 limit. `make check` and `make docker-test` pass.
- **Next:** the owner's review of this PR; then PR 7, `fix/lint-coverage`, from `main`.
- **Open questions:** none.

#### 7. `fix/lint-coverage` (Sonnet) — done, [PR #21](https://github.com/tilnp/cassetta/pull/21)

Findings:

- A14a the layer test ignores build-tagged files, minor, 85 (`internal/archtest/archtest_test.go:37`;
  `archtest.go:87`).
- A14a the zone lint misses `t.Local()` and `time.Now().Location()`, minor, 60 (`internal/archtest/fold.go:70`).
- A14b `make sqlc-check` doesn't see an orphaned generated file, minor, 60 (`Makefile:73`;
  `internal/buildtest/sqlc_test.go:24`).
- A14b a pre-push hook test's stand-in `gate.sh` outlives a killed test binary, minor, 90, found 2026-12-23
  (`internal/buildtest/prepush_test.go:646`).
- A14b `web/embed.go` is never format-checked, linted or vetted, minor, 55 (`.golangci.yml:8`, `:13`, `:20`).
- A14b nothing checks `web/src/api/schema.d.ts` against the spec, though ADR-0004 says a stale generated file fails the gate,
  minor, 95, found in PR 5's review; the owner put it here (2026-12-23).

Owner, 2026-12-23 (plan approved):

- `schema.d.ts`: the check exists, `web/src/api/schema.test.ts` (since 2026-12-12, run by `make check`), and the finding missed
  it. It is dropped once a temporary spec change has been seen to fail that test; if it doesn't fail, it becomes a fix.
- The zone lint stays syntactic: it reports every call without arguments to a method named `Local` or `Location`, whatever
  the type. Types would need a new dependency. A time that is in the host's zone implicitly (`time.Now().Hour()`) still
  passes: a known limit.
- Of the deferred findings only the `web` half of A14a's "fixed directories" (30) is on a planned line; it joins if a failing
  test reproduces it (question 48's rule).

Slices (each test fails first, unless it says otherwise):

- [x] 1. Plan check against ADR-0002, -0003, -0004, -0014 and -0023.
- [x] 2. The layer test sees build-tagged files: in a fixture module, an `e2e` file in an api package that imports persistence,
      one in a domain package that imports a service, and a file without the tag are all reported
      (`TestLayerRulesSeeTaggedFiles`).
- [x] 3. Reproduced: the layer test sees `web/`; a fixture `web` package that imports `persistence/sqlite` is reported (the
      same test).
- [x] 4. The zone lint: `t.Local()` and `time.Now().Location()` outside `internal/domain/time` are reported; a field, a method
      declaration and a call with arguments of those names are not (`TestCheckZoneLoadingReportsEachUse`).
- [x] 5. `sqlc-check` fails for a query file removed or emptied while its generated file stays, and names that file. The
      developer deletes it: `make gen` deletes nothing (`TestSQLCCheckFailsWhenStale`).
- [x] 6. `web/embed.go` is formatted, linted and vetted, by the pre-commit hook too, and only the top-level `local/` is
      excluded (`TestLintCoversTheWebPackage`).
- [x] 7. `schema.d.ts`: with one word of the spec changed and no `make gen`, `web/src/api/schema.test.ts` failed; reverted. The
      finding is dropped. No code.
- [x] 8. Hook test stand-ins end with their test binary: after a SIGKILL of the binary no process of the hook's group is left
      within 10 s (`TestPrePushStandInsEndWithTheTestBinary`).
- [x] 9. From the review: slice 8's own child process ends when the test that started it is gone; it could have leaked the
      same way (the same test).
- [x] 10. From the review (45 and 25, on slice 2's own lines, reproduced): the layer test lists the module once per build, `e2e`
      and `bench` apart, so a file for `e2e && !bench` is seen, and the fixture covers `bench` too
      (`TestLayerRulesSeeTaggedFiles`).
- [x] 11. From the review (20, on slice 4's own line, reproduced): the zone lint sees `(t.Local)()` too
      (`TestCheckZoneLoadingReportsEachUse`).
- [x] 12. From the review: `sqlc-check` compares with what sqlc generates, instead of looking for a query's name: it passed for
      queries commented out under their names, and refused sqlc's other form of a name (`TestSQLCCheckFailsWhenStale`,
      `TestSQLCGeneratesEveryFile`).
- [x] 13. From the review: `make help` lists the targets with a digit in their name too (`TestMakeHelpListsEveryTarget`).
- [x] 14. From the review: `schema.test.ts` compares with the generator's output instead of a file in a temp directory, which it
      never deleted (one more in `/tmp` per run). Seen by hand before and after; no test of its own.

Docs: ADR-0002, -0003 and -0014 (what the checks cover), CLAUDE.md's golangci-lint command.

Review (2026-12-23):

- **Areas and passes:** `/code-review` (high) on the branch diff at slice 8; after slice 9 one fresh `bug-reviewer` for the lint
  and layer rules (ADRs 0002, 0010, 0014, 0023) and one for the build, the hooks and their tests (ADRs 0003, 0004, 0020,
  0023, 0026). Both manifests are complete. `/security-review` doesn't apply: no auth, import, backup, outbound HTTP, runtime
  SQL or guest visibility in the diff.
- **Findings:** 10. `/code-review` rated its one important (slice 9), which both reviewers' tree already had fixed; the other
  nine are minor, so no re-review.
- **Fixed:** 8, in slices 9 to 14. Three of them were below 50, on this PR's own lines, and reproduced (slices 10 and 11).
- **Deferred:** 2, both older than this PR and below 50: the test cache of a filtered layer test, and layer skips through a
  package outside the layers (the findings table).
- **Dropped:** none of these; of the planned findings `schema.d.ts` (slice 7).

Handoff (2026-12-23):

- **Done:** every slice above; five planned findings and the `web` half of a deferred one are closed, one is dropped.
- **Behaviour to know about:** `make gen` deletes nothing, so after a query file is removed `make sqlc-check` fails until the
  generated file it names is deleted by hand. The zone lint reports any call `x.Location()` or `x.Local()` without arguments,
  also of a type that has nothing to do with time.
- **PR:** [#21](https://github.com/tilnp/cassetta/pull/21), 15 commits, under the 80 limit. `make check` and `make docker-test` pass.
- **Next:** the owner's review of this PR; then PR 8, `fix/sync`, from `main`.
- **Open questions:** none.

#### 8. `fix/sync` (`/security-review`: outbound HTTP) — done, [PR #22](https://github.com/tilnp/cassetta/pull/22)

Findings:

- A10 one undecodable listen fails its whole LB page, minor, 35, owner-accepted (`internal/lbclient/listens.go:47`;
  ADR-0017 amendment of 2026-12-20).
- A9 scheduled syncs stop after the host clock is corrected backwards, minor, 50
  (`internal/services/lbsync/scheduler.go:148`, `:159`).

Owner, 2026-12-23 (plan approved):

- **The clock:** the next run is planned from the current clock and skips only the scheduled time that already ran. No tolerance.
  The gap between two syncs over a correction then stays under three intervals. The plan had said two; the review showed
  three, and the owner kept the rule and had the bound corrected (2026-12-23).
- **A stored listen whose LB copy is undecodable:** the rule for every malformed listen holds. A full or range sync counts the
  copy as rejected and removes the stored listen, within the vanished guard: an accepted limit (ADR-0017).

Slices (rewritten in the plan check of 2026-12-23; each one: failing test, fix, whole suite and `make check`, commit):

- [x] 1. Plan check against ADR-0006, -0017, -0020 and -0025 and docs/schema.md (no schema change). New: slice 2, since the
      walk pages by a malformed listen's time and both readers of it decode strictly; slice 6, since a run on the wrong clock
      stops the syncs too.
- [x] 2. The time and msid of an undecodable listen read (`internal/domain/listen/lbjson.go`): a lone surrogate escape, invalid
      UTF-8 or a duplicate member elsewhere in it doesn't hide them; a duplicated or mangled one stays unread
      (`TestListenedAtOfLB`, `TestRecordingMSIDOfLB`). Fails today.
- [x] 3. A page with such a listen (`internal/lbclient/listens.go`), each of the three kinds: the page is returned, the walk yields
      the listen once as malformed, and a sync in every mode is ok, stores the others, counts one `malformed` and logs PR 4's
      line without a submitted value or decoder text (`listens_test.go`, `walk_test.go`, `lbsync/full_test.go` with `lbfake`).
      Fails today as `upstream`. Everything outside a listen stays strict: `upstream` (pinned).
- [x] 4. The accepted limit pinned: a full sync removes a stored listen whose LB copy is undecodable, passes its count check, and
      refuses the swap over the guard (`lbsync/full_test.go`). Test only.
- [x] 5. The clock set back while the scheduler waits: the hourly check plans again and logs it, and the next scheduled sync runs
      (`lbsync/scheduler_test.go`, a fake clock). Fails today.
- [x] 6. The clock set back after a run on the wrong clock: the next scheduled time runs; a step back of seconds doesn't run the
      same one twice (pinned). Fails today.
- [x] 7. Pattern search. Found and fixed: `/readyz`'s `lastSync` was the run with the latest `finished_at`, so one that finished
      while the clock was ahead hid every later run, failed ones too; now the highest id
      (`TestLastSyncAfterTheClockWasSetBack`, failed before). Other strict decodes read one value (`user.json`,
      `listen-count`), one listen or our own data. Rate limits, the login backoff and LB's pacing compare `time.Now` values,
      which a correction doesn't move. Out of scope, deferred: a session signed in while the clock was ahead (A4 in the
      findings table).
- [x] 8. Docs closing: ADR-0017 (implemented; the clock rule), the spec's `malformed`, CLAUDE.md's digest.
- [x] 9. From the review (60, older, on slice 3's own function): a page of more listens than were asked for is `upstream`. Before,
      a second cut off by one passed for whole, so a full sync could remove its unfetched stored listens, and 16 MiB of tiny
      elements decoded into gigabytes (`TestWalkRefusesAPageLongerThanAskedFor`, `TestListensOfAnEndlessListUsesBoundedMemory`;
      both failed before).
- [x] 10. From the review (80, a test gap): the clock stepped back by seconds during a run doesn't run its time twice
      (`TestSchedulerRunsAScheduledTimeOnceWhenSetBackDuringTheRun`; fails without the skip). Test only.
- [x] 11. From the review (88): the bound on the gap corrected to three intervals, with the sequence that reaches it pinned
      (`TestSchedulerRunsWithinThreeIntervalsOfACorrection`). Test and docs only.

Same-line deferred findings: none of A9's or A10's is on a line this PR changes (question 48's rule).

Docs: ADR-0017 (the amendment of 2026-12-20 implemented, a new one of 2026-12-23), the spec's `malformed`, CLAUDE.md's digest.

Review (2026-12-23):

- **Areas and passes:** `/code-review` (high) and `/security-review` on the branch diff at slice 8: no finding from either. One
  fresh `bug-reviewer` for the LB decoding (`lbclient`, `domain/listen`, `lbfake`, the sync queries; ADRs 0006, 0017, 0018, 0020,
  0021, 0025) and one for the sync service (`lbsync`; ADRs 0006, 0014, 0017, 0020, 0023, 0025). Both manifests are complete.
- **Findings:** 6, all minor, so no re-review (ADR-0023).
- **Fixed:** 3, in slices 9 to 11.
- **Deferred:** 3, all older than this PR and below 50, in the findings table (A9 a schedule change just after a suspend, A10 the
  incremental bound after a sync with the clock ahead, A10 a username of dots); one more from slice 7 (A4, sessions).
- **Dropped:** none.

Handoff (2026-12-23):

- **Done:** every slice above; both planned findings are closed, and two more of the same causes (`lastSync`, an overlong page).
- **Behaviour to know about:** a full or range sync that failed on an undecodable listen now succeeds, and removes the stored
  listen it is a copy of, if there is one, within the vanished guard.
- **PR:** [#22](https://github.com/tilnp/cassetta/pull/22), 12 commits, under the 80 limit. `make check` and `make docker-test` pass.
- **Next:** the owner's review of this PR; then PR 9, `fix/web-session`, from `main`.
- **Seen, not fixed here** (another area; proposed as a PR of its own): `TestALoginWaitingForTheWriter` in `services/auth` (PR 6)
  can fail on a busy machine, 6 of 144 runs under load. The test signs in again on a service it has already told to stop, so the
  result depends on timing; the product is right to refuse. `make check` passes when nothing else runs. **Fixed** in
  `fix/flaky-login-test` (test only): it signs in again on a service of its own. 200 runs each at `-race -cpu 1,4` with every
  core busy, old and new test side by side: 48 of 400 failed before, 0 of 400 after.
- **Open questions:** none.

#### 9. `fix/web-session` (`/security-review`: sessions, guest visibility) — done, [PR #24](https://github.com/tilnp/cassetta/pull/24)

Findings:

- W1 an upload that gets a 401 shows "Something went wrong", not the sign-in page, minor, 75
  (`web/src/api/upload.ts:53`; the 401 handling in `web/src/api/query.ts:11` sees only queries and mutations).
- W1 with / open after the session expires, the page keeps the admin view over guest data, minor, 50
  (`web/src/api/viewer.ts`, `session.ts`).
- W2 `/login?next=%2Flogin` keeps the admin on the sign-in form, minor, 50
  (`web/src/features/auth/LoginPage.tsx:16`, `next.ts:4`).

Owner, 2026-12-23 (plan approved):

- **How `/` notices:** while the cached role is the admin's, the app asks `GET /api/session` every minute and on focus, as it
  does for the viewer, whose answer has no role. No API change. The admin view may stay for up to a minute.
- **An upload that runs when the session ends is canceled** with the admin view: accepted. The server checks the session only
  at the upload's start, so it would have finished before.
- **Polls and the idle limit** (ADR-0015): not decided here; decided later the same day: no change (A4 in the findings table).

Slices (each one: failing test, fix, whole web suite and `make check`, commit):

- [x] 1. Plan check against ADR-0005, -0012, -0014, -0015 and -0025 (no schema, spec or ADR change). New: slice 3, since a failed
      background check would replace a form, and slice 5, a race that slice 4 makes possible. Two R1 issues recorded (A4).
- [x] 2. An upload's 401 switches to the guest role and the sign-in form, as any other 401
      (`web/src/features/import/ImportSection.test.tsx`). Fails today.
- [x] 3. A failed background session check keeps the page and what was typed; a failed first one still shows the error
      (`web/src/api/staleSession.test.tsx`). Fails today.
- [x] 4. An expired session with / open: the next check, after a minute or on focus, turns the page to the guest view and drops
      the admin's answers; a guest's page doesn't poll the session (`staleSession.test.tsx`). Fails today.
- [x] 5. A session check answered late doesn't undo a sign-in or sign-out, nor drop the new session's answers (`staleSession.test.tsx`). Fails after slice 4.
- [x] 6. `next=/login`, in every spelling the router takes for it, isn't a safe next; after signing in the admin lands on /
      (`web/src/features/auth/next.test.ts`, `LoginPage.test.tsx`). Fails today.
- [x] 7. Pattern search, nothing new found: the upload is the only request outside the query client. The other views that a failed
      background refetch replaces are polled ones: the settings' is the deferred W2 finding, the runs' and the import job's
      keep polling, recover and hold no input. No other `next` leads back to a form. docs/architecture.md updated.
- [x] 8. From the review (50): when the first session check failed while the other answers came, `/` never asked for the session
      again, and a later "guest" kept what had been fetched as the admin. Asked again unless the role is a guest's, and the
      answers dropped (`staleSession.test.tsx`; failed before).
- [x] 9. From the review (55, older; guest visibility, ADR-0012): a guest's page kept charts it had asked for while another tab of
      the same browser was signed in, hidden artists included. The statistics are dropped when what the viewer may use changes
      (owner, 2026-12-23; not by polling the session). A new day alone drops nothing (`staleSession.test.tsx`; failed before).
- [x] 10. From the re-review: slice 8's checks replaced a settings page's error, and its Try again, every minute (50); only the
      overview, which shows no such error, asks again now. And slice 9 had hidden slice 8's drop from its test (85): the test
      triggers the session's check alone and fails without the drop (`staleSession.test.tsx`).

Same-line deferred findings: none is on a line this PR changes (question 48's rule).

Docs: docs/architecture.md (the web client's session handling).

Review (2026-12-23):

- **Areas and passes:** `/code-review` (high) and `/security-review` on the diff at slice 7, no finding from either; one fresh
  `bug-reviewer` for the web client's session handling, sign-in and upload (ADRs 0005, 0012, 0014, 0015, 0025). Slice 9 counts
  as a security fix (owner), so another `/security-review` (no vulnerability) and a fresh re-review followed. Both
  manifests are complete. Slice 10's fixes are minor: no third pass (ADR-0023).
- **Findings:** 7, all minor. **Fixed:** 4, in slices 8 to 10, each with a test that failed before.
- **Deferred:** 2, both older and below 50, in the findings table (W2: a sign-out that fails after leaving the page; mounted
  views that don't ask again after a second sign-in).
- **Dropped:** 1: a large upload's 401 lost to a connection reset (25). Chromium showed the sign-in form in 5 of 5 uploads of
  300 MB with an ended session. Other browsers weren't tried.

Accepted limits: another tab that signs in and out between two of a guest page's viewer checks (a minute apart, and on focus
once the last is 30 s old) goes unnoticed, and what that page asked for in between stays until it is asked for again. While
the server can't be reached, or answers the checks with errors, the page stays as it is.

Handoff (2026-12-23):

- **Done:** every slice above; the three planned findings are closed.
- **PR:** [#24](https://github.com/tilnp/cassetta/pull/24), 11 commits, under the 80 limit. `make check` and `make docker-test` pass. Checked in Chromium against the
  real server too, not in Firefox or Safari.
- **Next:** the owner's review of this PR; then PR 10, `fix/web-views`, from `main`.
- **Open question, since decided** (owner, 2026-12-23; A4 in the findings table): background polls count as session activity; the
  30-day absolute limit (ADR-0015) caps it. No change.

#### 10. `fix/web-views` (`/security-review`: import, what a guest's page asks for) — done, [PR #25](https://github.com/tilnp/cassetta/pull/25)

Findings:

- W2 a sync stopped by the vanished guard shows "5,000 removed", minor, 70
  (`web/src/features/settings/SyncCard.tsx:48`).
- W2 a 409 before setup says another job is running, minor, 60 (`web/src/features/settings/SyncCard.tsx:79`;
  `import/ImportSection.tsx:62`); question 49: these 409s get problem types of their own (ADR-0025 amendment).
- W2 "Schedule saved." stays after an unsaved change, minor, 60 (`web/src/features/settings/ScheduleForm.tsx:64`;
  `SyncCard.tsx:131`).
- W3a the heatmap tooltip stays on the hovered day while arrow keys move focus, minor, 70
  (`web/src/features/home/Heatmap.tsx:242`).
- W3b the top-25 dialog closes when a press starts inside it and ends over the scrim, minor, 60
  (`web/src/features/home/TopModal.tsx:122`).
- W3b top lists never refresh while the overview stays open, minor, 50 (`web/src/features/home/TopList.tsx:78`;
  `HomePage.tsx:29`); question 47: refetch on visibility and every 15 minutes while visible.
- A6 the guest access hint, minor, 55, owner-decided (`web/src/features/settings/GuestAccessCard.tsx`;
  `docs/design.md`, Guest access).
- W3a the custom range's error isn't linked to its fields, minor, 45, owner-decided (`web/src/features/home/TimeframePicker.tsx`).
- With a failing test only: W2 the sign-in error isn't linked to the password field, minor, 40
  (`web/src/features/auth/SignInForm.tsx`; the same pattern); W2 a failed settings poll drops the card, minor, 35 (its cause is
  `QueryView`, which slice 13 changes); W3b a double click closes the dialog it opened, minor, 35 (question 48).

Owner, 2026-12-23 (plan approved):

- **The 409 types:** `job-running` wherever the job lock or the upload guard refuses (sync, import, the timezone change),
  `setup-required` and `account-changed`. A second `POST /api/setup` stays the generic 409.
- **A failed background refresh keeps the data shown**, everywhere (`QueryView`): the error shows only when nothing has loaded.
- **"Becomes visible" means every time**, without the viewer's 30 s threshold: the server caches these answers.
- Still deferred: `ScheduleForm`'s 400 that shows nothing (W2, 45); its line isn't changed here.
- **Reminder:** after this PR is merged, run `/graphify . --update`.

Slices (each one: failing test, fix, whole suite of the layer and `make check`, commit):

- [x] 1. Plan check against ADR-0005, -0012, -0014, -0015, -0017, -0018 and -0025, and docs/design.md. ADR-0025 is amended (slice 2). M11a's
      requirement, the R1 decision and the graphify reminders recorded.
- [x] 2. The 409 types, server (question 49; spec first): each type with its fixed title and detail, a plain conflict generic
      (`problem_test.go`, `syncs_test.go`, `upload_test.go`, `settings_test.go`, `setup_test.go`, the services' tests);
      docs/api/problems.md, ADR-0025 amended. Fails today.
- [x] 3. The 409 types, client: a message per type, `setup-required` with a link to /setup (`SyncCard.test.tsx`,
      `ImportSection.test.tsx`, `problems.test.ts`). Fails today.
- [x] 4. Vanished: a failed run's `vanished` reads as what would have been removed (`SyncCard.test.tsx`). Fails today.
- [x] 5. "Schedule saved." goes when a choice changes, also during the save (`ScheduleForm.test.tsx`). Fails today.
- [x] 6. "Sync started." goes when the run it started has ended, ok or failed (`SyncCard.test.tsx`; `sync.spec.ts`). Fails today.
- [x] 7. The tooltip follows the active day under arrow keys (`Heatmap.test.tsx`). Fails today.
- [x] 8. The dialog stays open when a press starts inside and ends on the scrim; a click on the scrim still closes it
      (`TopModal.test.tsx`; a real drag in `home.spec.ts`). Fails today.
- [x] 9. A double click on "Show more" leaves the dialog open (`home.spec.ts`), only if the test fails today: it did, in Chromium.
- [x] 10. The custom range's error is linked to its fields and marks them invalid (`TimeframePicker.test.tsx`). Fails today.
- [x] 11. The sign-in error is linked to the password field (`LoginPage.test.tsx`), only if the test fails today: it did.
- [x] 12. The guest access hint: turning off Day removes that period for guests, but a day's activity can still be worked out by
      comparing periods (ADR-0012 amendment of 2026-12-20); docs/design.md (`GuestAccessCard.test.tsx`). Fails today.
- [x] 13. A failed background refresh keeps what is shown (`ViewState.test.tsx`, `HomePage.test.tsx`, `SettingsPage.test.tsx`: a
      failed poll during a timezone rebuild). Fails today.
- [x] 14. The overview refreshes (question 47): top lists, totals, streaks and heatmap when the tab becomes visible and every 15
      minutes while it is, never while hidden, on a reconnect neither (`HomePage.test.tsx`, `TopList.test.tsx`). Fails today.
- [x] 15. Pattern search, nothing new found. Messages that outlive their state: none left. Errors not linked to fields: the other
      form errors are about the whole form. 409 checks: the timezone's can only be `job-running`, setup's only "already done".
      Views that a failed background refetch replaces: the latest syncs and the import's progress, as recorded in PR 9 (they
      keep polling, recover and hold no input), left as they are.
- [x] 16. Review: while the browser says it is offline, a view shows that Cassetta can't be reached and a form fails at once
      (minor, 65, older than this PR); an overview refresh begun offline doesn't go out later in a hidden tab (minor, 50): one
      cause, TanStack's `networkMode` (`query.test.tsx`, `refresh.test.tsx`). Fails today.
- [x] 17. Review: the viewer is asked for each time the tab becomes visible, as the statistics are, so a sign-in and sign-out in
      another tab between two checks drops the admin's answers (minor, 50, guest visibility; `viewer.test.tsx`). Fails today.
      M11a's requirement stays: it narrows the gap, it doesn't close it.
- [x] 18. Review: "Sync started." doesn't come back when newer runs push the ended one off the list (minor, 55;
      `SyncCard.test.tsx`). Fails today.
- [x] 19. Re-review: "Sync started." is said also when the list can't be asked for again after the start; slice 18 had taken it
      away (minor, 60; `SyncCard.test.tsx`). Fails today.
- [x] 20. Re-review: the test of the session check's drop after a failed first check passed without that drop, since the viewer now
      drops the statistics at the same moment (50, a test gap, no defect); it checks another answer too and fails without
      the drop (`staleSession.test.tsx`).

Docs: docs/design.md (the hint, the refresh rule), docs/architecture.md, docs/api/problems.md, ADR-0025, CLAUDE.md's digest.

Review (2026-12-23):

- **Areas and passes:** `/code-review` (high) and `/security-review` on the diff at slice 15, no finding from either; one fresh
  `bug-reviewer` each for the web views (ADRs 0005, 0012, 0014, 0015, 0017, 0025) and the 409 types (ADRs 0004, 0015, 0017, 0018,
  0020, 0025). Slice 17 concerns guest visibility, so a fresh re-review of slices 16 to 18 followed. Every manifest is complete.
  Slices 19 and 20 are minor: no third pass (ADR-0023).
- **Findings:** 11, all minor. **Fixed:** 6, in slices 16 to 20, each with a test that failed before (slice 20's fails with the
  guarded code taken out).
- **Deferred:** 5, all below 50, in the findings table (A3, W2, W3a, W3b twice).

Handoff (2026-12-23):

- **Done:** every slice above; every finding placed in this PR is closed. The PWA is recorded for iteration 3 (owner's request).
- **Checked:** `make check` and `make docker-test` pass; the changed views in Chromium against the real server with sample data, not in
  Firefox or Safari.
- **Not explained:** one push's `make check` failed in a Go test, while other work ran on the machine; those commits changed no Go code.
  The output kept didn't name the test. The Go suite alone and the next push's whole `make check` passed. If it shows again: keep
  the whole output and name the test.
- **PR:** [#25](https://github.com/tilnp/cassetta/pull/25), 23 commits, under the 80 limit.
- **Next:** the owner's review of this PR; after the merge, run `/graphify . --update`; then R1.
- **Open question:** 50, what the PWA's service worker may cache. It blocks only the PWA.

M9 documents restore-from-backup as the rollback path (ADR-0029; noted in M9's plan below).

### Handoff (2026-12-20)

- **Done:** the results moved here from R1; the 18 area definitions; open question 41 (since answered, above);
  areas A3 and A5 reviewed by one fresh `bug-reviewer` each: 8 findings, 2 of them major (both A5); then A6 and A7
  the same way: 7 findings, 1 of them major (A7); then A8 and A9: 9 findings, 1 of them major (A9); then A10 and
  A11: 10 findings, all minor and below confidence 50; the owner's decisions (above). The A5 hidden-artist leak is marked as security. No code changed.
- **Then (2026-12-20):** question 44 and the CI plan decided (above, and R1); W2 reviewed (8 findings, all minor,
  3 at confidence 50 or more) and W3b (7 findings, all minor, 2 at 50 or more). **The review is complete**; totals in
  the status above.
- **Next (then; planned since, above):** the fix phase: plan the PRs for the remaining findings at confidence 50 or more (and the two accepted
  below it), grouped by area, each fix starting with its failing test (step 5 of the procedure). A13 was reviewed on
  2026-12-20: 2 findings, both minor and below confidence 50; A14a the same day: 6 findings, all minor, two at
  confidence 50 or more (the layer test misses build-tagged files; the zone lint misses `.Local()`); A14b the same
  day: 12 findings, 1 major (the pre-push hook checks the working tree, not the commits pushed), 6 at confidence 50
  or more. Fixes come after the review, in separate
  PRs grouped by area (CLAUDE.md, Workflow), each starting with its failing test.
- **Open for the owner (then):** none. Questions 41 to 44 were answered on 2026-12-20.
- **Then (2026-12-20, fix phase planning):** the fix phase planned (above): scope, 10 PRs in order with their
  findings, failing tests, docs, commit estimates and models; every finding's PR or deferral in the table's last
  column. No code changed. This branch's PR (to `main`) carries the review and the plan.
- **Next:** once this branch is merged, PR 1, `fix/a5-keys` (Opus), from `main`.
- **Owner answers (2026-12-20):** questions 45 to 49 decided and applied to the plan above. Nothing blocks any PR.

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
- [ ] 3. Archive: this file's history moves to `docs/history/`, stale status rows are fixed, references repointed. Done
      when every old line exists somewhere or is a listed status fix, links resolve, and this file is at most about 250
      lines.
- [ ] 4. GitHub labels (`bug`, `security`, `feature`, `docs`, `chore`), milestones (`R1`, `Iteration 2`, `Iteration 3`) and
      one tracking issue per milestone.
- [ ] 5. One issue per open finding, task or idea, after the owner has seen a dry run. Done when every listed item has
      exactly one issue.
- [ ] 6. Workflow in CLAUDE.md, ADR-0023 and ADR-0026: handoffs go in the milestone's issue, slices stay here, review
      findings become issues, the rule for guest weaknesses. Done when every open item here links its issue.
- [ ] 7. Repo setting: rebase merge only.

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
        as far as the browsers' install criteria ask for one (below; check them again when this starts). `index.html` has no icon,
        manifest or theme colour today.
  - [ ] (b) **Offline app shell:** the app opens without a network and shows a clear "server unreachable" state. This needs a
        service worker whatever the install criteria say.
  - **Decided** (owner, 2026-12-23, question 50; [ADR-0030](adr/0030-pwa-app-shell-only.md)): the service worker caches the app
    shell only (`index.html`, its hashed files, the manifest, the icons). No `/api` answer is ever stored, so no statistics are
    viewable offline.
  - **Install criteria** (read 2026-12-23: [web.dev](https://web.dev/articles/install-criteria),
    [MDN](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Making_PWAs_installable), last modified
    2026-12-10, [Chrome](https://developer.chrome.com/blog/update-install-criteria),
    [WebKit](https://webkit.org/blog/16993/news-from-wwdc25-web-technology-coming-this-fall-in-safari-26-beta/), 2025-06-09;
    Edge's own page wasn't read):
    - HTTPS, or `localhost` or `127.0.0.1` (MDN). A plain-http LAN address can't be installed from Chromium's criteria.
    - Chromium: a manifest with `name` or `short_name`, a 192 px and a 512 px icon, `start_url`, a `display` such as
      `standalone`, and no `prefer_related_applications: true`. A maskable icon is recommended.
    - A service worker isn't required to install from the browser's menu (Chrome 108 on mobile, 112 on desktop). For Chrome's
      automatic prompt the pages disagree: Chrome's post says it still needs a `fetch()` handler, web.dev's list for the prompt
      names none. The prompt also needs a click and 30 seconds on the page.
    - Safari needs neither a manifest nor a service worker (Home Screen on iOS, Add to Dock on macOS). Firefox on the desktop
      doesn't install from a manifest (MDN).
    - Without a service worker, an installed app opened offline shows Chrome's own "You are offline" page with the app's icon.
  - **How the app caches today** (checked in the code and against a running server, 2026-12-23):
    - **TanStack Query:** in the page's memory only, no persister (`web/src/api/query.ts`): fresh for 30 s, kept 5 minutes after the
      last use. A reload or a closed tab loses it. A change of role drops every other cached answer (`session.ts`), a change of what
      the viewer may use drops the statistics (`viewer.ts`).
    - **HTTP:** every `/api` answer is `no-store` (`internal/api/router.go`). The shell (`index.html`, any page's address) is
      `no-cache` without an `ETag` or `Last-Modified`, so it is downloaded again each time. Files under `assets/` have hashed names and
      are `public, max-age=31536000, immutable`; any other bundle file is `no-cache` (`internal/api/spa.go`).
    - **Browser storage:** only `localStorage` `cassetta.scheme`, the display preference (`web/src/theme.ts`), and the session's
      HttpOnly cookie. No `sessionStorage`, IndexedDB, Cache API or service worker.
    - **So today** no statistics are on the device once the page is closed. Offline, a page already open keeps what it shows and says
      "Can't reach Cassetta" for anything new; opening or reloading the app gives the browser's error page.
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

## Open questions

On 2026-12-04 the owner accepted the plan defaults (PR #1 review) and answered B and 11. Questions 18 and 19 came
from the M3 review (2026-12-07); the owner answered both on 2026-12-07. Questions 20 to 22 come from the M4 review
(2026-12-07); the owner answered them on 2026-12-07. Question 23 comes from the review of those decisions
(2026-12-08); the owner answered it on 2026-12-08. Question 24 comes from M5 (2026-12-08). Questions 25 and 26 come
from ListenBrainz's API docs, read at the start of M6 (2026-12-08). Question 27 comes from M6's real sync (2026-12-09).
The owner answered 25 to 27 on 2026-12-09 (PR #7). Question 28 comes from the review of those answers (2026-12-09); the owner answered it on 2026-12-10. Question 29 comes from M7 (2026-12-10); question 30 from the owner's answer to it. The owner answered both on 2026-12-10 (PR #8). Question 31 comes from the review of those slices (2026-12-10); the owner answered it on 2026-12-10. Questions 32 and 33 come from the review of slices 30 to 33 (2026-12-10); the owner answered both on 2026-12-10. Questions 34 to 36 come from the owner's review of PR #11 (2026-12-13); the owner answered them on 2026-12-13. Questions 45 to 49 come from planning the iteration 1 fix phase (2026-12-20). Question 50 comes from the PWA (2026-12-23); the owner answered it the same day (ADR-0030).

| # | Question | Default / answer | Status |
|---|---|---|---|
| A | ADR-0013 amendment: covering entity indexes, keep modernc, no rollup? | Accepted; totals warmed in the cache, cold ≤ 1 s | settled |
| B | A real ListenBrainz export in `local/` for spike 2 (msid coverage, release artist, title tags) | Supplied (`local/`); scanned in M2 (2026-12-05), results in ADR-0006/0008/0009/0010/0018 | settled |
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
| 18 | Which tzdata decides `local_ts`, and what happens when its rules change (ADR-0014)? | Only the Go toolchain's tzdata, embedded in `domain/time` and loaded from there, never `$ZONEINFO` or the system zoneinfo; a fingerprint of the zone's rules (with the Go and tzdata releases) is stored; a different one rebuilds `local_ts` at startup under the job lock before `/readyz` is ready, with a `db_generation` bump and `ANALYZE` (ADR-0014 amendment) | settled |
| 19 | Do excluded listens count towards display names (ADR-0012 "counts nowhere")? | Yes, as implemented: a name is the submitted spelling, not a statistic, and an excluded entity still needs a name (ADR-0012 amendment) | settled |
| 20 | At most 2 password verifications run at once for all clients together, so a login flood from many rate-limit keys (an IPv6 /48 holds 65,536 /64s) can make the admin's own sign-in wait over 10 s and get 503 while it lasts (existing sessions keep working). Reserve a slot, e.g. for clients that signed in before? | Accepted risk: one shared queue; rate-limit `POST /api/session` at the reverse proxy (ADR-0015 amendment, 2026-12-07) | settled |
| 21 | NIST SP 800-63B-4 says a verifier SHOULD normalize passwords (NFKC/NFKD; corrected later: -4 names NFC, -3 allowed NFKC or NFKD). Normalize in `hash-password` and at login (an ADR-0015 change and a lint exemption), or hash the exact bytes? | Normalize: NFC under the stabilized-strings process (NIST SP 800-63B-4 section 3.1.1.2, UAX #15 section 12.1), in `hash-password` and at login; an unassigned code point is refused | settled |
| 22 | A client that hangs up while its request waits (a login waiting for a verification slot) is logged as an error-level 500. Log hang-ups at a lower level, for every handler? | Info level with `aborted=true`; the connection is aborted, no 500 (ADR-0025 amendment) | settled |
| 23 | `domain/keys.Fold` uses x/text's NFC, which inserts U+034F after 30 combining marks in a row: two canonically equivalent spellings of a name with such a run get different identity keys, so the same artist or title can become two entities (found in the M4 decision review; real names with that many marks in a row are rare). Fix it, which changes key output (key version 2 and a rebuild, ADR-0010/0028), or accept it? | Fix it now as key version 1 (nothing released, no deployed data: no bump), re-pin the golden tables; ADR-0010 explains the approach (owner, 2026-12-08) | settled |
| 24 | ADR-0018 says the import limits are configurable. They are the import service's options (defaults: upload 1 GiB, 10,000 entries, 1 GiB per entry, 4 GiB in all, line 1 MiB, `user.json` 64 KiB, 1,000 malformed lines; 5 uploads then 1 per 10 minutes; 60 s idle, 1 h per upload), not `CASSETTA_*` variables. Expose some or all of them in the environment (ADR-0024), or keep them fixed? | Keep them fixed constants; ADR-0018 amended (owner, 2026-12-08, PR #6) | settled |
| 25 | ListenBrainz's API docs ask clients not to page through a user's whole history with the listens endpoint (they point to the export). ADR-0017's full sync does that. Keep it, or replace it (e.g. a fresh export import + an incremental sync)? | Kept, manual only: the scheduler runs incremental syncs only, a full sync starts only from `POST /api/syncs`, paced at one request per second, LB's rule (ADR-0017 amendment, 2026-12-09) | settled |
| 26 | ListenBrainz asks for a User-Agent "name/version ( contact URL or email )" and may block requests without one. Which contact? | An optional `CASSETTA_CONTACT` (an email address or an http(s) URL), validated at startup and never logged: `cassetta/<version> (<contact>)` when set, else `cassetta/<version>` (ADR-0017 amendment, 2026-12-09) | settled |
| 27 | A full sync's reconciliation compares with LB's `listen-count`. The real sync (2026-12-09) found it stale: 49,950, the listens submitted up to about five days before, while the listens endpoint returned 50,240 (all stored, none twice). The run is flagged as a mismatch (290, 0.58 %) though nothing is missing. LB's count can lag by days, so ADR-0006's max(5, 0.1 %) flags most full syncs of an active account. Keep it (the flag means "look"; the run stays ok), widen it, flag only when Cassetta holds fewer listens than LB counts (a lagging count is low), or drop the comparison? | Two steps (ADR-0006/0017 amendments, 2026-12-09): the swap's count must equal the distinct listens fetched − rejected (+ a skipped second's kept listens), else it rolls back as `count_mismatch`; then LB's count one-sided: fewer here than `lb − max(5, 0.1 %)` is a mismatch, more is `lbBehind` (info), both derived, no new column | settled |
| 28 | A full sync keeps the stored listens of a second with more than 1,000 listens, because LB wasn't asked for them all (ADR-0017). One of them whose LB copy *was* fetched, but malformed, is kept too, and its rejection also counts: `local + rejected` is then one above LB's count (a false `lbBehind` of 1, hiding a shortfall of 1; the swap's own count check is unaffected). Keep it and leave its rejection out of the comparison with LB's count, or remove it as in any other second (LB's copy doesn't decode)? | Kept, and its malformed copy not counted as rejected: the same listen, already counted as stored (owner, 2026-12-10; ADR-0017 amendment) | settled |
| 29 | ADR-0012 hides entities from top lists and guests' distinct counts, per entity. Is a track or release filed under a hidden artist (the track's primary artist, the release's album artist) hidden too? Showing it would name the hidden artist in a chart a guest sees, against "a count never reveals that a hidden item exists". | Yes, the M7 default confirmed: left out of its chart and of a guest's distinct counts; its listens still count for every other entity and in plays and time. A co-artist of a credit is not "filed under". Added: a guest never sees a hidden artist in a credit list or credit string, so a visible collab doesn't reveal a hidden featured artist; the admin sees both (owner, 2026-12-10; ADR-0012 amendment) | settled |
| 30 | Top tracks carried no credit, and a track title's feat. part ("Song (feat. Hidden)") names an artist too. (a) Which credit does a track entry show? (b) How are feat. parts in titles handled for guests? | (a) The credit with the most counted plays of the track in the timeframe, a tie to the credit first created (kept as "heard first in the timeframe, then by identity": ids don't survive a rebuild, ADR-0028; slice 27); (b) a guest always sees track titles without their feat. parts (`keys.TrackDisplay`), the admin as stored (owner, 2026-12-10; ADR-0012 amendment) | settled |
| 31 | `keys.WithoutFeats` keeps a title that would be left blank whole, so a guest sees a track titled only "(feat. Hidden)" as it is, naming the hidden artist (the credit leaves the artist out; such a title's key falls back to the whole title, so its feat. part isn't even credited). Show it as is (a title is never blank), drop the names ("(feat.)"), or show something else? | "Untitled track" for guests, the raw title for the admin (owner, 2026-12-10; ADR-0012 amendment). A release title, filtered by the same function, shows "Untitled release" (slice 30; confirmed by the owner on 2026-12-10) | settled |
| 32 | A title that starts with an unbracketed "feat. Hidden" or "ft. Hidden" isn't a feat. part to the keys (ADR-0010: an unbracketed one follows a word, so "Ft. Lauderdale" stays a title), so `keys.WithoutFeats` keeps it and a guest sees the title as stored, naming the artist; "(feat. Hidden)" shows "Untitled track". Treat a leading unbracketed "feat."/"ft." part as a feat. part for guests' display only (key unchanged; "Ft. Lauderdale" would then show "Untitled track"), only "feat."/"featuring" (not "ft."), or keep it as is? | For guests' display only, a title starting with an unbracketed "feat." or "featuring" part (any case) loses it; "ft." doesn't ("Ft. Lauderdale"); keys and ADR-0010 unchanged (owner, 2026-12-10; ADR-0012; slice 36) | settled |
| 33 | A credit tie goes to the credit "heard first in the timeframe", compared by `local_ts` (the index covers it; ADR-0014's periods are `local_ts` ranges). In a DST fall-back hour `local_ts` runs backwards, so a credit played at 01:50 CEST loses the tie to one played 40 minutes later at 01:10 CET. Define "first" as local time (document it in ADR-0012), or compare `listened_at` (a row read per credit's first listen or a wider index; `make bench` decides)? | Local time (the earliest `local_ts`), recorded in ADR-0012; no code change (owner, 2026-12-10) | settled |
| 34 | A guest's custom range must span at least a month (ADR-0014, 2026-12-13), but two month-long ranges a day apart differ by one day at each end, so a guest allowed custom ranges can still work out per-day plays with enough requests; and a month-long range in which only one day has plays (ending on the first listen's day, or across a gap) shows that day, as a month kind can. Accept it (custom ranges are off by default and the settings hint says what they reveal), or allow guests only ranges of whole calendar months? | A guest's custom range starts and ends on calendar-month boundaries, enforced server-side; a month with a single day of plays revealing that day is accepted (owner, 2026-12-13; ADR-0014 amendment; slices O14 to O16) | settled |
| 35 | With the heatmap off for guests, should a guest still see per-day derived numbers: streaks (longest, current), days active, average daily plays? They reveal less than the heatmap, but more than the totals. | A guest always sees the counts (days active, streak lengths); streak start and end dates are hidden from guests while the heatmap is off (owner, 2026-12-13; ADR-0012 and ADR-0014 amendments; slice O17) | settled |
| 36 | M8b's average daily plays: per calendar day (since the first listen, or the timeframe's days) or per active day? | Total plays ÷ calendar days in the timeframe: a past period's full length, the current period's days up to and including today; for all time, from the first listen to today (owner, 2026-12-13, both answers; ADR-0014 amendment; M8b) | settled |
| 37 | The all-time average daily plays divides by the days from the first listen to today, and a guest also sees the plays, so plays ÷ average gives the first listen's day: one exact date, while `guest_heatmap` (off by default) hides streak dates. Accept it (like the differencing limit, ADR-0012), or, for a guest without the heatmap, leave the all-time average out (or round its divisor to whole months)? | Accepted: the first listen's date isn't sensitive; no mitigation (owner, 2026-12-14; ADR-0012 amendment, next to the differencing limit). Found by M8b's `/code-review` | settled |
| 38 | The average daily plays of `last-24-hours` divide by two days (the window's start day and today), as ADR-0014's rule for a current period reads. Count the 24 hours as one day? | A rolling window divides by its length: the last 24 hours 1, the last 7, 30 and 365 days 7, 30, 365; "days so far" only for calendar periods (owner, 2026-12-15; ADR-0014 amendment). Found by M8b's final `/code-review` | settled |
| 39 | On a DST fall-back night the last 24 hours (a local wall-clock range) leave out, during the repeated hour, listens from its first pass (their `local_ts` lies after now's). Accept, or read `listened_at` for this kind? | Accepted as a limit, no code change (owner, 2026-12-15; ADR-0014 amendment). Found by M8b's final `/code-review` | settled |
| 40 | A custom range that includes today: divide its average daily plays by its days up to today (as a calendar period), or by all its days? | Its days up to today, like a calendar period (owner, 2026-12-15; ADR-0014 amendment). From owner review 8's handoff | settled |
| 41 | Schema newer than binary (rollback), see A1 finding cmd/cassetta/main.go:218 | `serve` refuses to start, with a clear error naming both schema versions; no override flag (owner, 2026-12-20; ADR-0029). Rollback: the database copied before the upgrade; from M9 on, a backup restored. Implemented in the fix phase | settled |
| 42 | The A5 dash fix changes key output: `(feat. X) - (feat. Y) - Song` gets the key of `Song` instead of `- song`. Keys are stored (`track_keys`, which `listens.track_id` depends on), ADR-0010/0028 ask for a version bump and `cassetta rebuild`, and that command only arrives with M11a. How are existing keys recomputed? | Not at all: key version 1 stays, the golden table is re-pinned; nothing is deployed and no database needs keeping (as question 23). A pre-v0.1.0 exception; from v0.1.0 on ADR-0010/0028 apply as written (owner, 2026-12-20; ADR-0010 amendment). Fixed in `fix/a5-keys` | settled |
| 43 | By ADR-0008 "Alpha (feat. Hush)" as an artist name is one artist, so a guest sees Hush's name though Hush is hidden. Should artist names lose their feat. parts too? | Yes: split into separate credited artists by the parser titles use, under the pre-v0.1.0 exception (owner, 2026-12-20; ADR-0008 and ADR-0010 amendments). Planned in `fix/a5-keys`, or in its own PR before v0.1.0 | settled |
| 44 | The A11 finding also names `Alpha feat Hush`: unbracketed, without a dot. The shared parser reads "feat" without a dot only inside brackets ("(feat X)"). Should " feat " split unbracketed too, in artist names only or in titles as well? | No: an unbracketed "feat" without a dot splits neither artist names nor titles (false positives such as "Little Feat" or "A Feat of Strength"); only "feat." and the bracketed forms split. Rare real cases are fixed with M11's edits (owner, 2026-12-20). Golden cases for both examples in `fix/a5-keys` | settled |
| 45 | `fix/import-hardening` fixes the algorithms (suggestions in O(n + m), the display-name winner without every spelling in memory, a recount that doesn't grow with the stored listens, a map for re-resolving). Is that enough, or should new fixed limits (ADR-0018) also cap a listen's lists (`artist_names`, `mbid_mapping.artists`, feat. parts per title), and if so, at what size, and is a listen over it rejected (counted as malformed) or cut? | **Owner, 2026-12-20:** the only per-listen limit is ListenBrainz's documented `MAX_LISTEN_SIZE`, 10,240 bytes ([API constants](https://listenbrainz-server.readthedocs.io/en/latest/dev/api.html)), measured on `track_metadata` as submitted: compact JSON without `mbid_mapping` and the other fields LB adds afterwards. No per-field or artist-list limit. An over-limit listen is skipped, logged without its content and counted (A10's mechanism). PR 4 also checks the total uncompressed zip cap (ADR-0018 already sets 4 GiB; add one only if the code lacks it). **Measured on the owner's real export (2026-12-20):** 50,000 listens, none undecodable; the largest submitted part is 1,846 bytes (2,626 with `mbid_mapping`); **0 listens over the cap** under this measurement. | settled |
| 46 | `fix/pre-push-gate` runs `make check` on a clean `git worktree` of each pushed tip. That checkout has no `web/node_modules` or `e2e/node_modules`. Install them there with `npm ci` on every push (exact lockfiles, slower: minutes per push), or reuse the main checkout's when the lockfiles are the same as the pushed commit's (faster, but not a fully clean checkout)? | **Owner, 2026-12-20:** reuse `node_modules` when the lockfile hash matches the pushed commit's, else `npm ci`. Applied in `fix/pre-push-gate`. | settled |
| 47 | The overview's top lists, totals, streaks and heatmap are never asked again while the page stays open (W3b, confidence 50). How often should they refresh: (a) only when `today` changes (rolling windows move at midnight), (b) also when the window regains focus, (c) also every minute like the viewer (cheap: the cache is keyed by `db_generation`), or (d) when the API reports a new generation (a spec change)? | **Owner, 2026-12-20:** refetch the top lists, totals and heatmap when the tab becomes visible and every 15 minutes while it is visible; no fetches while it is hidden. Applied in `fix/web-views`. | settled |
| 48 | Five deferred findings sit on the same lines as a planned fix. Fix them in that PR (each with its failing test, ADR-0023), or leave them as R1 issues? A2 `OPTIONS *` answered by net/http (45; with the `CONNECT` fix, `fix/http-core`); W3b a double click closes the dialog it opened (35; `TopModal.tsx:122`, `fix/web-views`); W3b the e2e servers inherit the caller's environment (40; `e2e/playwright.config.ts`, `fix/pre-push-gate`); A14b `golden.NeedsEscape` misses U+2212 and U+201A (40; before the re-pin in `fix/a5-keys`); A14a cfcheck reads the working tree (30; the pushed-commits hook in `fix/pre-push-gate` covers its push half) | **Owner, 2026-12-20:** include the five in their PR only if a failing test reproduces each one; otherwise they stay deferred (R1 issues). | settled |
| 49 | A 409 from a manual sync or an upload is one generic problem (ADR-0025), so the web client can't tell "another job is running" from "setup isn't done" or "the account changed" (W2, confidence 60). Fix it in the client only (a message that covers every cause, or one picked from what the client knows, e.g. that setup isn't done), or give these 409s problem types of their own (ADR-0025 amendment, spec first)? | **Owner, 2026-12-20:** separate problem types for these 409s; amend ADR-0025 in that PR (spec first). Applied in `fix/web-views`. | settled |
| 50 | The PWA (iteration 3): what, if anything, may the service worker cache (the findings are under Iteration 3)? (a) Nothing: installable only, and offline shows the browser's page. (b) The app shell only (`index.html`, its hashed files, the manifest, icons): the app opens offline and says the server can't be reached; no `/api` answer is ever stored. (c) The shell and some statistics, viewable offline: which ones, for the admin, guests or both, how old they may get, and dropped at a sign-in or sign-out. | **Owner, 2026-12-23:** (b), the app shell only, no statistics. ADR-0030; under iteration 3's PWA entry. | settled |
