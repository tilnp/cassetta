# Architecture

Cassetta is one Go binary that serves a React single-page app and a JSON API, stores everything in one SQLite file,
and pulls listens from ListenBrainz and covers from the Cover Art Archive. This page is the map; the reasons are in the [ADRs](adr/README.md).

> Status: M10 (Rewind). `cmd/cassetta` has `serve`, `backup`, `check`, `healthcheck`, `rotate-art-key`, `set-password` and
> `version` (and `fake-lb` and `fake-caa` in the e2e build); `internal/config`, `internal/api` (with the gate: roles and CSRF;
> the streamed upload), the web scaffold, the iteration-1 schema and its SQLite store, `services/ingest` (the one
> path for import and sync), `services/auth` (the password, sessions, login backoff), `services/setup`, `services/settings`,
> `services/period` (guest access: timeframes, custom ranges, heatmap), `services/stats` (charts, heatmap, totals, streaks and their cache), `services/rewind` (Rewind's cards),
> `services/timezone` (also as a background job), `services/importexport`
> (the export import, a background job), `services/uploads` (the upload guard, for exports and backups), `services/backup` (backup and restore), `services/lbsync` (the sync and its scheduler), `services/art` (covers), `services/check`,
> `internal/outbound`, `internal/lbclient`, `internal/lbfake`, `internal/lbexport`, `internal/safezip`, `internal/backupfile`, `internal/caaclient`, `internal/caafake`, `internal/joblock`,
> `internal/diskspace`, `internal/ratelimit` and `internal/synth` exist.

## Layers

```
            HTTP (browser, Uptime Kuma, Docker HEALTHCHECK)
                               │
 internal/api        generated strict server (oapi-codegen) · request validation (kin-openapi)
                     middleware: request id, security headers, access log, recover, the gate (CSRF, session →
                     role, admin-only → 401), body cap, validation · problem+json · SPA + bootstrap JSON
                               │  calls
 internal/services   use cases: setup, auth, settings, ingest, importexport, uploads, lbsync (sync and scheduler), stats,
                     period, timezone, check, art, rewind, backup, health
                               │  through interfaces
 internal/persistence          Store / Tx interfaces
        ▲
        │ implements
 internal/persistence/sqlite   goose migrations · sqlc queries (queries/ → sqlcgen/) · store implementation

 internal/domain     types, typed errors (domain/errs, mapped to problem+json by api), Period; pure logic: keys,
                     credits (split), mbid (canonical MBIDs), resolve (one listen → entity keys), time (LocalTS), search (SearchFold),
                     listen (the raw listen and its identity rules, ADR-0006), access (roles in a context),
                     password (its rules, argon2id PHC hashes), setupcode (the first start's one-time code), account (LB username rules), timeframe (kinds);
                     importable by every layer, imports nothing outside internal/domain
 internal/api/opener the Cross-Origin-Opener-Policy header: always sent, but an e2e build can leave it out (ADR-0023)
 internal/config     CASSETTA_* environment → typed, validated Config (ADR-0024)
 internal/outbound   the one HTTP client to other servers (ADR-0020): https to an allowlisted host on its default
                     port, the address checked after DNS resolution, no proxy, redirects re-checked
 internal/lbclient   ListenBrainz API client over outbound (ADR-0017): pages by max_ts, pacing, retries, Walk
 internal/lbfake     a fake ListenBrainz API server, for tests and the e2e build only (never in the release binary)
 internal/safezip    reads an uploaded zip in place (ADR-0018): central-directory scan before archive/zip, entry names,
                     bounded streams, lines under a length limit; no I/O but the archive
 internal/lbexport   what a ListenBrainz export holds, read through safezip: the username and the listens
 internal/backupfile the format of a backup (ADR-0019): writes one, and reads one through safezip, within the same limits
 internal/caaclient  Cover Art Archive client over outbound (ADR-0022): one front cover, checked to be a small JPEG
 internal/caafake    a fake Cover Art Archive, for tests and the e2e build only
 internal/joblock    the global job lock: an exclusive non-blocking flock on <data dir>/cassetta.lock (ADR-0017)
 internal/diskspace  how much a process can still write to a file system
 internal/ratelimit  a token bucket (burst, then one per interval) for rate-limited operations (ADR-0020)
 cmd/cassetta        serve | backup | healthcheck | check | rotate-art-key | set-password | version (+ fake-lb and
                     fake-caa in the e2e build)
```

Dependencies point inward only: `api → services → persistence` (interfaces) `← persistence/sqlite`; only `cmd/…`
wires `persistence/sqlite` in, and `domain` reaches no module package outside `internal/domain`. The architecture
test in `internal/archtest` runs these rules over `go list -json` and fails the build when a package breaks one
(ADR-0002).

## Repository layout

```
cmd/cassetta/              entry point and subcommands
internal/…                 the layers above
internal/archtest          the layer rules of ADR-0002, the fold lint (ADR-0010: no case changes or x/text
                           normalization outside domain/keys and domain/search; domain/password may use NFC) and
                           the tests that run them
internal/gen               generators of committed files: tzdata, notices (THIRD_PARTY_NOTICES, ADR-0031) and
                           demoexport (made-up listens for docs/images, make screenshots)
internal/synth             seeded synthetic listens for benchmarks and large-input tests (from M3)
web/                       React app (Vite): src/api (openapi-fetch client over types openapi-typescript generates
                           from the spec; a test fails while they are stale), src/components, src/features/*, src/state
                           embed.go: Go package embedding the built bundle (web/dist) for cmd/cassetta
e2e/                       Playwright + axe tests (own package.json) against bin/cassetta-e2e, beside the fake
                           ListenBrainz and Cover Art Archive (`cassetta-e2e fake-lb`, `fake-caa`)
docs/                      this page, usage.md, deploy.md, releasing.md, schema.md, api/openapi.yaml, adr/, images/
tools/go.mod               pinned Go tools (golangci-lint, govulncheck, oapi-codegen, sqlc); tools/actionlint/go.mod: actionlint
scripts/                   docker-test.sh (checks an image) and release.sh (the steps of a release)
.github/                   workflows (CI on pull requests, a release on v* tags; ADR-0032), Dependabot, issue forms
.githooks/                 pre-commit, commit-msg and pre-push (make check on a clean worktree of each pushed ref's tip) hooks (make hooks)
local/                     gitignored: plan, handoff, history, machine notes, personal deploy setups
```

## Data flow

**Ingest** (export import and sync share it): raw listen → validate identity (ADR-0006) → split the artist credit
(ADR-0008) → derive match keys (ADR-0010) → find or create artist, credit, release, track (ADR-0007, ADR-0009) →
compute `local_ts` (ADR-0014) and the excluded bit (ADR-0012) → insert. A duplicate (same listen identity) never
changes its submitted columns. From an import it changes nothing at all; from a sync, if its LB mapping columns
changed, they are updated and the listen is re-resolved through these same steps; then the entities left without
listens are deleted, the MBIDs no listen carries any more dropped, and the compilation flags of the re-resolved
releases queued for a recount (ADR-0017). So are the names of entities the batch spelled another way or took listens from
(`stale_entities`); at the end of the job, before its outcome is stored, `ingest.Recount` recounts each once, in short
transactions: the most-played spelling, then the one heard first, then byte order, so an incremental database and one
derived from scratch agree once the queue is empty (ADR-0010, ADR-0018, ADR-0028). What a shutdown or crash left queued, the next
start recounts in the background under the job lock. Batches of ~1,000 in one transaction through the single writer
(12k listens/s at 1M with the recount, ADR-0013). Every write that can change a statistic bumps `db_generation`, a
`settings` row (ADR-0013), and a bulk write ends with `AfterBulkWrite` (`ANALYZE` or `PRAGMA optimize`, ADR-0003).

**Sync** (`services/lbsync`, ADR-0017): `lbclient.Walk` pages backward through the account's listens, newest first,
at most one request a second; an answer that isn't what was asked for (LB sends an HTML page now and then) is asked for again
inside `lbclient`, at most 10 times. An incremental sync stores each page through `IngestBatch` (origin `api`) back to the
newest stored listen minus 7 days. A full or range sync stages the pages in `staging_listens`, then swaps them in
one write transaction: the vanished-listens guard, the staged listens through `IngestTx`, the stored listens LB no
longer has removed through `RemoveTx` (with what only they used), a full sync's count checked against the listens
fetched (a difference rolls back as `count_mismatch`), the staging cleared. A full sync then compares the account's
count with LB's `listen-count`, one way only: fewer here is a mismatch, more is LB's cached count behind
(`lbBehind`). Every run is a `sync_runs` row with its counts and, if it failed, a
fixed error class. The scheduler (`lbsync.Scheduler`) starts incremental syncs at local midnight + k × the
interval; the settings and timezone services wake it when the schedule or the zone changes.

**Stats** (`services/stats`): `domain/timeframe` parses a timeframe (kind, anchor, custom days) and resolves it to
a half-open `local_ts` range of whole local days (ADR-0014: a local day is always 86,400 s of `local_ts`; rolling
presets end with today in the configured zone). The stats service checks the 400s, then `services/period` authorizes
the kind for the caller's role (403 for a guest's hidden kind) before anything is read. The queries
(`queries/stats.sql`) are `GROUP BY` over the covering indexes: top artists per credit first, then the credited
artists; ranks are `RANK() OVER` plays. The heatmap walks the days that have listens, one index seek per day,
instead of sorting every listen by day. Charts leave hidden entities out, and tracks and releases filed under a
hidden artist; one totals query counts distinct entities both ways (all, the admin's; charted, a guest's), so a
count never reveals a hidden entity (ADR-0012). Results are cached in memory (at most 1,024 and
32 MiB together, least recently used dropped) under the `db_generation` read from the database on every request, so any stats-changing write
invalidates them (ADR-0013); the last 24 hours, whose range moves every second, are never cached.
Requests for one result at the same time share its read; each gets at most 55 s, and a 503 at once at a shutdown. An import or sync that changed listens, a
restore, a timezone change and a start end by warming the all-time totals (`WarmTotals`) and Rewind. Before setup every statistic is empty.

