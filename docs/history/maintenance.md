# Maintenance outside milestones

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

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
