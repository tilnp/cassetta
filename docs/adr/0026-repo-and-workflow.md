# 0026. Repository and workflow

- **Status:** Accepted (amended 2026-12-05: rebase merge; 2026-12-07: no large or binary files, branch rewrites on
  instruction; 2026-12-20: a milestone over 80 commits is split into several PRs; 2026-12-23: tracking in GitHub issues, screenshots; 2026-12-24: examples of a deployment are documentation, a draft PR to show CI green, tags; 2026-12-29: the plan by version and outside the repository, handoffs, review results)
- **Date:** 2026-12-04

## Context

One owner reviews everything; most code is written by an AI assistant in sessions that end and restart. There was
no CI until 2026-12-24 (ADR-0032). Deployment setups are personal.

## Decision

- **Commits:** Conventional Commits (`type(scope)!: summary`), small, one concern each; enforced by the commit-msg
  hook in `.githooks/` (enable with `make hooks`).
- **No large or binary files** (amended 2026-12-07, after build output was committed): the pre-commit hook rejects a
  staged file over 1 MiB or with a NUL byte, and says how to untrack it; deletions always pass. The binary allowlist
  in the hook holds only the tz database ADR-0014 embeds (`internal/domain/time/zoneinfo.zip`) and the docs' screenshots
  (amended 2026-12-23): PNG files directly in `docs/images/`, made with `make screenshots` from made-up data only. The size
  limit has no exception. Build output goes to the gitignored `bin/`.
- **Branches:** one per PR (`fix/tabs-follow-session`, `feat/password-setup`, …), never work on `main`.
  `main` is never rewritten. An unmerged feature branch may be rewritten only on the owner's explicit instruction
  (amended 2026-12-07), and pushed with `git push --force-with-lease`; otherwise pushed history is never rewritten
  (no force-push).
- **Gate:** `make check` passes locally before every push. Exception: blocked work is pushed and opened as a
  **draft** PR titled `WIP: …`, with the blocker and the failing check in its description; only such a draft may be red.
  A PR marked ready needs a green `make check`, and a green CI before it is merged (amended 2026-12-24).
- **A draft PR to show CI green** (amended 2026-12-24): work that only CI can prove, such as a change to the workflows, may open its
  complete PR as a draft without `WIP:`. It is marked ready once CI is green.
- **Tags** (amended 2026-12-24): a `v*` tag publishes a release (ADR-0032), so the owner is asked before each one is pushed.
- **PRs:** one per unit of the plan (amended 2026-12-29; before, one per milestone), opened (or marked ready, if it began as a
  WIP draft) when it is complete. After that, work on the branch pauses until the owner has reviewed it; the owner merges with **rebase merge** (keeps the green slice commits for bisect); no squash, no merge commits (since 2026-12-23 the repository allows no other method). Work
  continues from the updated `main`.
- **A PR over 80 commits is split** (amended 2026-12-20: GitHub rebase-merges at most 100 commits per PR): if
  it would exceed 80 commits, it becomes several PRs, divided by slice and titled "<title> (part 1)",
  "<title> (part 2)", … without a total, which isn't known up front. Each part opens when its slices are
  complete and otherwise follows the rules above.
- **Fixes for the findings of a full-area review** are separate PRs grouped by area, under the commit limit
  in CLAUDE.md (Workflow).
- **One session = one unit of work:** one PR of the plan by default. A prompt may name several, or a part of one; that session
  continues on the PR's branch. Each session ends with a handoff in `local/handoff.md`, which holds only the latest one
  (amended 2026-12-29; before, a comment on the milestone's GitHub issue).
- **Planned by version** (amended 2026-12-29; before, by iteration and milestone): the plan is a list of versions, each a list of
  PRs. On GitHub every planned version is a milestone with its issues, which is where the public sees what comes next.
- **Tracking** (amended 2026-12-23 and 2026-12-29): one GitHub issue per open finding, task or idea, with the labels `bug`,
  `security`, `feature`, `docs` and `chore`. An issue labelled `parked` stays open but is not planned, and has no milestone. The
  plan with its slices is in `local/TODO.md`, how the finished parts were built in `local/history/`. Both were in `docs/` up to
  v0.5.0 and are still in that tag. Review results are in the PR's description. What must not be public is not filed (ADR-0023).
- **Local-only files** live in the gitignored `local/` folder: the plan, the handoff, the history, machine notes, deploy scripts and
  other personal setups. It is a git repository of its own, for text files only, without exports, databases or secrets
  (amended 2026-12-29). It never goes to GitHub, because it also holds weaknesses that aren't fixed yet. Docker, compose and reverse proxy examples are documentation (`docs/deploy.md`), with placeholders
  only (amended 2026-12-24; before, no example was committed). Secrets live in `.env` (gitignored);
  `.env.example` is committed with placeholders.
- **No references to the private predecessor project** in tracked files: decisions are justified here on their own
  terms. `make refcheck` (part of `make check`) and the pre-commit hook enforce it.
- README and docs are updated in the same change as the behaviour they describe.

## Consequences

- Review happens per PR; its slices are visible as commits, and they stay
  individual commits on `main`, so `git bisect` lands on one green slice.
- The repository is public on GitHub (`tilnp/cassetta`). Somebody who clones it gets the milestones and issues as the plan, not
  `local/`.