**Rewind** (`services/rewind`, ADR-0033, ADR-0034): `domain/rewind` has what needs no database: the periods and their addresses, what a period is
compared with, which ones a guest may open, the one function every date passes through, and two scans over the listens in the order they were heard.
`HistoryScan` reads all of them once per `db_generation` (first listens, long gaps, milestones), `PeriodScan` a period's. The service adds
the top lists and names from the same snapshot (`RewindSnapshot`), and keeps both parts in the statistics' cache. What is kept is the
same for everyone: a view of it, made for each caller, has one method per card, which leaves out what a guest may not see. `domain/rewind` defines the cards and
their periods (`cards.go`) and what keeps a card, or a part of it, from guests (`Viewer.Gate`); Settings › Rewind shows both from there. The cards switched off
(`rewind_cards`) are left out of that view too, so a change computes nothing again. A card without enough data, or switched off,
is absent from the answer (`GET /api/rewind/{period}`); `GET /api/rewind` lists the periods the caller may open.

**Covers** (`services/art`, ADR-0022): at the end of an import, a sync or a timezone change, and at startup when `covers_generation` differs from
`db_generation`, `Recompute` works out which cover belongs to every album, track and artist, in one pass over the listens, and
writes the differences. The charts' entries carry an address per cover: an opaque value made from the cover's MBID, which
itself is never sent, and a signature over kind, id and that value. `Cover` answers `GET /api/art/{kind}/{id}`: the setting, the
signature, the entity's current cover, what the caller may see, the stored file, and only then a fetch. The fetcher shares equal requests, keeps the archive's pace
and pauses when the archive asks for it. Files live in `<data dir>/cache/art` through an `os.Root`; bytes are checked to be a
JPEG when they arrive, and a stored file again the first time it is served after a start or a change. A middleware puts the stricter headers on everything under `/api/art/`.

