# 0026. Repository and workflow

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

One owner reviews everything; most code is written by an AI assistant in sessions that end and restart. There is
no CI. Deployment setups are personal.

## Decision

- **Commits:** Conventional Commits (`type(scope)!: summary`), small, one concern each; enforced by the commit-msg
  hook in `.githooks/` (enable with `make hooks`).
- **Branches:** one per milestone (`chore/m0-foundations`, `feat/m1-walking-skeleton`, …), never work on `main`.
  Pushed history is never rewritten (no force-push).
- **Gate:** `make check` passes locally before every push.
- **PRs:** at least one per iteration; by default one per milestone. After a PR opens, work pauses until the owner
  has reviewed it; the owner merges (squash). Work continues from the updated `main`.
- **One session = one unit of work** (a milestone or a TODO item), ending with a handoff in `docs/TODO.md`.
- **Local-only files** live in the gitignored `local/` folder: the working plan, machine notes, deploy scripts and
  deploy examples (everyone has their own deploy setup, so none is committed). Secrets live in `.env` (gitignored);
  `.env.example` is committed with placeholders.
- **No references to the private predecessor project** in tracked files: decisions are justified here on their own
  terms. `make refcheck` (part of `make check`) and the pre-commit hook enforce it.
- README and docs are updated in the same change as the behaviour they describe.

## Consequences

- Review happens at milestone granularity; slices inside a milestone are visible as commits.
- The repository is private on GitHub (`tilnp/cassetta`).
