# 0023. Testing and the definition of done

- **Status:** Accepted; amended 2026-12-06 (see [Amendment](#amendment-2026-12-06)), 2026-12-22 (see
  [Amendment](#amendment-2026-12-22) and [Re-reviews](#amendment-2026-12-22-re-reviews)), 2026-12-23 (see
  [Findings](#amendment-2026-12-23-findings-become-github-issues) and
  [The gate's processes](#amendment-2026-12-23-the-gates-processes)), 2026-12-24 (see
  [Firefox and WebKit](#amendment-2026-12-24-firefox-and-webkit) and [CI](#amendment-2026-12-24-ci)), 2026-12-25 (see
  [No opener policy in the WebKit tests](#amendment-2026-12-25-no-opener-policy-in-the-webkit-tests)) and 2026-12-29 (see
  [CI runs the gate in parts](#amendment-2026-12-29-ci-runs-the-gate-in-parts))
- **Date:** 2026-12-04

## Context

There is no CI (until 2026-12-24, see [CI](#amendment-2026-12-24-ci)): the local gate is the only gate. Most work is done in small slices by an AI assistant, so a
regression must show up right after the change that caused it.

## Decision

- **Test first, in small slices:** one small piece at a time: write its tests, implement it, run them and the whole
  suite of that layer; only when green, move on.
- **Go:** unit tests; integration tests on a temp SQLite file; property tests (`pgregory.net/rapid`) for keys,
  credit splitting and resolution; fuzz tests for parsers (zip, JSONL, timeframes); an architecture test
  (ADR-0002); API tests through the real router with response validation against the spec.
- **Web:** Vitest + Testing Library + MSW; every view has a test per view state (ADR-0005).
- **End to end:** Playwright with `@axe-core/playwright` for every user flow, against the binary built with the
  `e2e` build tag (ADR-0020: the only build whose ListenBrainz / Cover Art Archive base URLs can point at the fake
  servers) and those fake servers.
- **Error paths are tested as well as happy paths:** every endpoint's 4xx and 5xx responses, every service error,
  every view's error state.
- **`make check`** (tests, lint, format, types, vulnerability checks, the reference check, end-to-end tests once they
  exist) must pass locally before every push and every PR. The one exception is blocked work: it is pushed to a draft PR
  titled `WIP: …` whose description names the failing check (ADR-0026); a PR marked ready needs a green `make check`. Go
  tests run with the race detector (`-race`), which needs cgo and a C compiler for the tests only; the shipped binary
  stays static (ADR-0003). Git hooks in `.githooks/` run the fast part on each commit and enforce Conventional Commits
  (`make hooks` enables them). Lefthook was planned for this but its dependencies conflict with the other pinned Go
  tools in `tools/go.mod`, so plain git hooks are used.
- **Reviews** follow the bug and code review procedure in `CLAUDE.md`: `/code-review` (and `/security-review` for
  sensitive areas) before every PR; full-area reviews by a read-only `bug-reviewer` subagent with a coverage
  manifest. A finding is **accepted** when its confidence is ≥ 50 and a failing test reproduces it; only accepted
  findings are fixed, and one that no test can reproduce is dropped as a false positive with the reason recorded. A
  review ends when a fresh pass finds no critical or major finding with confidence ≥ 50.
- **Definition of done** for any item of the plan (ADR-0026): tests written (happy and error paths), implemented, the
  whole suite green, and lint, types, docs, README and OpenAPI all updated.

## Consequences

- Slower first steps, fewer surprises later.
- Playwright and axe are added with the first UI flow (M1 smoke test).

## Amendment (2026-12-06)

A push once went out with `make check` failing: the command that ran the gate didn't stop on its failure. The
owner decided on 2026-12-06 that the gate is enforced, not only required: `.githooks/pre-push` runs `make check`
and blocks the push when it fails (`make hooks` enables it with the others). The draft `WIP:` exception above is
the only reason to skip it, with `git push --no-verify`. `make check` also includes `cfcheck`, which fails on a raw
Unicode format character (category Cf) in any tracked or untracked, not ignored text file, and on a raw combining mark
(Mn, Me) or format character in a Go string or rune literal, which tests write as `\u` escapes (owner decision,
2026-12-08; only a testdata file that needs raw text may be allowlisted).

## Amendment (2026-12-22)

The pre-push hook ran `make check` on the working tree, not on the commits pushed: code that needed an untracked or
unstaged file passed, and so did a push of another branch or an older commit (`git push origin other`,
`HEAD~2:refs/heads/x`). Until CI takes over in R1 (GitHub Actions, once the repo is public; owner decision,
2026-12-20), the hook runs `make check` on a clean checkout of the tip of each pushed ref, not of every commit in the
range (those are to be green when committed, "test first, in small slices" above): a temporary `git worktree`,
removed after a pass, a failure or a signal (Ctrl-C, SIGTERM, a closed terminal); one left by a killed hook (SIGKILL)
is removed by the next push. It holds every file, also when the checkout is sparse. It is in the user's cache directory
(`$XDG_CACHE_HOME/cassetta`, or `~/.cache/cassetta` when that is unset or relative), not in `/tmp`: npm puts the
`node_modules/.bin` of every parent directory first on `PATH`, so another local user could plant a `node` there. A pushed deletion has nothing to check, and a commit pushed under several names is checked once (an annotated
tag counts as its commit). The hook's body is one function called on its last line, so an edit to the hook while the
gate runs can't change that push.

A fresh worktree has no `node_modules`. The checkout's `web/node_modules` and `e2e/node_modules` are copied in when
they are fresh (installed after their lockfile and `package.json`) and both files are the pushed commit's; else `make
check` runs `npm ci` there (owner decision, 2026-12-20: faster than `npm ci` on every push, and a changed lockfile
still gets a clean install; so does a changed `package.json`, whose forgotten lockfile `npm ci` refuses). The e2e
servers listen on free ports unless `E2E_PORT`, `E2E_LB_PORT` and `E2E_CAA_PORT` are set, and golangci-lint waits for another run
(`allow-serial-runners`), so the hook's run and a `make check` in the checkout don't collide.

The hooks and scripts stay compatible with bash 3.2, macOS's default, and need no GNU coreutils (owner decision,
2026-12-22). A test in `make check` forbids bash 4 constructs in them, and `make hooks-bash32`, part of `make
docker-test`, runs their tests on a real bash 3.2.

Consequence: a push takes as long as `make check` in a fresh tree (the Go build cache is shared) plus a copy of the
dependencies, a few seconds.

## Amendment (2026-12-22): re-reviews

"A review ends when a fresh pass finds no critical or major finding" asked for another pass after every round of fixes,
also when only minor findings had been fixed. Owner decision, which replaces that sentence:

- After fixes, a fresh re-review is needed only if the fix commits addressed a critical, major or security finding;
  fixes for minor findings need only `make check`. A review ends when no such fix is left without its re-review.
- Only the re-review changes: `/code-review`, `/security-review` where it applies and `make docker-test` stay required
  before a PR.

## Amendment (2026-12-23): findings become GitHub issues

Owner decision, with the move to GitHub issues in R1:

- A finding that is neither fixed nor dropped (below confidence 50, or older than the change) gets a GitHub issue of its own,
  marked as unverified until a failing test reproduces it. Review results are recorded in the PR's description (amended
  2026-12-29; before, in the milestone's issue).
- **A weakness that a guest or an unauthenticated visitor can exploit is never described in public while unfixed**: not in an
  issue, a comment, a PR or a tracked file. The owner decides whether it is fixed at once or goes into a private security
  advisory. One that only the admin can trigger is filed openly.

## Amendment (2026-12-23): the gate's processes

Owner decision (R1): a push never hangs on a process that `make check` leaves behind.

- The hook runs `make check` in a process group of its own. When it has exited, whatever is left in the group is ended (SIGTERM,
  after 2 s SIGKILL).
- The terminal's Ctrl-C therefore reaches only the hook. It passes a signal on, gives `make check` 5 s to stop and ends the
  rest, then removes the worktree. SIGTERM, SIGHUP and SIGQUIT are treated alike. If the hook itself is killed (SIGKILL), a
  small watcher process ends the gate, and the next push removes the worktree.
- The gate's output goes to a file, and the hook shows the file as it grows. A reader that pauses (a pager) holds up neither the
  gate nor the log, and the hook waits for it at the end, so nothing is lost. After a failed run the file is kept as
  `~/.cache/cassetta/logs/pre-push-<UTC time>-<commit>-<hook's process id>.log` (under `$XDG_CACHE_HOME` if that is set),
  readable by its owner only, and the hook prints the path. The newest ten are kept. A passing run or a signal leaves none. A
  log that can't be written or kept doesn't change the result; what couldn't be written isn't shown either, and the hook
  says that the log is incomplete.
- A process that left the gate's group isn't ended. If it holds the output open, the log ends 2 s after the last process
  of the group.
- The hook returns `make check`'s status. The gate has no keyboard, and Ctrl-Z stops the hook, not the gate.

## Amendment (2026-12-24): Firefox and WebKit

Owner decisions (R1): the Playwright suite had only ever run in Chromium.

- `make e2e-browsers` runs the whole suite in Firefox and then in WebKit. It is required before every PR, and in CI once there
  is one. `make check`, and so the pre-push hook, stays Chromium only: `make e2e` sets the browser itself, so an exported
  `E2E_BROWSER` can't take Chromium out of the gate. The Docker smoke is Chromium only: it tests the image.
- `E2E_BROWSER` (`chromium`, `firefox` or `webkit`) picks the browser when Playwright is run directly. Any other value fails.
- Where Firefox or WebKit rounds a size differently, that one check may allow them up to 1 px. Chromium's value stays. A larger
  difference is a bug or a design decision.
- A test is skipped in a browser only with the owner's OK, and only where the browser can't do what it tests. Two are (owner, 2026-12-27, #153):
  - `modal-scrollbar.spec.ts` in headless Firefox: Playwright's build hides every scrollbar there, and nothing overrides that. So CI doesn't check Firefox for a page that shifts
    sideways. After a change to modals or to what is fixed at the page's right edge, run it by hand in a Firefox with a window, on a virtual screen; the command is in the file.
  - The touch tests of `modal-scroll.spec.ts` in Firefox and WebKit: Playwright can simulate a finger that scrolls only in Chromium.

- **A wide font** (owner, 2026-12-26): the page is set in the system's font, so a layout could fit on one machine and not on the next (#147). The tests of
  what fits (tag `LAYOUT`) run twice in every browser: in the machine's font, and in DejaVu Sans, one of the widest a system comes with. It is a
  development dependency of `e2e/` only (`dejavu-fonts-ttf`, Bitstream Vera license), so it is the same everywhere and never shipped. `cutOff` (`e2e/tests/cut.ts`) says
  what a reader can't read: a figure, a date or a heading that is cut, texts on one another. Only a test whose outcome a wider text can change has the tag
  (owner, 2026-12-27): what is cut, wraps or scrolls, how large a text makes its box, a skeleton against its page. Fixed sizes, places and
  behaviour are tested in the machine's font only. `e2e/config.test.ts` holds examples of both.

Limit: Playwright's WebKit on Linux is Safari's engine, not Safari. Fonts, form controls and the system's keyboard settings
differ on macOS and iOS, and nothing tests those.

## Amendment (2026-12-24): CI

GitHub Actions run `make check`, `make e2e-browsers` and, for a pull request into `main`, `make docker-test`
([ADR-0032](0032-releases-and-ci.md)).

- **CI is the required gate:** a pull request is merged only when it is green. The pre-push hook stays as it is (owner decision, 2026-12-23): it is
  the early check, which finds a problem before the pull request does. `make e2e-browsers` and `make docker-test` still run on the author's
  machine before the pull request opens.
- **No retries and no skipped tests** (owner decision, 2026-12-24), but for the two a browser can't run (above). A test that fails only on the slower runners has a cause: usually a fixed sleep
  that assumes a state is reached, which becomes a real signal.
- `make check` includes `actionlint`, and `internal/buildtest` checks the rules for workflows.

## Amendment (2026-12-25): no opener policy in the WebKit tests

Owner decision ([#131](https://github.com/tilnp/cassetta/issues/131)). `Cross-Origin-Opener-Policy: same-origin` (ADR-0020) makes WebKit
change the process during a page's first navigation. Because of a [bug in WebKit](https://bugs.webkit.org/show_bug.cgi?id=325840), that
navigation now and then stalls under load, although the server has answered. It failed CI twice in one day. Playwright 1.66.1 still has it.

- **In WebKit only, the tests run without this header.** `e2e/playwright.config.ts` sets `CASSETTA_E2E_NO_COOP=true` for that browser. Every
  other test keeps the header: the Go tests, Chromium, Firefox and the Docker smoke.
- **The switch exists only in an e2e build** (`internal/api/opener`). A test in the default build sets the variable and asserts that every kind
  of answer still has the header.
- This is no retry and no skipped test: the whole suite still runs in WebKit, and both rules stay.
- **It is temporary.** It goes once a Playwright release contains WebKit's fix ([#134](https://github.com/tilnp/cassetta/issues/134)).

Considered: re-running a job that failed this way (loosens the rule against retries); WebKit as a check that doesn't block (real failures
would be overlooked); no header at all (weakens the app for a bug in a browser).

Limit: nothing tests Cassetta with this header in WebKit. A visitor with Safari could in principle meet the same stall.

## Amendment (2026-12-29): CI runs the gate in parts

Owner decision ([#173](https://github.com/tilnp/cassetta/issues/173)). A pull request waited 25 to 37 minutes for `make e2e-browsers` and 20 to 30 for `make check`.

- **CI runs both commands in parts, at the same time** ([ADR-0032](0032-releases-and-ci.md)). On the author's machine and in the pre-push hook each stays one command.
- **A new check becomes a prerequisite of `check-go` or `check-web`,** the two halves of `check` in the Makefile. `e2e-browsers` is `e2e-firefox` and `e2e-webkit`. A test
  (`TestCIRunsEverything`) fails if CI misses a command that `make check` or `make e2e-browsers` runs, or a shard of one.
- **WebKit, the slowest, runs in two shards:** `make e2e-webkit SHARD=1/2` and `SHARD=2/2`. Every test still runs. `SHARD` counts only as an argument of `make`, so an exported one
  can't leave tests out.
- **Each shard has a server of its own,** so the projects that prepare it (`first-run` to `covers`) and `backup` after them run in each. Only the browser's own project and its wide-font one are divided.
- **No project may depend on the browser's projects.** Playwright doesn't divide a project that another one depends on: the first shard would run everything, the others nothing,
  and all would pass. So `backup`, which must run last, is the teardown of `covers`. `e2e/config.test.ts` checks that the shards divide the tests and together have them all.

Consequence: as a teardown, `backup` runs also after a failed test. If the setup itself failed, its tests fail too. The first failure is the one to look at.
