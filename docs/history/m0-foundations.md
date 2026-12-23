# M0: foundations

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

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
  on 2026-12-04 (the owner accepted the plan defaults). See [Open questions](questions.md).
- **Next:** after PR #1 is merged, M1 (walking skeleton) in a new session opened in this repository, starting with
  the architecture test, then the toolchain bump (GO-2026-6859).
