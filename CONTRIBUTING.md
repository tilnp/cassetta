# Contributing

Thank you for helping. Bug reports are as welcome as code: use the [issue forms](https://github.com/tilnp/cassetta/issues/new/choose). A weakness
goes through [SECURITY.md](SECURITY.md) instead, never into an issue.

**Ask before you build something bigger.** Open an issue first, so that nobody writes code for an idea that doesn't fit. Small fixes can go
straight into a pull request. The [milestones](https://github.com/tilnp/cassetta/milestones) show what is planned for which version.

## Setting up

You need:

- Go 1.27 or newer; it fetches the exact version from `go.mod` by itself
- a C compiler (gcc or clang), for the race detector in the tests
- Node.js 24 with npm
- GNU make and git
- Docker 25 or newer, only for `make docker-test`

```bash
git clone https://github.com/tilnp/cassetta.git
cd cassetta
make hooks
make check
```

`make hooks` turns on the repository's git hooks. `make check` runs everything that must pass; the first time it also installs the npm packages and
Playwright's Chromium. On a fresh Linux, Chromium may need system libraries: `cd e2e && npx playwright install-deps chromium`.

To run Cassetta from the source, make a password hash and start the server. The values are for your machine only:

```bash
make build
bin/cassetta hash-password
CASSETTA_ADMIN_PASSWORD_HASH='<the line it printed>' CASSETTA_DATA_DIR="$PWD/data" CASSETTA_SECURE_COOKIES=false bin/cassetta serve
```

It answers at <http://localhost:8080>. After a change, to the frontend too, build and start it again: `npm run dev` in `web/` serves the pages without an API.
A library to try things with: `go run ./internal/gen/demoexport demo.zip demo_user`, then import `demo.zip` as the user `demo_user`. Turn off the
schedule in Settings › Schedule first: that name may belong to a real ListenBrainz user.

## Finding your way

[docs/architecture.md](docs/architecture.md) is the map of the code, [docs/schema.md](docs/schema.md) the database,
[docs/design.md](docs/design.md) the look and behaviour of the web app. Decisions that are expensive to change are
[ADRs](docs/adr/README.md): if your change goes against one, say so in the issue, because the ADR has to change first.

[CLAUDE.md](CLAUDE.md) holds the working rules for the maintainer's sessions with AI agents. Its rules about the code apply to everybody, those about
the plan, sessions and handoffs don't.

## Making a change

1. **Work on a branch,** in small steps: a test that fails, the change, everything green. [docs/testing.md](docs/testing.md) says which test goes where.
2. **An endpoint starts in the spec:** change [docs/api/openapi.yaml](docs/api/openapi.yaml), run `make gen`, then write the handler.
3. **Update the documents** the change touches, in the same pull request, and [CHANGELOG.md](CHANGELOG.md) if a user notices the change.
4. **A new or updated dependency** needs `make notices`. Its license must be one that
   [ADR-0031](docs/adr/0031-license-and-third-party-notices.md) allows; the tests fail otherwise.
5. **Commit messages** follow [Conventional Commits](https://www.conventionalcommits.org), with at most 72 characters in the first line: `fix(sync): …`. One
   concern per commit.
6. **Before the pull request:** `make check`, `make e2e-browsers` and `make docker-test`. GitHub runs them again on the pull request, and they
   must pass there.

`make help` lists all targets. `make fmt` formats everything.

Never commit personal data: no real usernames, exports, listening histories, addresses or secrets, also not in tests. The gitignored `local/` folder is
the place for your own notes and setups.

## License

Cassetta is under the [MIT license](LICENSE). By contributing you agree that your contribution is under it too.