## Middleware

The generated `net/http` strict server (`internal/api/gen`, from `make gen`) registers each operation on a standard
`ServeMux` as `METHOD /path`; a fallback catches the rest: a known path with another method → 405 problem with
`Allow`, an unknown `/api/…` path → 404 problem, any other `GET` → the SPA.

Requests for spec operations are validated first (`kin-openapi`, routed by a `ServeMux` built from the embedded
spec, so it matches the generated routes exactly). A 400 lists field paths and rules, never submitted values; an
undeclared content type is a 415. Before `kin-openapi`, a declared path or query parameter that isn't UTF-8 once
percent-decoded is a 400 naming it (rule `utf8`): the validator's pattern and enum checks would see replacement
characters, and the generated binder would pass the bytes on.

Outermost first: request id → security headers (CSP, `nosniff`, referrer and opener policies, HSTS when secure
cookies are on; ADR-0020) → access log → recover → unread bodies → **the gate** → strict body (1 MiB cap → 413; JSON must be exactly
one value, else 400) → request validation → router. Unknown JSON fields fail validation because every request-body
object schema sets `additionalProperties: false`, which a spec lint test enforces. Headers are set before the handler
runs, so errors and panics carry them too. The export upload (`POST /api/imports`) is streamed instead: after the
gate it skips the strict body, its `Content-Length` and size are checked against the upload cap (413), and request
validation checks its media type (415) and query but never reads the body (kin-openapi would read it whole, and
decompress a zip). Each read moves the connection's deadlines (`uploadBody`), so a large upload outlives the
server's fixed timeouts, up to an absolute limit (ADR-0018).

