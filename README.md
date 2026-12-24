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
- [docs/usage.md](docs/usage.md): importing, syncing, statistics, guest access, the API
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
`docker exec <container> /cassetta check`).

Importing, syncing, the statistics, guest access and the API: [docs/usage.md](docs/usage.md).

## License

[MIT](LICENSE). The licenses of the code Cassetta ships with are listed in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES)
([ADR-0031](docs/adr/0031-license-and-third-party-notices.md)).
