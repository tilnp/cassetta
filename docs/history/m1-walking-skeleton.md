# M1: walking skeleton

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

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