Between recover and the gate, `closeUnread` (`internal/api/body.go`) makes sure that no answer waits for a request body
the server doesn't want: until the body has been read to its end, the answer carries `Connection: close`, and after it
the server reads on for at most 0.5 s (ADR-0020). net/http would otherwise wait for the rest before it answers.

The gate (`internal/api/gate.go`, ADR-0015) runs before any body is read. An `/api/` path that is no spec operation
ends there (404, or 405 with the spec's methods), so a route registered outside the spec can't skip it; an operation
that declares no request body has one it is sent dropped unread (no 400 or 413 it doesn't declare). A mutation
(any method but `GET`, `HEAD`, `OPTIONS`) needs `X-Cassetta-CSRF: 1` and must pass `http.CrossOriginProtection`
(`Sec-Fetch-Site`, else `Origin` against `Host`), else 403. Then the session cookie (`__Host-cassetta_session`, or
`cassetta_session` without secure cookies) resolves to a role through `services/auth`; an admin-only operation (the
spec's default security) without the admin's session is 401. The role travels in the context (`domain/access`), and
the services check it again. Public operations declare `security: []`, mixed ones `[{}, {session: []}]`; a spec lint
test lists them, and a test generated from the spec sends every operation as a guest and without the CSRF header.
Tests generated from the spec also check that every answer, the gate's included, is a status the operation declares.
The client's rate-limit key is its address (an IPv6 /64), taken from `X-Forwarded-For` only behind a trusted proxy
(`CASSETTA_TRUSTED_PROXIES`, the rightmost untrusted entry).

What the validator accepts and the generated code can't bind or decode (6.0 for an integer) is still a 400 naming
the declared parameter or field and the rule.

## Frontend

`web/` (ADR-0005), built by Vite into `web/dist` and embedded in the binary. `src/api` holds the typed client
(`openapi-fetch` over the types `openapi-typescript` generates from the spec; it sends the CSRF header on every
mutation) and `call`, which turns every failure into an `ApiError` (status, problem, Retry-After) or a `NetworkError`
for TanStack Query; `viewStateOf` maps them to a view's failure states (401 unauthorized, 404 not-found, network
offline, 409 busy, anything else error with the problem's `requestId`), and a 4xx is never retried. Requests are sent also
while the browser says it is offline, so a view says so and a form fails at once, instead of both waiting for the
reconnect (`src/api/query.ts`). Styles are
Tailwind 4 over design tokens ([design.md](design.md)): CSS variables in `src/styles/index.css`, each a
`light-dark()` pair that the root's `color-scheme` picks (the system's, or the viewer's choice in `data-scheme`);
Tailwind's palette is switched off, so a color utility can only name a token, and a test checks every token's WCAG
AA pairs in both schemes. No inline `<style>` or `style="…"` markup: the CSP allows only the
bundled CSS. `AppShell` is the frame of every page ([design.md](design.md)): skip link, the header (banner) with the brand
mark, the main navigation (a rail at the left from 768 px up, a bottom bar on phones), main; no footer (the
About page shows the version from the bootstrap element). The router is React Router's data router (ADR-0005), with one route (`src/routes.tsx`): around the app's own, and with the page that shows when another one
crashes (`src/features/errors/CrashPage.tsx`). Routes (`src/AppRoutes.tsx`): `/` overview,
`/login`, `/setup`, `/settings/<tab>` (the admin's tabs or a guest's; Data holds the import, `/import` redirects
there, keeping `?job=`), `/about` (`/settings/info` until 0.6, which redirects there); any other path is the not-found page (the server serves the shell for every non-API path).
Each page's `Page` sets its one h1 and the document title. `src/components/ViewState.tsx` renders the view states
(ADR-0005): `QueryView` shows a query's skeleton (inside `aria-busy`, with a `role=status` naming what loads), its
error (`ErrorView`: unauthorized with a sign-in link back, not-found, offline, busy, 429 with Retry-After, or the
generic error, with the request id for the admin only (`useIsAdmin`, which reads the cached session; form messages
too, through `genericFailure`); a retry where it helps, all as `role=alert`; only while nothing has loaded: a failed background refresh keeps the
content), its empty state or its content. `src/api/session.ts` holds the role (`GET /api/session`); signing in or out sets it
and drops every other cached answer, since a guest's differ. An ended session does the same, noticed in two ways: a 401 from
any request (`endSessionOn401`; the import's upload, outside the query client, calls it itself), after which the server is asked, since a newer sign-in may have replaced that session (if so, what was refused is asked for again; if the server can't be asked, the admin's page is given up), and, while the
role is the admin's (on the overview also while it is unknown), a check of `GET /api/session` every minute and on focus, since the overview's requests answer a guest too. A check
that fails keeps the page; one still running when the role changes is canceled. A guest's page doesn't ask for its session;
when what the viewer may use changes (`src/api/viewer.ts`, asked for every minute and each time the tab becomes visible), the cached statistics go, since another tab may have signed in
and out in between. The tabs of a browser also tell each other at once (`src/api/tabs.ts`, a `BroadcastChannel`; a notice says what happened, never any data): at a sign-out
the others drop every answer without waiting for a check, one still on its way too, and after every notice they ask the server for the session. Answers are dropped by resetting their queries, which empties the
views that show them; removing them would leave a view that doesn't render again with what it held. `/settings` is for everyone: a guest gets the display
theme and a sign-in link, the admin every section plus Data (the import)
and Account (sign out); the navigation holds Home, Rewind (if the viewer may open a kind of it), Settings and About. `RequireAdmin` sends a guest at an admin page to
`/login?next=…` (a `next` that isn't a path of the app, or is `/login` itself, goes home); the server enforces the role anyway (ADR-0015).
**Themes** (ADR-0035) are in `src/theme/`: the built-in ones, the calculation of every colour token from six colours, the contrast check, what the browser keeps (`stored.ts`), theme files (`file.ts`), and
the state all of it shares while the page is open (`page.ts`, which also follows the browser's other tabs). `boot.ts` is a script of its own, built as a classic one by the plugin `themeBoot` in
`web/vite.config.ts` and put into the page's head: it sets the colours before the first paint. The admin's themes come from `src/api/themes.ts`, in a query of their own that the layout starts; a
change writes custom properties and asks for no statistic again. On the server the rules are in `internal/domain/theme`, the setting in `internal/services/settings`.
**Keyboard shortcuts** (ADR-0036) are in `src/shortcuts/`: the registry with every key (`registry.ts`), when a key counts (`rules.ts`), what each does on the page as it is (`actions.ts`), a guest's choice (`here.ts`), and
`Shortcuts.tsx`, the layout's only key listener, with the list. A component gives a shortcut its action with `useShortcut`, for as long as it is on the page. The admin's switch comes from `src/api/shortcuts.ts`. The listener's
status line has `data-shortcuts` (`on`, `off`, `unknown`), which the browser tests wait for before they press a key.
**Unsaved changes** (ADR-0005) are in `src/unsaved/`: what the form on the page has that isn't stored (`state.ts`, told by `useChoices` in `src/features/settings/`, and by the theme editor itself), and `UnsavedGuard.tsx` in the layout,
with the app's only `useBlocker` and `beforeunload` and the question. What is no navigation, such as signing out, goes through `askFirst` (`ask.ts`). `focus.ts` remembers where the focus was before the click or the key. A redirect of the app
replaces the address and never asks; `only.test.ts` checks that each does.
**What moves by itself** (`docs/design.md`, Motion) takes its durations from the `--motion-*` tokens in `src/styles/index.css`, which are 0 where nothing may move; `src/motion/timing.ts` reads them. What CSS can do alone it does. The rest shares one loop of
frames (`src/motion/counting.ts`), which ends everything once the tab is hidden or reduced motion is switched on. `Count.tsx` is a number that counts: its text is the final number, painted transparent, and the one in between is drawn over it from the
attribute `data-count`. The heatmap's squares come in on one canvas over the finished grid (`src/features/home/Appearing.tsx`), because an animation of each of them made the page's first frame up to twice as long on a slow phone. The canvas goes at the end, with a
press, the focus, another size, theme or zoom, and where the browser gives none the grid is simply there. `only.test.ts` checks that no other file has a duration or asks for a frame.
**The release notes** on the About page (`src/features/about/`) are the running version's section of `CHANGELOG.md`. `changelog.ts` reads it when Vite builds the page (the plugin `aboutNotes`, given the version in `CASSETTA_BUILD_VERSION`, which
only the Dockerfile sets) into headings, paragraphs, lists, code and links, and refuses markup it doesn't know; the page's head carries them as JSON in `cassetta-release-notes`, and `NewIn.tsx` draws them. A bundle built for another version than the server's shows none.
`SetupGate` sends everybody to `/setup` while no password is set (`passwordNeeded` of `GET /api/setup`), where `FirstPasswordPage` takes the code and the password. After that, until the setup is
complete, it sends the admin to `/setup` and a guest to `/login`, except from `/login`, `/settings` (signing
out lives only in Settings, so it stays reachable) and `/about`; signing in while setup isn't done leads to `/setup` whatever
`next` says. The overview shows the all-time totals,
or how to get listens, until M8b brings the timeframes, heatmap and charts. The Playwright tests share one server,
so the projects run in order: `first-run` (the code from the server's log, the password, setup), `import` (an export of the fake ListenBrainz's listens,
built by `e2e/tests/zip.ts`), `guest-access`, `rewind-cards`, `password`, `admin-theme`, `admin-shortcuts`, `covers`, then the rest, and last `backup`, as a teardown, so that CI can run the rest in shards (ADR-0023). They run
in Chromium (`make e2e`) and, before a PR, in Firefox and WebKit (`make e2e-browsers`; `e2e/browser.ts`). `e2e/tests/skeleton.spec.ts` holds a page's
API answers back, records the box of every `[data-geometry]` element of the loading layout, lets them through and
requires the same boxes loaded, at desktop and phone widths (ADR-0005). The import (Settings › Data) uploads with
`XMLHttpRequest` (`src/api/upload.ts`: fetch reports no upload progress), refuses a file over 1 GiB before sending
it, and keeps the import's id in the address (`/settings?job=…#data`) while it follows it. A finished import, sync or
timezone rebuild refetches the statistics. An open overview's are refetched every 15 minutes and whenever the tab becomes
visible, never while it is hidden (`src/api/refresh.ts`).

## Logs

JSON lines on stderr (`log/slog`, level from `CASSETTA_LOG_LEVEL`). Every request gets one `request` line: request
id, method, route pattern, status, duration, and `aborted: true` with the status actually sent (0 if none) when the
connection was dropped. Never the query string, headers, cookies, bodies or path values, which
may carry usernames or secrets (ADR-0020); a method that is no standard one is logged as `other`. The request id is also the `X-Request-Id` response header and the
`requestId` of a problem body, so a user's report leads to the log line (ADR-0025). A 5xx logs the error chain (`request failed`) and a
panic logs its value and stack (`panic`); the response body stays generic. Sign-ins log `admin signed in`,
`login failed`, `login rate limited` and `admin signed out`, never the password, the token or the client's address;
the one line that shows a secret is the setup code's, which passes the level filter (ADR-0015); `setup complete` logs the account id, never the username. A sync logs `sync finished` or `sync failed` with its run
id, mode, counts and error class, and for `upstream` a `reason` from a fixed set of our own words (`lbclient.Reason`); the scheduler `next scheduled sync`; never the username, a listen or
ListenBrainz's answers. A panic after the response has started
aborts the connection (`http.ErrAbortHandler`), so the client never takes a truncated body for a complete one. A
client that hangs up while its request waits (a cancellation error, and the request's own context canceled) is no
server error: the error writer logs `request canceled by the client` at debug and aborts the connection the same
way, so the `request` line says `aborted: true` with status 0 at info, and nothing is logged as a 500 (ADR-0025). A
cancellation while the client is still there stays a 500.

What Cassetta's own HTTP server reports (`http.Server.ErrorLog`) is logged in full, at warn. Of a line that a library writes to
Go's standard logger only the source position is kept (`a library wrote to Go's standard log, its text is left out`, with `source`, such
as `transport.go:2668`): Go's HTTP client can't be given a logger and quotes there what another server sent on an idle
connection, which never goes into a log (ADR-0020).

## Runtime layout

- One process, one port (`CASSETTA_LISTEN_ADDR`, default `:8080`), behind a TLS reverse proxy.
  `cassetta serve` sets read-header, read, write and idle timeouts and, on SIGTERM or SIGINT, lets in-flight
  requests finish for up to 8 s (inside Docker's 10 s stop grace period) before it exits 0. A request
  body still being received is not waited for: it gets a 503 at once, and an answer not sent
  after 6 s, as to a client that never reads, is cut off (ADR-0020). A running timezone
  change is waited for (it can outlast that), and none starts once shutdown has begun (503).
- **The password at the start** (`cmd/cassetta/startpassword.go`, ADR-0015): before it listens, `serve` needs a stored password, or takes over the one of 0.6's variable
  (`oldvariable.go`, which v1.0.0 can remove), or finds a new installation and logs a setup code. Anything else is a refusal. The server never keeps the hash: it is read at every sign-in, so
  `cassetta set-password`, another process, changes it without a restart. That command takes the job lock first, since a restore carries the live password over. A change in Settings
  (`services/auth/changepassword.go`) needs no lock: in the server's own process the database's writer already keeps it apart from a restore's swap.
- One writer means that a request's write may have to wait for a job's transaction. The sign-out, the sign-in's new session, a change of the password
  and the saves of the sync schedule, guest access and Rewind's cards do so through `internal/services/boundwait`: at most 30 s, and not once
  the server is told to stop, then the generic 503. Once such a write has the writer it is
  finished (`Store.finish`), so an error means that nothing was stored. A sign-in then deletes the expired sessions,
  which waits at most 1 s and only logs a failure. The queued sign-in's 10 s wait for a verification slot uses it too
  (ADR-0015).
- `/data` (volume): `cassetta.db` (+ WAL; one writer connection with `BEGIN IMMEDIATE`, a query-only read pool of
  8; `foreign_keys`, `busy_timeout`, WAL and `synchronous=NORMAL` set in the DSN for every connection), `tmp/` (uploads), `cache/art/`.
  SQLite's own temp files for large sorts go there too (`SQLITE_TMPDIR=/data` in the image, ADR-0018).
- Migrations: goose SQL files embedded from `internal/persistence/sqlite/migrations` (`00001_init.sql` creates the
  iteration-1 schema),
  applied by `cassetta serve` at startup, which refuses a database with a newer schema (ADR-0029); the readiness check compares the applied version (read-only query on
  `goose_db_version`) with the binary's latest.
- Zone rules come only from the Go toolchain's tzdata, which `internal/domain/time` embeds (`make tzdata`); the host's
  zoneinfo and `$ZONEINFO` are never read (ADR-0014). After migrating, `serve` compares the stored fingerprint of
  the zone's rules (`timezone_rules`) with its own and, when they differ, rebuilds `local_ts` under the job lock in
  the background; `/readyz` answers 503 until then.
- `/livez`, `/readyz` for health (ADR-0021); `/api/…` for the JSON API; everything else serves the SPA: a file
  of the bundle if it exists, else the shell (`index.html`) so client routes deep-link. A missing `/assets/…` file
  is a 404, never the shell. The shell carries bootstrap data (M1: `version`) as JSON in
  `<script type="application/json" id="cassetta-bootstrap">`, rendered with `html/template`, so the CSP needs no
  inline script (ADR-0020). Files under `/assets/` (content-hashed by Vite) are `immutable` for a year; the shell and
  other files are `no-cache`; API and health responses and problems are `no-store`. Bundle files are always sent
  whole (`Range` and `If-Match`/`If-Unmodified-Since`/`If-Range` are ignored), and any error status the file server
  writes becomes the generic problem, never a library's plain-text message.
- Long jobs (import, sync, timezone rebuild, restore) are mutually exclusive through one
  OS file lock, `/data/cassetta.lock` (ADR-0017).
- An export upload (`POST /api/imports`) is streamed, never buffered or validated as a body, to `/data/tmp`
  (owner only) and read in place by a background import (ADR-0018); its temp file is deleted when the import ends.
  It holds no job lock while it is received: the import service's own guard admits one upload with its import at a
  time, and the job lock is taken once the upload is checked, waiting up to 20 s for another job to end.
  Before it listens, `serve` deletes the uploads a crash left there and fails their imports as interrupted; on
  shutdown it answers an upload still being received with a 503 and interrupts a running import before the database
  closes.
- A backup (`GET /api/backup`, `cassetta backup`) is one read transaction, streamed as it is read: no job lock, no temp file. A
  client that stops reading is cut off after 60 s, because the open transaction holds back WAL checkpoints (ADR-0019).
- A restore (`POST /api/restore`) is received like an export, under the same guard. In the background it fills a fresh database in
  `/data/tmp`, completes and checks it, and copies it over the live one with SQLite's online backup, in one transaction on the writer. So no
  connection is opened again, readers keep their snapshot, and a crash leaves the old data. The replaced database stays as
  `/data/before-restore.db`. At startup `serve` deletes what a crash left in `/data/tmp`; at a shutdown a restore that hasn't committed changes nothing.
- Syncs run as background jobs under the job lock: `POST /api/syncs` starts one (manual, rate-limited), the
  scheduler the incremental ones (a run that finds the lock taken is recorded as skipped). Before it listens,
  `serve` fails the runs a crash left running as interrupted and clears their staging; on shutdown it stops the
  scheduler and interrupts a running sync before the database closes. `/readyz` says nothing about
  ListenBrainz or the syncs (ADR-0021).
- Playwright runs a binary built with the `e2e` build tag, the only build whose ListenBrainz / Cover Art Archive
  base URLs can point at the fake servers and that has the fake servers, `fake-lb` and `fake-caa` (ADR-0020).
  In WebKit only, it leaves out `Cross-Origin-Opener-Policy` (ADR-0023).
- Docker (`Dockerfile`): a Node stage builds `web/`, a Go stage builds a static binary with the bundle embedded, the
  runtime image is `distroless/static-debian13:nonroot` (UID 65532) with `/data` owned by that user, a
  `HEALTHCHECK` running `cassetta healthcheck`, and `serve` as the default command. `make docker-test` checks it. A release builds it for amd64 and arm64
  (ADR-0032).
