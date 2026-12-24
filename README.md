# Cassetta

Self-hosted listening statistics for one [ListenBrainz](https://listenbrainz.org) user. Cassetta imports your
ListenBrainz export, keeps up with new listens through the ListenBrainz API, and shows dashboards and a Rewind for
any period: a year, a month, a custom range, all time. As the admin you fix what ListenBrainz matched wrongly
(merge, rename, hide, exclude) and decide what guests can see.

> **Status: iteration 1 is done, not released yet.** The server imports a ListenBrainz export, syncs new listens
> (scheduled and manual) and answers the statistics. The web UI has the admin sign-in, the first-run setup, the
> settings (import, sync, schedule, timezone, guest access) and the overview: all-time stats, the activity heatmap, a
> timeframe picker (Day, Week, Month, Year, All, Custom) and the top artists, albums and tracks, each with its top 25 in
> a dialog. Rewind, editing, search, backup and cover art come next. Progress is tracked in
> [docs/TODO.md](docs/TODO.md).

## Documentation

- [docs/architecture.md](docs/architecture.md): layers, packages, data flow, runtime layout
- [docs/schema.md](docs/schema.md): the database schema and its invariants
- [docs/api/openapi.yaml](docs/api/openapi.yaml): the HTTP API (spec first)
- [docs/deploy.md](docs/deploy.md): upgrading, and going back to an older version
- [docs/adr/](docs/adr/README.md): architecture decision records
- [docs/TODO.md](docs/TODO.md): features, milestones, status
- [docs/history/](docs/history/README.md): how iteration 1 was built: slices, reviews, decisions
- [CLAUDE.md](CLAUDE.md): working rules for contributors and AI agents

## Requirements

- Go 1.27 (the `toolchain` line in `go.mod` makes the `go` command fetch 1.27.5, which fixes GO-2026-6859 and
  GO-2026-7037 to GO-2026-7052), plus a C compiler (gcc or clang) for the race detector in `make check`
- Node.js 24 and npm
- Playwright's Chromium for the end-to-end tests: `make` installs it on first use (`npx playwright install chromium`);
  a fresh Linux may also need its system libraries (`cd e2e && npx playwright install-deps chromium`). `make e2e-browsers`
  installs Firefox and WebKit too (their libraries: `npx playwright install-deps firefox webkit`)
- GNU make, git
- Docker (for the image)

## Development

```bash
git clone git@github.com:tilnp/cassetta.git && cd cassetta
make hooks      # use the repo's git hooks: pre-commit checks (no file over 1 MiB or binary), Conventional Commit messages, make check before a push (on a clean checkout of each pushed ref's tip; a failed run's log is kept in ~/.cache/cassetta/logs)
make check      # everything that must pass before a push (the pre-push hook runs it and blocks a failing push)
```

| Command | What it does |
|---|---|
| `make check` | Reference check, format-character check (`cfcheck`: no raw format character in any file, no raw combining mark or format character in a Go literal), stale sqlc code (`sqlc-check`), Go format/lint/tests (with `-race`)/`govulncheck`, web format/lint/typecheck/tests/`npm audit`, e2e format/typecheck, its helpers' unit tests and `make e2e` |
| `make test` | Go and web tests |
| `make e2e` | Build `bin/cassetta-e2e` (`-tags e2e`) and run the Playwright + axe tests in `e2e/` against it in Chromium (part of `make check`); its servers listen on free ports unless `E2E_PORT` and `E2E_LB_PORT` are set, and get none of the caller's `CASSETTA_*` variables |
| `make e2e-browsers` | The same tests in Firefox and in WebKit (it installs both browsers); run before every PR, not part of `make check`. One browser alone: `make e2e-bin`, then `cd e2e && E2E_BROWSER=firefox npx playwright test` |
| `make fmt` | Format Go (gofumpt, goimports) and web files (Prettier) in place |
| `make build` | Web bundle and a static binary in `bin/cassetta` |
| `make go-build` | Compile every Go package; executables go into `bin/` (a bare `go build ./cmd/...` at the root would write `./cassetta`) |
| `make docker-test` | Build the Docker image and check it, and `make hooks-bash32`; needs Docker, run before every PR |
| `make hooks-bash32` | Run the git hooks' and scripts' tests on bash 3.2, macOS's default (needs Docker) |
| `make gen` | Regenerate the Go server code and the web client's types (`web/src/api/schema.d.ts`) from `docs/api/openapi.yaml` and the query code from `internal/persistence/sqlite/queries` (sqlc), copy the Go toolchain's tzdata (`make tzdata`) and write `THIRD_PARTY_NOTICES` (`make notices`, after every dependency change); commit the result (a test and `make check` fail while it is stale, e.g. after a Go toolchain update) |
| `make bench` | Benchmarks at 1M synthetic listens (`internal/bench`): ingest throughput (fails below 10,000 listens/s), bulk operations, and an export's import (fails over 64 MiB of Go heap), also of the largest one the limits allow (4 GiB; skipped without 12 GiB of free disk space); takes minutes, numbers in ADR-0013 and ADR-0018 |
| `make help` | All targets |
| `cd web && npm run dev` | Vite dev server for the frontend |
| `CASSETTA_DATA_DIR=$PWD/data go run ./cmd/cassetta serve` | Run the server locally (stops gracefully on SIGTERM or Ctrl-C) |
| `CASSETTA_DATA_DIR=$PWD/data go run ./cmd/cassetta check` | Verify the database's invariants ([schema.md](docs/schema.md#invariants-cassetta-check-from-m3)): exit 0 none broken, 1 broken; prints invariant names and row ids only; reads only, never migrates |

The binary embeds the built frontend (`web/dist`, through the Go package in `web/`), so the Go make targets run
`npm run build` first when `web/` changed. Go tooling outside `make` (an editor, `go test` by hand) needs it built once:
`make web/dist/index.html`.

Go tools (golangci-lint, govulncheck, oapi-codegen, sqlc) are pinned in `tools/go.mod` and run with
`go tool -modfile=tools/go.mod <tool>`; nothing needs installing globally. Web dependencies are pinned exactly in
`web/package-lock.json`; `make` runs `npm ci` when the lockfile changes.

Workflow: one branch per milestone, Conventional Commits, `make check` before every push, one pull request per
milestone. There is no CI; `make check` is the gate. See [ADR-0026](docs/adr/0026-repo-and-workflow.md).

## Configuration

Configuration comes from environment variables (each also accepts `*_FILE`, a path to a file holding the value).
Copy [.env.example](.env.example) to `.env` (gitignored). Runtime settings (ListenBrainz username, timezone, guest
visibility, sync schedule) are set in the web UI. An empty value means the default; an invalid value stops the
server at startup with a message naming the variable (never its value).

The admin password is never stored or typed into a setup page: `serve` needs its argon2id hash in
`CASSETTA_ADMIN_PASSWORD_HASH`. Make the hash with `cassetta hash-password` (it asks twice on a terminal, or reads
the first line of a pipe; 15 to 1,024 characters), e.g. `docker run --rm -it cassetta hash-password`. The password is
put in Unicode NFC before it is hashed and at every sign-in, so an accented letter matches however a keyboard composes
it; a hash made by another tool works if it was made from that form (any ASCII password is). The hash
contains `$` signs, which Docker Compose would expand: write each `$` as `$$` in `compose.yaml`, single-quote the
value in a Compose `.env` file, or (simplest) put the hash in a file and name it in
`CASSETTA_ADMIN_PASSWORD_HASH_FILE`. `docker run -e` and `--env-file` take it as is. Changing the hash and
restarting ends every session.

A session lasts 30 days, or until 7 days pass without a request. After 5 failed sign-ins from one address (an IPv6
/64 counts as one) each attempt waits 1 s, doubling up to 15 minutes; a success resets it, and there is no lockout.
Behind a reverse proxy, set `CASSETTA_TRUSTED_PROXIES` to the proxy's address as a CIDR (`10.0.0.1/32`) so that wait applies per client, not
to everyone through the proxy, and let the proxy pass the `Host` header on (cross-origin requests are refused by
comparing `Origin` with `Host` when a browser sends no `Sec-Fetch-Site`). At most 2 passwords are checked at once
for all clients together, so a flood of sign-ins from many addresses can make your own sign-in fail with 503 while
it lasts (signed-in sessions are unaffected): rate-limit `POST /api/session` at the reverse proxy.

| Variable | Default | Purpose |
|---|---|---|
| `CASSETTA_ADMIN_PASSWORD_HASH` | (required by `serve`) | argon2id hash of the admin password, from `cassetta hash-password` |
| `CASSETTA_DATA_DIR` | `/data` | Database, snapshots, caches (an absolute path without `%`, `?` or `#`) |
| `CASSETTA_LISTEN_ADDR` | `:8080` | HTTP listen address (port `0` picks a free port: for tests only, `cassetta healthcheck` can't follow it) |
| `CASSETTA_TIMEZONE` | `UTC` | Initial IANA timezone for day/week/month boundaries; its rules are the tzdata built into the binary, never the host's |
| `CASSETTA_TRUSTED_PROXIES` | (none) | Comma-separated CIDRs of reverse proxies whose `X-Forwarded-For` names the client (for the sign-in wait); an IPv4 network in its IPv4 form (`10.0.0.0/8`), an IPv4-mapped one (`::ffff:10.0.0.0/104`) is refused |
| `CASSETTA_SECURE_COOKIES` | `true` | `false` only for plain HTTP on a trusted network (the session cookie loses `Secure` and its `__Host-` prefix; no HSTS) |
| `CASSETTA_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `CASSETTA_CONTACT` | (none) | Your email address or an http(s) URL, sent to ListenBrainz in the User-Agent (`cassetta/<version> (<contact>)`) so it can reach you about your requests; never logged. Unset: `cassetta/<version>` |
| `SQLITE_TMPDIR` | `/data` in the image, else the system's | Where SQLite puts the temp files of large sorts (deleted at once); a very large import needs about as much space there as the database |

## Running

Cassetta ships as one Docker image (distroless, static binary, runs as UID 65532): build it with
`docker build --build-arg VERSION=v0.1.0 -t cassetta .` (or `make docker`), mount a volume at `/data`, set the
variables above and publish port 8080 behind a TLS reverse proxy:

```bash
docker run -d --name cassetta -p 8080:8080 -v cassetta-data:/data cassetta
```

A named volume starts out writable by the image's user; a bind-mounted host directory must be writable by UID 65532.
`make docker-test` builds the image and checks it (non-root, static binary, HEALTHCHECK, healthy on an empty
`/data`, and a Playwright smoke against that container: setup → import → overview, in `e2e/docker`). At startup the
server creates the
data directory if needed, opens `cassetta.db` and applies its migrations; when the binary's rules for the configured
timezone differ from the ones the stored local times were computed with (a newer tzdata), it rebuilds them first. On a
database that a newer version of Cassetta migrated it refuses to start and names both schema versions: copy the database
before an upgrade, as [docs/deploy.md](docs/deploy.md) shows.
Health endpoints: `/livez` (the process is up) and `/readyz` (the database answers, its migrations match the binary
and that rebuild is done; ListenBrainz is never checked), both suitable for Uptime Kuma. `cassetta healthcheck` calls `/readyz` on the local listener and exits 0 or 1; the
image's Docker HEALTHCHECK uses it. `cassetta check` verifies the database's invariants (in the container:
`docker exec <container> /cassetta check`). Deployment scripts are personal and not part of this repository.

### Importing a ListenBrainz export

Download your export from ListenBrainz (your settings, Export) and upload the zip as it is in Settings › Data,
signed in as the admin; it shows the upload's progress, then the import's, then its report. Without the browser it is
`POST /api/imports` with `Content-Type: application/zip`, with the session cookie from `POST /api/session` in
`cookies.txt`:

```bash
curl -b cookies.txt -H 'X-Cassetta-CSRF: 1' -H 'Content-Type: application/zip' \
  -X POST -T listenbrainz_export.zip https://cassetta.example.org/api/imports
```

It answers 202 with the import's URL in `Location`; `GET` it to follow the progress and read the report (listens
read, inserted, duplicates, rejected per reason). Importing the same export again adds only what is new. An export
of another ListenBrainz user than the one set up is refused with the problem type `username-mismatch`
([docs/api/problems.md](docs/api/problems.md)); upload it again with `?confirmUsernameMismatch=true` to import it.
One upload runs at a time. While it uploads, a sync can run. If another job runs once the upload is complete, the
server waits up to 20 s for it to end; if it still runs, the upload is refused (409) without counting against
the rate limit, and can be sent again. The upload is at most 1 GiB; the archive, its lines
and each listen (10,240 bytes as submitted, ListenBrainz's own limit) have limits of their own, fixed in the code
([ADR-0018](docs/adr/0018-file-import-safety.md)). Behind a reverse
proxy, allow request bodies of 1 GiB and pass them on unbuffered (nginx: `client_max_body_size 1g;` and
`proxy_request_buffering off;`), so the upload streams to the server.

### Syncing with ListenBrainz

Once set up, the server fetches new listens from the ListenBrainz API on a schedule: by default every 6 hours,
counted from local midnight in the configured timezone (the sync schedule setting: on or off, every 1, 2, 3, 4, 6,
8, 12 or 24 hours). Each run fetches back to the newest stored listen minus 7 days, so listens submitted late and
listens ListenBrainz has matched again since are picked up. Import your export first: a sync with no listens stored
fetches the whole history, one page of 1,000 a second.

A sync can also be started by hand, as the admin: `POST /api/syncs` with `{"mode":"incremental"}`, `{"mode":"full"}`
or `{"mode":"range","from":"…","to":"…"}` (RFC 3339 times). It answers 202 with the run's URL in `Location`; `GET` it
to follow the progress and read the report: listens fetched, inserted, updated (matched again), vanished (deleted
on ListenBrainz), rejected per reason, and an error class if it failed. `GET /api/syncs` lists the latest runs.

```bash
curl -b cookies.txt -H 'X-Cassetta-CSRF: 1' -H 'Content-Type: application/json' \
  -d '{"mode":"full"}' https://cassetta.example.org/api/syncs
```

A full sync replaces every stored listen with what ListenBrainz has, so listens deleted there are deleted here
too. It checks that it stored every listen it fetched (otherwise nothing changes and the run fails as
`countMismatch`), then compares the count with ListenBrainz's own (`reconciliation`): fewer listens here than
ListenBrainz counts is a `mismatch`; more is normal, as ListenBrainz's count can lag by days, and shows as
`lbBehind`. A range sync does the same for one
period. Both fetch everything first and swap it in at once; if more than 10 listens and 1 % of the period's would
disappear (an outage answering empty pages), nothing changes and the run fails as `vanishedGuard`. ListenBrainz
asks clients not to page through whole histories, so a full sync is never scheduled: run it rarely. Manual syncs
are rate-limited (5, then 1 per 10 minutes); one that finds another job running (an import, another sync) is
refused with 409 without counting against the limit. The settings page lists the latest syncs; a failed one
never makes the server unready. The server only ever connects to `api.listenbrainz.org` over HTTPS ([ADR-0017](docs/adr/0017-sync.md), [ADR-0020](docs/adr/0020-security-baseline.md)).

### Statistics

`GET /api/stats/top-artists`, `/top-tracks` and `/top-releases` (ranked by plays, `limit` up to 500 and `offset`),
`/heatmap` (plays per local day), `/totals` (plays, listening time, distinct artists, releases and tracks) and
`/streaks` (the longest run of days with listens and the current one, the days with listens, and the average daily
plays: over a rolling window's length, 1, 7, 30 or 365 days; over a calendar period's or custom range's days, up to
today when it includes today; for all time from the first listen's day to today) answer for a timeframe, given in the query:
`timeframe=all-time`, `last-24-hours`, `last-7-days`, `last-30-days` or `last-365-days` (the overview's Day,
Week, Month and Year); `timeframe=day&anchor=2025-03-14`,
`week&anchor=2025-W09` (ISO weeks), `month&anchor=2025-03`, `year&anchor=2025`; or
`timeframe=custom&from=2025-01-01&to=2025-03-31` (both days included). The calendar kinds are Rewind's (M10).
Days are local days in the configured timezone, so a listen at 00:30 counts on the day it was heard there, and a
DST day is one day; the last 24 hours are 24 local wall-clock hours, so a DST night makes them 23 or 25 real hours.

```sh
curl 'https://cassetta.example.org/api/stats/top-artists?timeframe=year&anchor=2025&limit=10'
```

Guests may use the timeframe kinds the admin allows (by default all time and the last 365 and 30 days on the
overview, the calendar year and month for Rewind; others answer 403); a guest's custom range must be whole calendar
months. The heatmap, and the dates of a streak (not its length), are shown to guests only with the guest heatmap
(on by default). A guest's top lists stop at 10 entries, or 25 when the admin turns on "Show more (top 25)" (off by
default); `GET /api/viewer` tells the viewer its kinds, heatmap and `topListLimit`. A
hidden artist, track or release is left out of the charts, and so are the tracks and releases of a hidden artist;
their listens still count in plays and listening time. A guest's distinct counts leave them out too, the admin's
include them. Each top track carries its credit (the one it was played under most in the timeframe); a guest's
leaves hidden artists out, and a guest's track and release titles drop their feat. parts (a leading "feat." or
"featuring" one too, not "ft."), so a collaboration never reveals a hidden co-artist (a title that is nothing but feat. parts shows a guest "Untitled track" or "Untitled
release"). Excluded listens count nowhere ([ADR-0012](docs/adr/0012-hidden-vs-excluded.md)). Results are cached
until the next import, sync or other change to the data; an import or sync re-computes the all-time totals, so the
dashboard reads them at once ([ADR-0013](docs/adr/0013-stats-without-counters.md)).

## License

[MIT](LICENSE). The licenses of the code Cassetta ships with are listed in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES)
([ADR-0031](docs/adr/0031-license-and-third-party-notices.md)).
