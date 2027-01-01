# Testing

How Cassetta is tested, which command runs what, and where a new test goes. The rules behind it are in
[ADR-0023](adr/0023-testing-and-definition-of-done.md). Setting up the tools is in [CONTRIBUTING.md](../CONTRIBUTING.md).

- [What to run, and when](#what-to-run-and-when)
- [The kinds of tests](#the-kinds-of-tests)
- [Running one test](#running-one-test)
- [Adding a test](#adding-a-test)
- [The browsers](#the-browsers)
- [The benchmarks](#the-benchmarks)

## What to run, and when

| When | Command | What it covers |
|---|---|---|
| While you work | one test, [as below](#running-one-test) | What you are changing |
| After each step | `make test` | All Go and web tests |
| Before a push | `make check` | Everything that must pass. The pre-push hook runs it on a clean checkout of what you push, and stops the push if it fails |
| Before a pull request | `make e2e-browsers` and `make docker-test` | The browser tests in Firefox and WebKit; the image, and the git hooks on macOS's bash 3.2. The second one needs Docker |
| After a change to queries, imports or bulk operations | `make bench` | Speed and memory at 1M listens. Takes minutes |

`make check` consists of these targets, and each also runs alone:

| Target | Checks |
|---|---|
| `make actionlint` | The GitHub Actions workflows have no mistakes that only GitHub would show |
| `make refcheck` | No tracked file names the project's private predecessor |
| `make cfcheck` | No invisible format characters in any file, no raw combining marks in Go string literals |
| `make sqlc-check` | The generated query code is current |
| `make go-fmt-check`, `make go-lint`, `make go-test`, `make go-vuln` | Go: format, lint, tests with the race detector, known vulnerabilities |
| `make web-check` | Web: format, lint, types, tests, `npm audit` |
| `make e2e-check`, `make e2e` | The browser tests' own format, types and helpers, and that their servers end with the run; then the tests in Chromium |

A pull request runs `make check` and `make e2e-browsers` on GitHub, and `make docker-test` if it goes into `main`
([ADR-0032](adr/0032-releases-and-ci.md)). They must pass before it is merged. The same commands on your machine find a problem earlier. The first two run there in parts, at
the same time: `make check-go` and `make check-web`, `make e2e-firefox` and `make e2e-webkit` in two shards. If `make check` or `make e2e-browsers` is red, the part that failed says why.
**A new check** goes into `check-go` or `check-web` in the Makefile, so that GitHub runs it too. After a failed browser test the run keeps Playwright's traces for 7 days. A pull request that is moved onto `main` later gets its `make docker-test` with its next push.

## The kinds of tests

| Kind | Where | What it is for |
|---|---|---|
| Unit | next to the code, `*_test.go` and `*.test.ts(x)` | One package or component |
| Property | `pgregory.net/rapid` in the domain packages | Rules that hold for any input: match keys, credits, time |
| Fuzz | `Fuzz…` functions | Parsers of what comes from outside. Their seeds run with every `go test` |
| Integration | `internal/persistence/sqlite`, `internal/services` | The real SQL, on a temporary SQLite file |
| API | `internal/api` | Requests through the real router, with the responses checked against the OpenAPI spec |
| Architecture | `internal/archtest` | Which layer may import which, and calls that only one package may make |
| Repository | `internal/buildtest` | The Makefile, the git hooks, the scripts, the rules for the workflows and the `Dockerfile`, and the links in these documents |
| Views | `web/src`, with Vitest, Testing Library and MSW | Every view in each of its states: loading, empty, error and so on ([ADR-0005](adr/0005-frontend-stack-and-view-states.md)) |
| End to end | `e2e/tests`, with Playwright and axe | Whole flows and accessibility, in a real browser |
| Image | `scripts/docker-test.sh`, `e2e/docker` | The Docker image: its user, its health check, the licenses, the upgrade from the published 0.6.0, a start without a password, and setup to overview in a browser |

The end-to-end tests run against `bin/cassetta-e2e`, built with `-tags e2e`. Only that build can talk to the fake ListenBrainz, so
**no test ever asks the real one**. Listens in tests are made up; [internal/synth](../internal/synth) makes any number of them.

## Running one test

```bash
go test ./internal/version -run TestStringDefaultsToDev
(cd web && npx vitest run src/App.test.tsx)
make e2e-bin && (cd e2e && npx playwright test tests/smoke.spec.ts)
```

Playwright first runs the tests that prepare the server, whichever test you name. Only the backup tests need them named too:
`npx playwright test covers.spec.ts backup.spec.ts`.

The Go tests need the built frontend once: `make web/dist/index.html`. To fuzz for longer than the seeds:

```bash
go test ./internal/domain/keys -run '^$' -fuzz FuzzFeats -fuzztime 30s
```

## Adding a test

1. **Write it first** and see it fail. A bug fix starts with a test that shows the bug.
2. **Put it in the lowest layer that can show the problem.** A rule about names belongs in `internal/domain`, not in a browser test.
3. **Test the errors too:** each 4xx and 5xx of an endpoint, each error state of a view. A 5xx test checks both the answer, which says nothing
   about the cause, and the log line, which does.
4. **No real data.** No real usernames, exports or listening histories, also not in a fixture.
5. **Write unusual characters as escapes** (`\u0301`), so that a reader sees them. `make cfcheck` insists on it.

## The browsers

`make check` uses Chromium only, because it runs before every push. `make e2e-browsers` runs the same tests in Firefox and in WebKit, the engine of
Safari, and installs both when they are missing. For one of them alone, or for one shard of it as on GitHub:

```bash
make e2e-firefox
make e2e-webkit SHARD=2/2
```

In WebKit the test server leaves out the `Cross-Origin-Opener-Policy` header, because a WebKit bug makes some page loads stall on it
([#134](https://github.com/tilnp/cassetta/issues/134)). The released app always sends it.

Before axe checks a page, the tests remove the properties that name an element for ARIA (`ariaLabelledByElements` and the like) from the browser. Axe reads
them, and Playwright's Firefox crashes on that; Cassetta doesn't use them.

A test that runs much script on a page (`evaluate`, `evaluateAll`) finds the cards there by `data-geometry` or `data-card`, not with `getByRole("region")`:
Playwright's Firefox now and then crashes when such a script runs after that. The card's role and name are checked in a test that runs no such script afterwards.

`tests/admin-theme.spec.ts` changes the admin's theme, which every page of the admin has, so it runs in a project of its own before the others, and ends with Automatic. A guest's
theme is in the browser, which each test has for itself (`tests/theme.spec.ts`). `tests/admin-shortcuts.spec.ts` does the same with the admin's switch for the keyboard shortcuts.

A test that presses a keyboard shortcut waits for `shortcuts(page)` first: until the page knows whether they are on, no key does anything. `pressShortcut` takes the key from the registry. As the admin, don't
press an arrow key on a theme's radio button: the browser chooses the next theme, for every page on the shared server.

A test doesn't wait for what moves by itself (`docs/design.md`, Motion): the page's texts and places are final from the start. jsdom has no stylesheet, so nothing moves in the unit tests unless one calls `setMotion` (`web/src/test/motion.ts`), and
`frames()` there draws one frame at a time. In the browser, `tests/motion.spec.ts` checks every frame, or makes the animation so slow that it is still on.

A test that holds back a page's Back (`tests/unsaved.spec.ts`) calls `history.back()` in the page, because `page.goBack` waits for a page that never comes. Playwright's WebKit never reports that a tab closed with
`runBeforeUnload` is gone, on any page, so there the test only checks that nothing was asked.

`tests/backup.spec.ts` replaces the whole database, so it runs last. It also restores into a second server that starts empty.

The tests run in several workers at once, and all sign in to one server. So that the limit on sign-ins doesn't take them for one impatient client, each worker names
an address of its own in `X-Forwarded-For`, and the test servers trust that through `CASSETTA_TRUSTED_PROXIES`, as behind a reverse proxy. The limit itself is as in the
released app; its tests are in `internal/services/auth` and `internal/api`.

The test servers listen on free ports. `E2E_PORT`, `E2E_EMPTY_PORT`, `E2E_LB_PORT` and `E2E_CAA_PORT` fix them, for example to look at a running test instance. They end with the
Playwright run that started them, also when it is killed.

## The benchmarks

`make bench` builds a database of 1M made-up listens and fails if one of these is missed:

- at least 10,000 listens a second are resolved and stored. A whole import also receives and checks the file; its speed is shown, not checked
- an import needs at most 64 MiB of Go heap, also for the largest export the limits allow
- 95 % of the top lists and heatmaps answer within 250 ms, and of the totals, uncached, within 1 s
- 95 % of Rewind's answers come within 50 ms from the cache; uncached, a week, a month or a year within 1 s and all time within 2.5 s
- a backup and a restore need at most 64 MiB of Go heap each. The restore keeps other writes waiting for at most 30 s, and uses no more disk space than it checked for

The largest export needs 12 GiB of free disk space; with less, that part is skipped. `CASSETTA_BENCH_EXPORT=<zip>` also measures an export of your own.
The backup's part needs 4 GiB of free disk space, or it is skipped.
Results are in [ADR-0013](adr/0013-stats-without-counters.md) and [ADR-0018](adr/0018-file-import-safety.md).
