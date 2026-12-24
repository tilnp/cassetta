# Cassetta

Your [ListenBrainz](https://listenbrainz.org) history as a statistics page on your own server. Cassetta imports your ListenBrainz
export, keeps up with new listens and shows what you listened to, in any period. You decide how much of it visitors see.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.png">
  <img src="docs/images/overview-light.png" alt="The overview: total plays, listening time and streaks, a year's activity as a heatmap, and the top artists, albums and tracks">
</picture>

> **Status: works, not released yet.** What is listed below is built and tested. There is no published image so far, so you build it yourself.
> The database may still change in ways that need a new import until v0.1.0.

## What it does

- **Your whole history.** Upload the ListenBrainz export as it is. Uploading it again adds only what is new.
- **Stays up to date.** Fetches new listens from ListenBrainz every few hours, or when you ask.
- **Any period.** The last day, week, month or year, all time, or any two dates: totals, streaks, an activity heatmap, and top artists,
  albums and tracks.
- **Songs, not database rows.** The single and the album version of a song count as one track, and a song by two artists counts for both.
- **Public or private.** Anyone with the address can be a guest. You choose which periods guests see, whether they see the heatmap, or that they
  see nothing. The server enforces it.
- **Small.** One container and one SQLite file, for one ListenBrainz user. It connects to ListenBrainz and nothing else.

| Top tracks | Guest access | On a phone |
|---|---|---|
| ![The 25 top tracks in a dialog](docs/images/top-tracks.png) | ![The settings for what guests see](docs/images/guest-access.png) | <img src="docs/images/overview-phone.png" alt="The overview on a phone" width="220"> |

The screenshots show made-up listens.

**Planned next:** cover art, backups, a yearly (or any other period's) Rewind, search, and editing: merging, renaming and hiding artists, albums and
tracks. [docs/TODO.md](docs/TODO.md) has the details.

## Quick start

This runs Cassetta on your own computer, to try it. You need git and Docker. To put it on a server, follow [docs/deploy.md](docs/deploy.md) instead.

1. Build the image:

   ```bash
   git clone https://github.com/tilnp/cassetta.git
   cd cassetta
   docker build -t cassetta .
   ```

2. Choose an admin password of at least 15 characters and make its hash. The command asks for the password twice:

   ```bash
   docker run --rm -it cassetta hash-password
   ```

3. Create the file `cassetta.env` with the line it printed after the `=`, and [your timezone](https://en.wikipedia.org/wiki/List_of_tz_database_time_zones):

   ```text
   CASSETTA_ADMIN_PASSWORD_HASH=$argon2id$v=19$m=65536,t=3,p=4$...
   CASSETTA_TIMEZONE=Europe/Ljubljana
   ```

4. Start it:

   ```bash
   docker run -d --name cassetta -p 127.0.0.1:8080:8080 -v cassetta-data:/data --env-file cassetta.env cassetta
   ```

5. **Before you sign in: without HTTPS this works only at `http://localhost:8080`, in Chrome or Firefox.** In Safari, or at any other
   address, the sign-in seems to work, but the next page load signs you out.
   [Signing in needs HTTPS](docs/deploy.md#before-you-start) has the ways out.

6. Open <http://localhost:8080>, choose Settings › Sign in, and enter your ListenBrainz username. Then upload your export under
   Settings › Data. [docs/usage.md](docs/usage.md#first-run) continues from here.

To remove it all again, with its data: `docker rm -f cassetta`, then `docker volume rm cassetta-data`.

## Documentation

| For | Read |
|---|---|
| Using it, and its API | [docs/usage.md](docs/usage.md), [docs/api/openapi.yaml](docs/api/openapi.yaml) |
| Running it on a server | [docs/deploy.md](docs/deploy.md): HTTPS, settings, backups, upgrades |
| How it is built | [docs/architecture.md](docs/architecture.md), [docs/schema.md](docs/schema.md), [docs/design.md](docs/design.md), the [decisions](docs/adr/README.md) |
| What is done and what comes next | [docs/TODO.md](docs/TODO.md), [how iteration 1 was built](docs/history/README.md) |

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

## License

[MIT](LICENSE). The licenses of the code Cassetta ships with are listed in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES)
([ADR-0031](docs/adr/0031-license-and-third-party-notices.md)).
