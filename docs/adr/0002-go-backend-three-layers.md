# 0002. Go backend in three layers

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

The backend ingests listens, keeps an entity catalog consistent under edits, and serves aggregate statistics from
SQLite. It runs as one small container on a home server and must be maintainable for years with little churn.
The owner wants the API and the database to be replaceable independently.

Options considered: TypeScript/Node, Python, Go.
- Node: one language with the frontend, but native SQLite bindings must be rebuilt per Node ABI, and the dependency
  tree changes fast.
- Python: pleasant to write, but slower aggregation glue, a heavier image and weaker static typing.
- Go: standard library HTTP and JSON, the Go 1 compatibility promise, a static binary, a pure-Go SQLite driver,
  low memory use. Koito (MIT), a mature project in the same domain, is written in Go, so its approach can be
  studied and code adapted with notice.

## Decision

- Go, pinned in `go.mod` (`go 1.27`; the plan said 1.25, the installed toolchain at M0 is 1.27.3, so the module
  targets that). The module is `github.com/tilnp/cassetta`.
- Three layers with inward dependencies only:
  - `internal/api`: HTTP only (generated server, middleware, handlers that call services);
  - `internal/services`: use cases; depends on persistence *interfaces*;
  - `internal/persistence`: interfaces, with the SQLite implementation in `internal/persistence/sqlite`.
  - `internal/domain`: types and pure logic (keys, credit splitting, resolution, time, search folding); imports
    nothing outside `internal/domain` (its packages may import each other, e.g. `resolve` uses `keys` and `credits`).
- An architecture test (built on `go list -deps`) fails when a layer skips another, e.g. `api` importing
  `persistence/sqlite`, or a `domain` package importing anything outside `internal/domain`. It lists the module with and
  without the build tags (`e2e`, `bench`), so files behind one follow the rules too, and so does the package `web`.
- Logging with `log/slog` (JSON). `net/http` routing, with `chi` only if routing needs it.

## Consequences

- Two languages in the repo (Go and TypeScript). The OpenAPI spec (ADR-0004) generates the types on both sides.
- Swapping the database or the HTTP layer touches one layer.
- The architecture test must be in place before feature code: it is M1's first slice.
