# Iteration 1 fix phase: the ten PRs

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

#### 1. `fix/a5-keys` (Opus; `/security-review`: guest visibility) — done, [PR #15](https://github.com/tilnp/cassetta/pull/15)

Opus because the parser's grammar for the new forms is a design choice inside ADR-0010's amendments: where an
unclosed or nested part ends, what of `(Remix feat. X)` stays, and how an artist name's feat. part fits ADR-0008's
source order.

Findings:

- A5 hidden-artist leak, major, security, 70 (`internal/domain/keys/feat.go:11`, `:13`, `:53`; `display.go:14`).
- A5 dash after two leading feat. parts, minor, 80 (`internal/domain/keys/feat.go:128`).
- A11 a feat. part in an artist name, minor, 35, owner-accepted (`internal/services/stats/stats.go:243`, `:218`; the
  fix is in `internal/domain/credits/`).
- Question 44's golden cases (not a finding).

The grammar (decided in the plan check, within ADR-0010's amendments of 2026-12-20):

- **Brackets:** round and square, ASCII and fullwidth (`（）［］`), nesting together; a closer closes the innermost
  open bracket of either kind.
- **A bracketed part:** a group at any depth (not only top level) whose content, trimmed, starts with "feat.",
  "feat", "ft." or "featuring" and names someone. After "feat." the name may follow without a space (`feat.X`);
  after "feat", "ft." and "featuring" a space is still needed ("Ft.Worth", "Featuringly" stay).
- **Unclosed:** an opening bracket that never closes, whose content starts like a bracketed part, runs to the end of
  the title (`Song (feat. X - Remix` credits "X - Remix").
- **Unbracketed:** " feat.", " ft. " or " featuring " at any depth, after a space or a closing bracket (a part
  right after a removed one); it runs to the next bracket (opening or closing) or dash separator, so `(Remix feat. X)`
  keeps `(Remix)`. A leading one stays display-only (question 32); "feat" without a dot never (question 44).
- **A bracketed name:** an unbracketed part whose name is a bracket group (`feat. (X)`) takes that group, and the
  name is its content; a bracketed part's name that is one whole group (`(feat. (X))`) is unwrapped the same way.
- **What is left:** a removed part and the spaces around it vanish after an opening bracket, before a closing one and
  at either end; elsewhere they become one space ("Song(feat. X)Remix" → "Song Remix").
- **Dashes:** a part that only removed text precedes counts as leading, so the dash after each leading part goes.
- **Artist names:** `credits.Split` takes the feat. parts off first (one exported `keys` function, the parser the
  title uses, leading parts excluded); the rest splits by the separators and never-split list, then the parts' names
  by the title-feat rules (separators plus " & ") follow, deduped by fold: "Alpha (feat. Hush), Beta" → Alpha, Beta,
  Hush. An override still wins over everything. A name that would be empty stays whole. One level only: a part's
  name isn't parsed again (bounded work for a 1 MiB name; ADR-0018).
- **Work stays linear** in the input (`TestHugeTitlesAreLinear` gains the new forms).

Slices:

- [x] Plan check against ADR-0008, -0009, -0010 and -0012 (the 2026-12-20 amendments) and docs/schema.md: the
      grammar above; the pattern-search slice names `keys.WithoutFeats` (there is no `keys.TrackDisplay`) and the new
      caller `credits.Split`; question 48's `golden.NeedsEscape` slice added before the re-pin. docs/schema.md needs
      no change (`credits.title_feats` and `credit_artists` keep their shape).
- [x] The leak, one slice per form: fullwidth brackets `（feat. X）`, `( feat. X )`, an unclosed `(feat. X`, a nested
      or later part `(Remix feat. X)`, `feat.X`, `(feat. A)feat. X`, `feat. (X)`. Tests in
      `internal/domain/keys/{track,display}_test.go`: `keys.Track` gives the plain title's key and returns X as a
      feat. name, and `WithoutFeats` drops X. Fails today: the key keeps the part, X isn't returned, the guest title
      keeps X.
- [x] The leak end to end: with X hidden, a guest's top tracks show no title or credit with X for any of the forms
      (a `services/stats` test with the guest viewer). Fails today.
- [x] The dash: `(feat. X) - (feat. Y) - Song`, also with three leading parts and each dash variant the keys accept,
      has the key of `Song` and a guest sees `Song`; a dash that is the title's own stays. Fails today: the key is
      `- song`.
- [x] Artist names: `Alpha (feat. Hush)` and `Alpha [feat. Hush]` as `artist_name` without `artist_names` are
      credited as Alpha (primary) and Hush; the same as an `artist_names` entry, and as `release_artist_name` (the
      album artist is Alpha). Tests in `internal/domain/credits/` and `internal/domain/resolve/`. Fails today: one
      artist named `Alpha (feat. Hush)`.
- [x] Artist names end to end: with Hush hidden, a guest sees Hush in none of the three top lists (the A11 finding's
      case, a `services/stats` test). Fails today.
- [x] Question 44: golden cases "Little Feat" (an artist name, one credited artist) and "A Feat of Strength" (a title:
      key and guest title unchanged). They pass today and pin that the new parser leaves them alone.
- [x] Question 48 (A14b, deferred, confidence 40): `golden.NeedsEscape` escapes U+2212 MINUS SIGN (a dash to the
      fold) and U+201A (looks like ","), before the re-pin adds such inputs. Test: `NeedsEscape` of each is true and
      `Escape` writes them as `\u` escapes (`internal/testutil/golden/escape_test.go`). Fails today: both written raw.
- [x] The golden table re-pinned (`internal/domain/keys/testdata/`); the commit lists each changed row and why. Key
      version stays 1.
- [x] Pattern search: every caller of the feat. parser (`credits.TitleFeats`, `credits.Split`, `keys.WithoutFeats`
      for track and release titles a guest sees) checked against the new forms, each gap a slice with its own test.
      One gap: a part's name was read one level deep only, so "Alpha (feat. Beta (feat. Hush))" and a title three
      parts deep credited "Beta (feat. Hush)", naming a hidden Hush inside a visible artist (`credits.TitleFeats`,
      `credits.Split`). Fixed in the parser: parts nest as a tree read in one pass, each named apart
      (`TestNestedFeatParts`, `TestSplitNestedFeatParts`). `keys.WithoutFeats` (the only display caller, in
      `stats.forGuests` for track and release titles) shares the cut, so no gap there; the guest's artist names
      (top artists, a track's credit, a release's album artist) are credits, split now. `FuzzFeats` added: the
      perf test found a panic in the tree's first version, and a panic here would stop an import or sync.

Docs: the status lines of ADR-0008 and ADR-0010 say implemented; the amendments already say what changes. Done:
both status lines, ADR-0008's amendment says how `credits.Split` does it, ADR-0010's records the grammar above.

Handoff (2026-12-21):

- **Done:** every slice above, test first, each seen to fail (the two end-to-end tests and question 44's rows
  against main's code), `make check` green on every push. Findings fixed: A5 hidden-artist leak (all seven forms),
  A5 dash after leading parts, A11 feat. parts in artist names; question 44's golden cases; question 48's
  `golden.NeedsEscape` (U+2212, U+201A), reproduced by a failing test. The pattern search found one more gap
  (nested parts' names), fixed with its own tests; `FuzzFeats` added. Golden tables re-pinned, key version 1.
- **PR:** [#15](https://github.com/tilnp/cassetta/pull/15); `make check` and `make docker-test` green.

Reviews (2026-12-21, a later session; bug review steps 5 to 8):

- **Run:** `/code-review` on the branch (6 findings), `/security-review` (guest visibility; 3 findings, 1 at 8/10),
  and fresh `bug-reviewer` passes on the area (keys `feat.go`, `display.go`, `track.go`, `title.go`, `release.go`,
  `fold.go`; credits `split.go`, `artists.go`, `credit.go`; `stats.go`'s guest path), each with a complete coverage
  manifest. Pass 1: 1 major (80), 5 minor. Pass 2: 1 major (70), 1 minor (75), 3 minor below 50. Pass 3: 1 major
  (75), 2 minor below 50. Pass 4: 1 major (65), 1 minor (50). Pass 5: no critical or major; 3 minor (70, 60, 55),
  all memory, and 2 below 50 (about 2.3 million random titles and names found no hidden artist shown to a guest).
  Pass 6 (the fixes since pass 5): no critical or major, outputs unchanged against the code before them (2.2 million
  random inputs); 2 minor (85, 75), memory, and 1 below 50.
  Pass 7 (the last two fixes): no critical or major, none at 50 or above that they introduced; outputs unchanged
  (2 million Split comparisons over five rule sets, 300,000 titles), the new memory rows failing on the code before.
- **Verified through the guest API**, not only the parser: `internal/api/stats_feat_test.go` (first commit of the
  review) ingests every form, the seven A5 ones, nesting, the A11 artist names and each form found since, hides the
  artist and checks that no guest response body of top artists, tracks or releases names it, with every entry still
  listed and the admin's tracks all crediting it. Fails on main (all three lists leak).
- **Accepted and fixed** (each a failing test, then the fix, one commit, `make check` green on push):
  - Parser memory (`/code-review`): 1 MiB of "(" took 494 MiB (main 18); then, by the pattern search, titles with
    parts 98 to 258 MiB; then dense " ft." parts 70 MiB (pass 2, measured). Now at most 48 MiB, peak live 30 to
    36 MiB (`TestHugeTitlesBoundedMemory`, `TestCutFeatsBoundedMemory`). Under `-race` the per-group and per-match
    regexps allocated gigabytes (pooled machines are dropped), so `featWord` and `featInline` are scanners, each
    checked against its old regexp. `TestHugeTitlesAreLinear` under `-race`: 8 s (24 s before, 4.6 s on main).
  - "Song feat. A feat. (X)" (pass 1 major 80, `/security-review`): X uncredited and left in a guest's title, or
    "(X)" in the title while X was credited; the parts the group follows now end with it.
  - "Song feat. feat. Hidden" (pass 1, 60; `/code-review`; `/security-review`; also on main): an artist "feat.
    Hidden" shown to guests; a repeated word is a part. Then "feat.feat.Hidden" (pass 2 major 70): a word run into
    "feat." starts a part.
  - A separator at a feat. name's edge (`/security-review` 8/10, `/code-review`): "Alpha feat. Hush, " credited
    "Hush,", "(feat. Hidden & (feat. Other))" "Hidden &" (regressions from main). The pattern search found the same
    at the end of an artist name's rest ("Beta,").
  - An artist name's unbracketed part stopped at a title's tails (`/code-review`): "Alpha ft. Hush (Live)" made the
    primary artist "Alpha (Live)" (main: Alpha). In a name it runs to its group's or the name's end; then pass 2's
    off-by-one (75): "Alpha (Beta feat.) Gamma" ran past its bracket.
  - An unbracketed part inside a bracketed one stopped at a title's tail (pass 3 major 75, a regression):
    "Song (feat. Hidden ft. Other (Live))" credited an artist "Hidden (Live)" (main: Hidden, "Other (Live)"). It
    now ends at its group's end, as in a name.
  - A group a part takes as its name (pass 4 major 65): "Song feat. (Hidden ft. Other (Live))" credited
    "Hidden (Live)"; such a group holds names, as a bracketed part does.
  - The parser's memory on chained words (pass 4, 50; pass 5, 70): "feat." repeated, each run into the next, 87 MiB;
    then "( feat.feat.X" groups, whose chain was followed twice, 69 MiB under `-race`. The chained starts are counted
    first and each chain followed once.
  - The leading-part regexp ran in every mode (pass 5, 60): crediting a title of 81,513 parts parses each part's name,
    792 MiB under `-race` (main 70); it runs for a guest's title only, 82 MiB
    (`TestTitleFeatsManyPartsBoundedMemory`).
  - `credits.Split` on a 1 MiB artist name (pass 5, 55): 111 to 240 MiB (main 42 to 51), the name cleaned and folded
    four times, the never-split names read for every part, a name ending in a space parsed twice. `clean` collapses
    spaces in one copy (checked against the old `Join(FieldsFunc)`), the never-split names are read once, the raw
    cut is skipped when the name differs from its cleaned form only in white space (3 million random inputs, no
    difference). 9 to 53 MiB (`TestSplitHugeNameBoundedMemory`).
  - A title or name that isn't clean was cut twice (pass 6, 85): one format character, dash variant or non-NFC
    spelling in front of a 1 MiB title of parts, 97 to 111 MiB under `-race`. A string over 64 KiB, no real title,
    now keeps its spelling only without parts; with them it is shown cleaned, once parsed
    (`TestWithoutFeatsHugeTitleCleaned`).
  - `credits.Split` on a 1 MiB name of distinct artists ending in a part (pass 6, 75): 104 MiB (main 62), its names
    folded and deduplicated twice; now one list, each name folded once (2 million random names and four rule sets,
    the same artists), and the parser's stack of kept bytes sized once.
  - Never-split suggestions read LB's names once per part (pass 1, 55): 20,000 parts and 9,000 LB names took
    2 min 25 s per listen; now once per credit (0.7 s).
- **Rejected** (reported, not fixed; the owner may overrule):
  - A never-split entry that holds a feat. word ("Alpha feat. Hush") no longer keeps a name whole, and the LB
    suggestion can offer one (`/code-review`; pass 1 at 30): the amendment takes parts off first. Below 50: LB's
    names are single artists' credit names, which don't hold " feat. ", and an override still keeps a name whole.
    **Decided (owner, 2026-12-22): the feat. part wins**, as implemented; question closed.
  - The edge padding with an admin's word separator such as " x " (pass 3, 35): "(feat. Malcolm X)" would credit
    "Malcolm". Latent: the separators are a setting with no way to change them yet; the default ones need a
    punctuation mark or a word that can't end a name. To revisit when the separators become editable.
  - "Song (feat. feat Hidden)", a dotless second word (pass 3, 25; same on main): "feat" without a dot is a part only
    at a group's start (question 44).
  - "Song (Remix - feat. X)" keys "song (remix -)" (pass 1, 40): the dash rule covers a part that ends the title,
    not one that ends a group. Below 50.
  - Leading forms such as "feat. - Hush" or "Song ft. ]Hush" that main stripped by accident (`/security-review`,
    dismissed by it): they credit nobody, so no hidden artist is named.
  - An artist name that is nothing but parts, "(feat. Hidden) ft. Other" (pass 5, 30): it stays whole, as ADR-0008
    says, then the " ft. " separator splits it, crediting "(feat. Hidden)" and Other. Contrived; below 50.
  - `TitleFeats` builds a splitter for every part (pass 6, 40): 78 MiB under `-race` for 81,513 parts (main 273), the
    never-split list being three names that can't be edited yet. Below 50.
  - `credits.Split` on 1 MiB of short distinct names (pass 7, 55): 66 to 69 MiB, its lists grown by copies. Not from
    this PR: main takes 68 to 84 MiB on them, and PR 4's per-listen limit (question 45, 10,240 bytes) makes it moot.
    Building a splitter per `artist_names` entry (pass 7, 35) is the same family, mostly as on main.
  - Not a defect, a question for the owner: CJK brackets (`【feat. X】`, `〔〕`) aren't brackets to the parser, so X is
    neither credited nor removed. **Decided (owner, 2026-12-22): `【】`, `〔〕` and `［］` are brackets** (`「」`, `『』`
    are quotes, not brackets); fixed below.
- **Accepted limits** (owner, 2026-12-22; ADR-0010, "Known limits"): for a malformed or contrived title or name,
  hiding an artist is best effort; the well-formed feat. forms are guaranteed. Reported, not fixed:
  - "Song feat. (Other) & Hidden" keys "song & hidden", credits Other, a guest sees "Song & Hidden" (pass 5, 35;
    "Song feat. Other & (Hidden)" the same on main): by the grammar, a part that names nobody before a group takes
    only the group.
  - "Alpha•feat. Hidden" credits "feat. Hidden" (pass 2, 30; same on main): "•" isn't a space before the word.
  - A bracketed part with text after it inside another: "(feat. Hidden (feat. Other) Remix)" credits "Hidden Remix"
    (pass 3, about 40; main credited "Hidden (feat. Other) Remix", which named Hidden too).
  - A name with a bracketed artist inside a part: "(feat. (X) & Y)" credits "(X)", "feat. ((X))" "(X)",
    "Alpha feat. (Hidden), Beta" "(Hidden)" (`/code-review` nit; pass 1 at 40, pass 2 at 30; same on main): the
    grammar unwraps only a name that is one whole group, and `review_test.go` pins it.
- **`FuzzFeats`** costs `make check` nothing (its seeds run in 0.04 s); fuzzing it ran 1 to 2.5 million inputs
  after each parser fix, no failure. The memory and linearity tests take the keys package from 6 s to 34 s under
  `-race` (credits 23 s to 30 s), but the packages run in parallel: the whole Go suite takes 52 s, main 54 s, so
  `make check` and the pre-push hook are no slower.
- **Commits:** 39 on the branch with this one, under the 80 limit; `make check` green on every push.
- **Next:** the owner's review of this PR; then PR 2, `fix/pre-push-gate`, from `main`.
- **Open questions:** the never-split question above; CJK brackets. Both decided by the owner on 2026-12-22 (below).

Owner decisions (2026-12-22), a later session on the same branch:

- Never-split vs a feat. part in an artist name: the feat. part wins (as implemented); question closed.
- CJK brackets: `【】`, `〔〕` and `［］` are brackets for feat. parts; `「」` and `『』` are quotes, not brackets.
- ADR-0010 records the known limits: for malformed or contrived titles hiding an artist is best effort, the
  well-formed feat. forms are guaranteed; the four leak cases above are accepted limits, not rejected findings.
- A title or name over 64 KiB shown cleaned when it has parts: accepted.

Slices:

- [x] Plan check against ADR-0010's grammar (brackets nest together, a closer closes the innermost of any kind; to
      the feat. parser only, not to tag groups) and ADR-0012: `［］` is a bracket already, `【】` and `〔〕` are new.
      Every place that knows the bracket set is in `internal/domain/keys/feat.go` (`bracketAt`, `scanInline`,
      `opensBefore`, `groupList.get`); `title.go`'s tag groups stay ASCII. docs/schema.md: no change.
- [x] The guest-API test runs its listens in chunks of at most 25 (the guest's top-list cap with `guest_show_more`),
      so new forms don't push entries past the cap. Test: `TestStatsFeatFormsNeverNameAHiddenArtistToGuests` stays
      green with every entry listed per chunk. No behaviour change.
- [x] CJK brackets: `【feat. X】`, `〔ft. X〕`, unclosed `【feat. X`, `【feat. A】feat. X`, `feat.【X】`, nested in
      another kind (`(Remix 〔feat. X〕)`, `【Mix ［feat. X］】`) and leading `【feat. X】 - Song` have the plain
      title's key, credit X and a guest doesn't see X; `「feat. X」` and `『feat. X』` stay as they are; `【Live】` is no
      tag group. Tests: `featForms` (`internal/domain/keys/review_test.go`), golden rows (re-pinned, key version 1),
      `credits.Split` of `Alpha 【feat. Hush】` and `Alpha 〔feat. Hush〕`, and the guest-API test with the forms in a
      title, a release title and an artist name. Fails today: the key keeps the part, X isn't credited, a guest's
      response names Hidden. Done: `wideBrackets` in `feat.go` (`bracketAt`, `scanInline`, `opensBefore` read it;
      a closing bracket's width is its rune's), `TestWideBracketsAreThreeBytes` guards the byte `bracketAt` looks
      at, the memory test and `FuzzFeats` gained CJK inputs (8.6 million fuzzed, no failure). Golden: six rows added
      (`【feat. X】`, `〔ft. X & Y〕 - Remix`, `［feat. X］`, `【Live】`, `「feat. X」`, `『feat. X』`), no existing row
      changed, key version 1. The guest-API test now runs in two chunks.
- [x] ADR-0010: a "Known limits" section (the four cases); ADR-0008/0010 grammar sentences list the new brackets.
      Done: ADR-0010's amendment of 2026-12-22 (guaranteed vs best effort, the four cases), its grammar's bracket
      line (in the CJK commit), the CLAUDE.md digest row. ADR-0008 names no bracket set: no change.
- [x] `/code-review` over this session's commits; accepted findings fixed test-first; `make check`, `make
      docker-test`, push, PR description and handoff. Done: `/code-review` on `e6a649c..HEAD` found no important
      findings, so nothing to fix; `make check` green on every push, `make docker-test` passes.
- [x] `/security-review` over `e6a649c..HEAD` (guest visibility, as CLAUDE.md requires); accepted findings fixed
      test-first. Done: no findings. The one production change (`wideBrackets` in `feat.go`) was traced through
      keys, credits (`credits.Split`) and the guest title (`WithoutFeats`); every former fullwidth-only path now reads
      `bracketAt` or `wideBrackets`; twelve well-formed and mixed forms with `【】`/`〔〕` (nested, adjacent, unclosed,
      leading, a closing bracket before an inline part, invalid UTF-8 around them) credit the hidden artist and keep it
      out of the guest title. Nothing to fix, so no code commit and no `make docker-test` rerun.

Handoff (2026-12-22):

- **Done:** the owner's four decisions. The never-split question is closed (a feat. part wins, as implemented). `【】`
  and `〔〕` are brackets to the feat. parser (`［］` already were); `「」` and `『』` stay quotes, pinned by tests. Each
  new form was seen to fail first in `TestFeatForms`, the golden table (six rows added, none changed, key version 1),
  `TestSplitFeatParts` and the guest-API test, which now runs in chunks of the 25-entry guest cap (two chunks, 30
  forms). ADR-0010 has a "Known limits" amendment (well-formed forms guaranteed, malformed ones best effort, the four
  cases), the four cases are accepted limits above, and the CLAUDE.md digest row says so. The 64 KiB cleaned
  spelling is accepted as implemented.
- **Review:** `/code-review` over this session's commits only: no important findings. `/security-review` over
  `e6a649c..HEAD` (a later session, 2026-12-22): no findings, nothing to fix. No fresh `bug-reviewer` pass was run.
- **PR:** [#15](https://github.com/tilnp/cassetta/pull/15), description updated; 44 commits with this one, under the
  80 limit (45 after the security-review bookkeeping commit).
- **Next:** the owner's review of PR #15; then PR 2, `fix/pre-push-gate`, from `main`.
- **Open questions:** none.

#### 2. `fix/pre-push-gate` (Opus) — done, [PR #16](https://github.com/tilnp/cassetta/pull/16)

Opus because of the hook's design: a temporary `git worktree` per pushed tip, its dependencies (question 46, decided: reuse `web/node_modules` and `e2e/node_modules` when the lockfile's hash matches the pushed commit's, else `npm ci`), its
cleanup after a failure or Ctrl-C, and free e2e ports that Playwright's workers agree on.

Findings:

- A14b the pre-push hook checks the working tree, not the pushed commits, major, 70 (`.githooks/pre-push:10`).
- W3b fixed e2e ports, minor, 30, owner-placed (`e2e/playwright.config.ts:12`).
- A14b the pre-commit file list without `-z`, minor, 85 (`.githooks/pre-commit:49`; `:53`, `:59`, `:63`, `:67`).
- A14b a staged type change skips the pre-commit checks, minor, 75 (`.githooks/pre-commit:7`).
- A14b `docker-test.sh` hangs on the regression it checks, minor, 70 (`scripts/docker-test.sh:37`).

Slices (plan check, 2026-12-22: the tests below replace two the plan named; a Go test that runs the 47 s
`make e2e` inside `make check` is too slow, and a fake `npm` would test a second copy of the Makefile's install
recipe):

- [x] Plan check against ADR-0023, ADR-0026 and R1's CI item: the hook is the gate until R1's CI; ADR-0023 gets the
      amendment, ADR-0026 needs none (it names only the pre-commit hook's rules).
- [x] Free e2e ports: without `E2E_PORT` and `E2E_LB_PORT`, the Playwright config picks two free ports once and puts
      them in the environment, so its workers inherit them (as `E2E_DATA_DIR` is now). Test: `e2e/ports.test.ts`
      (`node --test`, a new `test:unit` script that `make e2e-check` runs): with 18080 and 18081 held by a listener,
      the ports picked are free and differ; set ones are kept and nothing is picked. Fails today: no picker. Done
      when green, and a manual `make e2e` with 18080 and 18081 held passes (fails on `main`). Done: green; the
      manual run passed (144 tests) with both ports held.
- [x] The e2e servers don't inherit `CASSETTA_*` (W3b, deferred, confidence 40, question 48): a test loads the
      config with `CASSETTA_ADMIN_PASSWORD_HASH_FILE` and `CASSETTA_TIMEZONE` set and merges each server's
      environment as Playwright does (`{...process.env, ...env}`): neither is left. Fails today. Done: green
      (`e2e/config.test.ts`); `make e2e` with both exported passes.
- [x] The docker smoke keeps `CASSETTA_DOCKER_URL`: the slice above deleted every `CASSETTA_*` variable from
      `process.env`, and `e2e/docker/smoke.spec.ts` imports the config, so `make docker-test`'s smoke lost its URL
      (found by `make docker-test`, which `make check` doesn't run). Test: `e2e/config.test.ts` also checks that
      loading the config leaves the process's environment alone. Done: green; each server's env now sets the
      inherited names to undefined (left out by Node's spawn); `make docker-test` and `make e2e` with the caller's
      variables exported pass.
- [x] Pre-push checks the pushed commits: `internal/buildtest/prepush_test.go`, real `git push` runs to a bare
      remote with a stub `make` that runs a committed gate script: code that needs an untracked file, a committed
      failure fixed only in the working tree (A14a's push half, deferred, confidence 30, question 48),
      `git push origin other-branch` from a branch whose working tree passes, and `HEAD~2:refs/heads/x`; each fails
      the push, a clean push still passes, `make check` runs in a temporary worktree, and the worktree is gone after
      a failure and after Ctrl-C (SIGINT). Fails today: all four pass. Done: green
      (`TestPrePushChecksThePushedCommits`, `TestPrePushCleansUpAfterCtrlC`).
- [x] Worktree dependencies: the hook copies `web/node_modules` and `e2e/node_modules` from the checkout it runs in
      when that copy is fresh (its `.package-lock.json` newer than its lockfile) and the lockfile's hash equals the
      pushed commit's; else it copies nothing and `make check`'s own rule runs `npm ci`. Test (`prepush_test.go`,
      the stub `make` records what it finds): a matching hash finds `node_modules` fresh for make; a changed lockfile
      or a stale copy finds none. Fails today: no worktree. Done: green (`TestPrePushReusesNodeModules`); a real
      push without the copy ran `npm ci` in the worktree and passed, later ones copied both.
- [x] The hook is read whole before it runs: bash reads a script as it runs it, and the hook lives in the working
      tree, so editing `.githooks/pre-push` during a push broke that push with a syntax error (seen on this branch).
      Test (`prepush_test.go`, a copy of the hook that the gate rewrites mid-run): the push still passes. Fails
      today. Done: green (`TestPrePushIsReadWholeBeforeItRuns`; the body is one function called on the last line).
- [x] Pushing a deletion (`git push origin :x`) runs no checks; a push of several refs checks each tip once.
      Done: green (`TestPrePushChecksEachTipOnce`).
- [x] Pre-commit with `-z`: `internal/buildtest/precommit_test.go` with a staged name with a space, one with
      non-ASCII characters, one starting with `:(` and `web/--write`; each is checked as a path by the reference, Go
      and web checks (stub `make`, `go`, `npx`, `npm` record their arguments). Fails today. Done: green
      (`TestPreCommitChecksNamesAsPaths`); web paths reach prettier and eslint as `./name`, and a `git grep` error
      fails the hook instead of passing as no match.
- [x] Pre-commit and a type change: a tracked symlink replaced by a 2 MiB binary file, staged alone, is refused.
      Fails today. Done: green (a case in `TestPreCommitRejectsLargeOrBinaryFiles`); the file list includes T.
- [x] `docker-test.sh`: the check that `serve` refuses to start without the admin hash runs the container detached
      and fails when it still runs after a timeout (`DOCKER_TEST_REFUSAL_TIMEOUT`, default 30 s). Test
      (`internal/buildtest/dockertest_test.go`, a fake `docker` and `go` on `PATH`, the container never exits): the
      script fails within the timeout and names the reason. Fails today: it hangs. Done: green
      (`TestDockerTestScript`, also the passing refusal); `make docker-test` passes.

- [x] Docs: an ADR-0023 amendment (the pre-push hook runs `make check` on a clean checkout of each pushed tip, until
      CI in R1); CLAUDE.md's Commands and Rules lines on the hook and its ADR digest row, README (`make hooks`, `make
      e2e`) and docs/architecture.md, in the same change. Done.

Review slices (2026-12-22: `/code-review` over the PR, `/security-review`, and one fresh `bug-reviewer` pass with the
ADR-0023 amendment; one finding per commit, its test first; numbers in brackets are the confidence):

- [x] The gate's lint waits for another golangci-lint run instead of failing after 5 s (major, 80). Test:
      `internal/buildtest/golangci_test.go` holds golangci-lint's lock for 8 s.
- [x] Pre-commit runs on bash 3.2, macOS's default (owner decision, 2026-12-22): a `read -d ''` loop instead of
      `mapfile -d` (major, 95). Test: a lint of the hooks and scripts for bash 4 constructs, in `make check`.
- [x] Pre-push runs on bash 3.2: no empty array expanded under `set -u` (major, 90). Test: `make hooks-bash32`, the
      hook tests in a bash 3.2 container, part of `make docker-test`.
- [x] Pre-commit fails when `git diff` fails, instead of passing with nothing checked (minor, 55). Test: a stub `git`.
- [x] A symlink staged under `web/` isn't passed to prettier, which refuses one (major, 80). Test: `precommit_test.go`.
- [x] The gate's worktree is not under a world-writable directory: npm runs a `node` planted in
      `/tmp/node_modules/.bin` (security, medium, 80). Test: `prepush_test.go`, `make` runs under the user's cache
      directory, not `TMPDIR`.
- [x] Cleanup drops only the hook's own worktree entry: `git worktree prune` also dropped the owner's worktrees whose
      directory is missing for now, an unmounted drive (major, 90). Test: such a worktree survives a push.
- [x] A second Ctrl-C doesn't stop the cleanup (minor, 70). Test: signals sent during it, for INT, TERM and HUP.
- [x] A killed hook's worktree is removed by the next push, a running push's is not (minor, 85). Test: SIGKILL.
- [x] `node_modules` are reused only when `package.json` is the pushed commit's too (major, 75). Test:
      `TestPrePushReusesNodeModules`.
- [x] A commit pushed as a branch and as an annotated tag is checked once (minor, 85). Test:
      `TestPrePushChecksEachTipOnce`.
- [x] Only the tip of each pushed ref is checked, not every commit in the range: pinned by a test, and said so in the
      ADR amendment and the docs (minor, 80).
- [x] The hook tests pass with a temp directory behind a symlink, macOS's default (minor, 85): fixed by the move to the
      cache directory, which every pre-push test now reaches through a symlink.
- [x] Tests for hook behaviours whose removal no test noticed (minor, 75): each freshness condition, the `GIT_*`
      variables, a `git grep` error, each signal's trap. Each was checked by breaking the hook.
- [x] `docker-test.sh` leaves no container or volume of its `docker create` behind (minor, 70 and 60; older than this
      PR). Test: `dockertest_test.go`, which also covers the refusal check's exit code 0 and its cleanup.
- [x] Docs: ADR-0023 amendment, README, handoff; `make docker-test`; PR description.

Second review slices (2026-12-22: `/code-review`, `/security-review` and fresh `bug-reviewer` passes over the review
slices' commits; one finding per commit, its test first; numbers in brackets are the confidence):

- [x] `make hooks-bash32` builds its test binary for the container (Linux, Docker's architecture), not for the host: on
      macOS `make docker-test` couldn't start (major, 80). Test: `makefile_test.go`, a stub `go` records its target.
- [x] Pre-push reads the pushed object by its place from the end of the line: a source with spaces
      (`HEAD^{/b 0 c}`) shifted the fields, so a commit was pushed unchecked or a good push was refused (minor, 80).
      Test: `prepush_test.go`, both kinds.
- [x] A killed hook's directory that has no worktree entry is removed by the next push too (minor, 50). Test: such a
      directory, next to one of a running process, which stays.
- [x] A relative `XDG_CACHE_HOME` is ignored, as the XDG specification says: the worktree was made in the checkout
      (minor, 55). Test: `prepush_test.go`.
- [x] A second Ctrl-C doesn't stop `docker-test.sh`'s cleanup (minor, 55). Test: `dockertest_test.go`, a slow `docker rm`.
- [x] The hook tests pass when SIGHUP is ignored on entry (`nohup git push`) (minor, 85). Test: a case that ignores it.
- [x] A test notices when the reused `node_modules` look stale to make (minor, 75). Checked by breaking the hook.
- [x] A test notices when `docker-test.sh` leaves its main container behind (minor, 70). Checked by breaking the script.
- [x] From the second `bug-reviewer` pass: a second Ctrl-C doesn't reach the cleanup's `docker rm`, whose client handles
      signals even when they are ignored (minor, 75). Test: `dockertest_test.go`, an rm that does the same.
- [x] A test notices when `docker rm` without `-v` leaves a volume before the final cleanup (minor, 80). Checked by
      breaking the script.
- [x] The gate's worktree is complete when the checkout is sparse (minor, 55). Test: `prepush_test.go`.
- [x] Docs: ADR-0023 amendment, handoff; `make docker-test`; PR description.

Handoff (2026-12-22):

- **Done:** every slice above, each seen to fail first. Findings fixed: A14b the pre-push hook checks the working
  tree (major, 70), A14b the pre-commit file list without `-z` (minor, 85), A14b a staged type change skips
  pre-commit (minor, 75), A14b `docker-test.sh` hangs on its regression (minor, 70), W3b fixed e2e ports (minor, 30).
  Question 48: W3b the e2e servers inherit `CASSETTA_*` (40) and A14a's push half (30) were reproduced by failing tests
  and fixed; A14a's commit half (pre-commit runs no cfcheck) stays deferred, an R1 issue. Found on the way and fixed
  test-first: an edit to the hook during a push broke that push (bash reads a script as it runs it), and the first
  `CASSETTA_*` fix broke `make docker-test`'s smoke (fixed before the PR). Every push since the hook change ran
  `make check` in a clean worktree: the first with `npm ci`, the rest with copied `node_modules`.
- **Review (second session):** `/code-review` over the PR (9 findings), `/security-review` (1, medium) and one fresh
  `bug-reviewer` pass (14; complete manifest, ADRs 0015, 0020, 0021, 0023, 0024 and 0026 read in full). Many
  overlap; every one with confidence ≥ 50 is fixed test-first in the review slices above, one commit each. The one
  below 50 was a README row (corrected with the docs). No finding was dropped as a false positive.
- **Review of those fixes (third session, `1c4fec6..bca0eab`):** `/code-review` (4 findings), `/security-review` on the
  worktree's location and the cleanup (none of high or medium severity) and two fresh `bug-reviewer` passes (complete
  manifests, the same six ADRs read in full). Pass 1: 1 major, 8 minor. Pass 2, which also covered the fixes of pass 1:
  no critical or major finding, 5 minor, so the review ends there (ADR-0023). Every one with confidence ≥ 50 is fixed in
  the second review slices above. No reviewer has seen the last three of those.
- **Not fixed, with the reason:** BSD `tr` refuses invalid UTF-8 in a UTF-8 locale, so pre-commit on macOS may call a
  Latin-1 file binary (45, not reproducible here; it refuses, never passes; `LC_ALL=C` before `tr` would avoid it). A
  push in a container with its own process ids that shares the checkout and the cache looks dead to a push on the host,
  which removes its worktree (30-35; no such setup here, and it blocks a push, never passes one). Ctrl-C while
  `docker create` is in flight may leave that container (30, not reproduced). From `/security-review`, not
  vulnerabilities: the sweep removes a worktree of the developer's own named like the hook's
  (`cassetta/pre-push.<dead process id>.<x>`), and a worktree path with a newline can name such a directory.
- **Left as it is:** `kill <pid>` of the hook alone (not Ctrl-C, not SIGKILL) is acted on when `make check` ends, since
  bash waits for its command first; the worktree is then removed. A pushed tag of a tree or a blob is refused.
- **Bash 3.2:** the hooks and scripts run on it (owner decision, 2026-12-22); `make hooks-bash32` checks it.
- **PR:** [#16](https://github.com/tilnp/cassetta/pull/16), 42 commits with this one, under the 80 limit.
- **Next:** the owner's review of this PR; then PR 3, `fix/job-finalization`, from `main`.
- **Open questions:** none.

#### 3. `fix/job-finalization` (Sonnet; `/security-review`: import) — done, [PR #17](https://github.com/tilnp/cassetta/pull/17)

Findings, with one root cause: the 30 s deadline for storing a job's outcome (`finishTimeout`) starts before the
follow-up work (`ANALYZE`, clearing the staging, LB's listen-count request), which can use it up.

- A9 a successful full sync stays `running`, major, 92 (`internal/services/lbsync/job.go:96`, `:116`, `:125`). Found
  in the plan check: `ClearStaging` after a failed full or range sync shares the deadline too, so a slow one leaves the
  failed run `running`.
- A8 an import whose `ANALYZE` uses up the deadline stays `running`, minor, 60
  (`internal/services/importexport/job.go:71`).

Owner, 2026-12-22:

- Only the outcome's write outlives a shutdown. The follow-up work runs on the job's context with its own deadline, so a
  shutdown cancels it at once and the outcome is stored within `docker stop`'s default 10 s.
- The two deferred A8 findings on these lines (a panic after the import, 10; stale statistics after a kill, 25) don't
  join this PR (question 48): they stay R1 issues.

Slices:

- [x] Plan check against ADR-0003, -0013, -0017, -0018 and -0023.
- [x] Sync: the outcome is stored, with its counts, when a follow-up step outlasts the deadline: the listen-count
      request (failing late: ok and unreconciled; answering late: reconciled), `AfterBulkWrite` (full and incremental)
      and `ClearStaging` (the run fails with its own class) (`internal/services/lbsync/reconcile_test.go`,
      `failures_test.go`; a shorter deadline through an unexported field). A shutdown during `AfterBulkWrite` or
      `ClearStaging` cancels it at once and the outcome is still stored, `ok` or `failed` with its own class; the
      startup cleanup removes the staging left behind. Fails today: the run stays `running`, a shutdown waits 30 s.
      Done: green; ADR-0017 amended. On real SQLite (1M rows, a throwaway test) a canceled `ANALYZE` or `DELETE`
      returned in under 1 ms and the next write went through.
- [x] Import: the same for `ANALYZE`, with a shutdown case (`internal/services/importexport/job_test.go`). Fails today.
      Done: green; ADR-0018 amended.
- [x] Pattern search: every other deadline that covers a follow-up step and a final write (warm-ups, the startup
      cleanup and rebuild), and a checklist item for the pattern (CLAUDE.md, the `bug-reviewer` agent). Done: no other
      instance among the `WithTimeout`s of `internal/` and `cmd/`. Both warm-ups run after the outcome on a deadline of
      their own, the startup cleanups and the timezone rebuild have none (no write follows the rebuild's `ANALYZE`),
      `services/auth` has one per write.
- [x] Docs: when a re-review is needed (owner's rule, 2026-12-22): CLAUDE.md's review procedure, an ADR-0023
      amendment, the rules for every fix PR above.

Docs: short amendments to ADR-0017 and ADR-0018 (a shutdown skips the follow-up work), with their slices.

Handoff (2026-12-22):

- **Done:** every slice above, each test seen to fail first. Findings fixed: A9 a successful full sync stays `running`
  (major, 92), with the `ClearStaging` case found in the plan check, and A8 an import whose `ANALYZE` uses up the
  deadline (minor, 60). `make docker-test` passes.
- **Review (one area: job finalization in `services/lbsync` and `services/importexport`, one pass):** `/code-review`
  (1 finding: the stale statistics below, an accepted limit; the ADR wording on it corrected), `/security-review` (none)
  and one fresh `bug-reviewer` (complete manifest, ADRs 0003, 0013, 0017, 0018, 0020, 0023 and 0025 read in full): no
  critical or major finding, 2 minor below confidence 50. No code was fixed after it, so no further pass.
- **Not fixed:** a shutdown during a full sync's listen-count request logs "the sync is unreconciled" as a warning, not
  at info like the other follow-up steps (`internal/services/lbsync/reconcile.go:41`, `:47`; minor, 45; older than this
  PR, the outcome is right). The other one (30), two `Close` comments this PR made wrong, was corrected with the docs.
- **Behaviour to know about:** a full sync stays `running` and holds the job lock while it asks LB for its count, about
  5.5 minutes if LB hangs on every try (ADR-0017's retries, as before); it then ends as ok. A shutdown now cancels
  `ANALYZE`, so statistics can stay old until the next one (accepted, ADR-0017; the deferred A8 finding above has the
  wider trigger). An interrupted full or range sync leaves its staging to the next start's cleanup.
- **PR:** [#17](https://github.com/tilnp/cassetta/pull/17), 10 commits with this one, under the 80 limit.
- **Next:** the owner's review of this PR; then PR 4, `fix/import-hardening`, from `main`.
- **Open questions:** none.

#### 4. `fix/import-hardening` (Opus; `/security-review`: import) — done, [PR #18](https://github.com/tilnp/cassetta/pull/18)

Opus because of the design: bounded memory and a recount whose cost doesn't grow with the stored listens, without
counter columns (ADR-0013), and the one new limit (question 45: 10,240 bytes per listen).

Findings:

- A5 one listen line costs O(n × m) in the never-split suggestions, major, 80
  (`internal/domain/credits/credit.go:31`, `:36`; `split.go:81`).
- A7 the display-name recount loads every spelling, so import memory isn't bounded, major, 70
  (`internal/services/ingest/names.go:36`; `internal/persistence/sqlite/names.go:12`; `queries/names.sql`;
  `queries/listens.sql:48`).
- A7 every batch with a non-winning spelling recounts all the entity's listens, minor, 50
  (`internal/services/ingest/names.go:31`, `:86`; `compilation.go:17`).
- A7 re-resolving compares credit lists in O(n²) without checking for cancellation, minor, 20, owner-placed
  (`internal/services/ingest/ingest.go:337`).
- A8 an upload cut off after 0 to 3 bytes is answered as "not a zip", minor, 60
  (`internal/services/importexport/upload.go:30`).

Slices (rewritten in the plan check of 2026-12-22; each one: failing test, fix, whole suite and `make check`, commit):

- [x] 1. Plan check against ADR-0003, -0006, -0008, -0010, -0013, -0017, -0018, -0025 and -0028 and docs/schema.md; the
      owner's export measured again (below).
- [x] 2a. The 10,240-byte listen limit (question 45), import and sync. `listen.DecodeLB`, the one decoder of both,
      refuses a listen whose submitted `track_metadata` is over it: the compact JSON of `artist_name`, `track_name`,
      `release_name` and `additional_info`, strings in minimal escaping (an export's raw `é` and an API's `\u00e9`
      measure the same). It counts as `malformed`. Test: 10,240 bytes passes and 10,241 is refused, in
      `internal/domain/listen/lbjson_test.go`, an import (`importexport/job_test.go`) and an incremental and a full
      sync (`lbsync`); a 100 KB `mbid_mapping` passes. Fails today: no limit.
- [x] 2b. Skipped listens are logged: one line per sync page and per import, with the counts (malformed, of them over the
      limit), without content. Test: the line, and no submitted value in it; an import of 1,000 writes one. Fails
      today: no line. PR 8 (A10) reuses it.
- [x] 3. The 4 GiB total cap (ADR-0018) is enforced while reading (`internal/lbexport/bounded.go`): pinned at the service
      (`importexport/job_test.go`). Exactly the total imports; one byte more, over several entries, fails as `too_large`
      with no listen stored; the default is 4 GiB. Passes on main, as expected. Headers that claim less are refused as
      `invalid_archive` (`TestBoundedReaderCatchesALyingHeader`, which was there).
- [x] 4. A5, slow listen line and cancellation. The finding's O(n × m) was fixed by `9d5b9f7` (PR 1), which reads LB's names
      once per credit, and is pinned there with 20,000 parts and 9,000 names (`TestCreditManyPartsBoundedWork`): A5 is
      closed. New, major: a walk checked for a cancellation only every 256 lines, so an import of 200 lines of 1 MiB
      with dense mappings ran on for 105 s after a shutdown (under -race), past Docker's 10 s of grace. It checks every
      256 KiB read too. Tests: `TestWalkStopsAmongLongLinesWhenCanceled` (failed before),
      `TestAShutdownEndsAnImportOfDenseLines` (the ingest pass, a pin).
- [x] 5a to 5c. The display-name winner picked in SQL (`GROUP BY` the spelling, `LIMIT 1`, ties as before) for tracks, releases
      and credited names: one method, `WinningSpelling`. SQLite's temp storage was checked first (below); a test pins it
      (`TestSortsSpillToDisk`). Tests: the ties (`TestWinningSpelling`) and flat memory
      (`TestRecountingANameUsesFlatMemory`): the peak live heap (`runtime.GC`, then
      `ReadMemStats`, in a loop) with eight times the spellings, of about 9 KiB each, is less than 3 MiB higher. Measured with
      400 and 3,200: 4.5 and 31 MiB before, 1 MiB for both after.
- [x] 5d. The same for album artists (`WinningAlbumArtist`), through an SQL function that is a thin wrapper around the Go
      credit split, no second implementation of the rules (owner, 2026-12-22): it runs once per distinct string. Tests: it
      equals the Go split on every artist string of `resolve.golden`, with the default rules, an override and no rules,
      and gives the table's own album artists (`TestAlbumArtistFunctionIsTheGoSplit`); flat memory as above.
- [x] 5e. A release's compilation flag reads its listens' inputs one at a time (`EachReleaseInput`) and stops at the first
      that makes it one. Tests: `TestEachReleaseInput`; flat memory (`TestRecomputingACompilationUsesFlatMemory`: 1.7 and
      7.6 MiB with 100 and 800 inputs before).
- [x] 6a. Migration 00004, `stale_entities`: the queue of the derived values to recount (artist name, track title, release
      title, compilation flag), and its store methods (`TestStaleQueue`).
- [x] 6b. `ingest.Service.Recount` drains it: names and compilation flags, in transactions of at most 100 values or about 200 ms,
      so that other writers get in between. Tests (`recount_test.go`): canceled halfway, the rest stays queued; the
      generation moves only when something changed; a value that can't be recounted holds up no other.
- [x] 6c. The import job calls it before storing the outcome, also when it failed after a batch. Tests (`recount_test.go`): the
      names are right when the outcome is stored; a shutdown cancels it at once and the import ends as ok, the rest still
      queued; a panic in it is an error.
- [x] 6d. The sync job calls it, in every mode, also after a failed run that stored pages (`lbsync/recount_test.go`).
- [x] 6e. A start drains what a crash or shutdown left, under the job lock, in the background and without holding readiness
      (`RecountAtStartup`; `ingest/recount_test.go`, `cmd/cassetta/recount_test.go`).
- [x] 6f. Batches queue instead of recounting (A7, two spellings), and so do removals. Tests: 20 batches of one artist, track
      and release recount none of them, the job's end each once (`TestBatchesQueueInsteadOfRecounting`; 21 times each
      before); the property test drains once at the end, and the rebuilt catalog after every batch.
- [x] 7. Re-resolving compares credit lists through a set (A7). The listen limit doesn't bound a credit: LB's own list isn't part
      of it. Test: two credits of 100,000 names (`TestMovedBetweenHugeCredits`, 15 s before, 50 ms now), so a
      cancellation isn't held up either.
- [x] 8. An upload cut off within its magic bytes (A8) is an aborted request at info level (ADR-0025), no 400 `zip`; a
      complete body of 0 to 3 bytes stays that 400. Tests, on a real connection too: `TestAnUploadCutOffInItsMagicBytes`,
      `TestReceiveTellsACutBodyFromAShortOne`. A half-closed client is an aborted request as well, before and after
      the magic bytes: `net/http` gets the same end of file for it as for a hang-up, so the finding's 400 `read` isn't
      possible there.
- [x] 9a. Found by slice 9's bench, part of A7: the queries for a name (credited name, album artist) read every listen of the
      account for each entity while the database has no planner statistics, so during its whole first import.
      `CROSS JOIN` fixes the order. Test: the query plans (`TestNameQueriesLeadWithTheEntity`). 100,000 listens, 30 %
      of them in a second spelling: over 60 s before, 7.4 s now.
- [x] 9b. New, major, found the same way: an album artist's name was recounted by reading every release, since
      `releases.artist_id` had no index, so an export with many album artists, each spelled two ways, took quadratic
      time: 9 s for 16,000 of them (an 8 MB export), hours within the limits. Migration 00005 indexes the columns that
      name an artist, also in `tracks` and `credits`, which the deletion of an unused artist scanned. Tests:
      `TestNameQueriesLeadWithTheEntity`, `TestUnusedArtistsAreFoundByIndex`.
- [x] 9. `make bench`: 30 % second spellings (`synth.Config.Variants`), the recount part of the ingest rate: 12,453
      listens/s (floor 10,000). The worst case, `TestBenchWorstCaseImport`: 4 GiB, 416,512 spellings of one track of
      10,240 bytes each, imported in 5 min 17 s with a peak Go heap of 20 MiB (bound 64; also 20 with 64 and 512 MiB)
      and 85 MiB for the process; one byte over 4 GiB refused after 18 s, nothing stored. **This is the full pass that
      proves A7** (2026-12-22). It needs 12 GiB of free disk space (9 used), else it is skipped with a message; it never
      runs in `make check` or the pre-push hook (`TestCheckRunsNoBench`).
- [x] 10. Pattern search: other per-batch work that grows with the stored listens, other lists of every row. Found and fixed: 9a
      and 9b. Measured and kept: a sync batch that re-maps 1,000 listens cleans up and refreshes the MBIDs of what it
      touched in 0.7 s with 100,000 listens stored and 0.9 s with 400,000; only LB can cause it, at most a page a
      second. The multi-row queries either page (`check`, staging, the queue) or read one entity's or the admin's own
      rows.
- [x] 11. Same-line deferred finding: a shutdown doesn't end an upload being received (`importexport/upload.go:55`, 25).
      Reproduced: serve waited 8 s, cut the connection without an answer and exited 1. Owner, 2026-12-22: an immediate
      503, as for the lock wait, and a clean exit (ADR-0018 amendment). Tests: `TestServeAnswersAnUploadAtShutdown`
      (stalled and trickling, failed before), `TestCloseEndsAnUpload`, `TestInterruptAnUpload`.
- [x] 12. Docs closing: ADR digest (0010, 0013, 0017, 0018, 0028), `docs/architecture.md`, `docs/schema.md`, README. The image
      sets `SQLITE_TMPDIR=/data`, checked by `make docker-test`; not `/data/tmp`, which exists only after the first
      upload.

**Measured (2026-12-22), the owner's real export:** 50,000 listens, 0 undecodable, the largest submitted part 1,846 bytes, 0
over the 10,240-byte limit.

**Checked (2026-12-22), SQLite's temp storage** (slice 5a): the driver is built with `SQLITE_TEMP_STORE=1`, `temp_store` is 0 on
our connections, so sorts go to a temp file. A `GROUP BY` over 100,000 spellings of 9.9 KB wrote a 945 MiB file while the
process's peak memory stayed at 32 MiB. The file goes to `SQLITE_TMPDIR` when set, else `/var/tmp`.

Owner, 2026-12-22:

- **The recount moves out of the batch.** SQLite can't count a spelling without reading its rows, so a batch only queues the
  entities it made stale (`stale_entities`, a work queue and not a counter, ADR-0013), in its own transaction, and
  the job recounts each once at its end. The recount runs on the job's context (a shutdown cancels it; leftovers
  drain at the next start, under the job lock like any other job), before the outcome's write, which keeps its own
  deadline (PR 3). Names and compilation flags can be out of date while a job runs.
- **An over-limit listen counts as `malformed`** (A10's mechanism), so more than 1,000 of them fail an import.
- The two deferred A8 findings on `job.go` stay R1 issues, as in PR 3.

Docs: ADR-0006, -0010, -0013, -0017, -0018 (the limit, citing LB's docs) and -0028, docs/schema.md, the spec (what `malformed`
covers), README, and CLAUDE.md's digest and `make bench` line. Estimate: 26 to 37 commits.

Review (2026-12-22):

- **Areas and passes:** `/code-review` (high) and `/security-review` on the branch diff; one fresh `bug-reviewer` for ingest
  and names (`services/ingest`, `persistence`, migrations 00004 and 00005; ADRs 0003, 0007 to 0010, 0012, 0013, 0028) and one
  for import, sync and startup (`importexport`, `lbexport`, `domain/listen`, `lbclient`, `lbsync`, `main.go`; ADRs 0006,
  0017, 0018, 0020, 0021, 0023, 0025); then one fresh re-review of the fixes, since `/code-review` rated the first
  finding important. Every manifest is complete. `/security-review`: no finding.
- **Fixed**, each with a test that failed first:
  - A value SQLite can't recount because of a full disk rolls the whole transaction back; the values after it were then
    stored outside it or not recounted (97, found by both; `TestRecountGoesPastARolledBackTransaction`).
  - A batch's caches held an entry per credited artist: 264 MiB for 800 crafted listens (minor, 75;
    `TestABatchOfManyArtistsUsesFlatMemory`). They are emptied at 20,000 entries: 11 MiB.
  - A refused upload was answered only once its body ended or its read deadline passed (minor, 80;
    `TestARefusedUploadIsAnsweredAtOnce`), and so was the 503 of a shutdown just before the first read (minor, 65;
    `TestAShutdownBeforeTheFirstRead`).
  - From the re-review: after such an answer the connection stayed open up to 60 s and held a shutdown up, also after a
    413 for a JSON body (minor, 85; the same tests now wait for the hang-up).
  - From the re-review: removing vanished listens had the caches' problem, 101 MiB for 800 crafted listens (minor, 60;
    `TestRemovingManyArtistsUsesFlatMemory`).
  The re-review found only minor ones, so no further pass (ADR-0023).
- **Dropped:** a number or `null` spelled differently by LB and an export could change the size verdict (20): nothing shows that
  LB spells them differently.
- **Not fixed, older than this PR:** a stalled JSON body holds a shutdown up for 8 s (60, in the table above; PR 5).

Handoff (2026-12-22):

- **Done:** every slice above. A5, the three A7 findings and A8's short upload are closed, and so are A8's upload at a
  shutdown (deferred before) and half of the deferred A3 finding on refused uploads.
- **Checked with the owner's export:** 50,000 listens read, 0 malformed, a second import inserts 0, `cassetta check` is clean and
  the queue empty; every artist, track and release name equals main's. An import killed at 21,000 listens left 57 values
  queued; the restart recounted them, and importing again gave the same names.
- **`make bench`, all of it, passes** (some of it while tests ran): 12,052 listens/s ingested, 11,640 with the bounded caches
  (floor 10,000); the import of 1M listens peaks at 6 MiB of Go heap; every stats query is within its budget with
  migration 00005; the 4 GiB import again: 5 min 42 s, 24 MiB of Go heap, and **a peak RSS of 94 MiB** for
  the whole process (`VmHWM`; 35 MiB before the import; 85 MiB in the first run). It may grow by 256 MiB at most
  (`maxImportRSS`). `make docker-test` passes.
- **Behaviour to know about:** an import stays `running` while its names are recounted, about 5 s for 1M listens. Over 1,000
  listens over the limit fail an import. One crafted batch can still hold the writer for over ten seconds, and
  other writes, such as a sign-in, wait for it (deferred to R1, in the findings table).
- **PR:** [#18](https://github.com/tilnp/cassetta/pull/18), 30 commits, under the 80 limit.
- **Next:** the owner's review of this PR; then PR 5, `fix/http-core`, from `main`.
- **Open questions:** none. The stalled JSON body at a shutdown goes into PR 5 (owner, 2026-12-22).

#### 5. `fix/http-core` (Sonnet; `/security-review`: HTTP)

Findings:

- A2 `CONNECT host:443` gets the ServeMux's text/plain 404 and `GET *` its empty 400, minor, 90
  (`internal/api/router.go:17`).
- A2 a huge invalid `timeframes` array costs O(n²) and a 400 of tens of MB, minor, 75
  (`internal/api/validate.go:143`).
- A2 an unclean path with a path parameter (`//api/syncs/5`) gets a 400 instead of the redirect, minor, 70
  (`internal/api/validate.go:64`).
- A2 the request method is logged as sent, minor, 50 (`internal/api/accesslog.go:56`; `problem.go:114`, `:122`,
  `:134`; `recover.go:28`).
- A3 `GET /api/settings` reads the settings before the rebuild status, minor, 55 (`internal/api/settings.go:24`).
- A3 a leap second gets a 400 that names no field, minor, 50 (`internal/api/syncs.go:26`; `binding.go:57`).
- A3 the spec says the guest heatmap is off on a new installation, minor, 45, owner-accepted
  (`docs/api/openapi.yaml:684`; the `AuthorizeHeatmap` comment in `internal/services/period/period.go`).
- A3 a JSON body that stalls holds a shutdown up for 8 s, and `serve` exits 1, minor, 60 (`StrictJSON` in
  `internal/api`; found in PR 4's review).

Owner, 2026-12-22: the stalled JSON body is handled like an upload (ADR-0018, "an upload at shutdown"): it stops at once
when the server is told to stop, with a 503, and the exit is clean.

Owner, 2026-12-22 and 2026-12-23:

- An answer closes the connection whenever its request's body wasn't read to its end, not only for an upload.
- A 400 lists at most 100 failures; the rest is left out without a note.
- `OPTIONS *` keeps its empty 200; `GET *` is a 400 (RFC 9112, section 3.2.4).
- Two findings of the reviews, older than this PR, are fixed here too: a client that never reads its answers, and a sign-in
  queued at a shutdown.

Slices (each test failed first; docs/TODO.md was edited only in the closing commit, since `fix/web-session` ran in parallel):

- [x] 1. Plan check against ADR-0004, -0014, -0020 and -0025; amendments to ADR-0020 and -0025.
- [x] 2. An unread body never delays the answer, on any route (`TestARefusedBodyIsAnsweredAtOnce`,
      `TestABodyThatWasReadKeepsTheConnection`).
- [x] 3. A JSON body still being received at a shutdown gets an immediate 503 and `serve` exits 0; 8.3 s and exit 1 before
      (`TestServeAnswersAJSONBodyAtShutdown`, `TestStrictJSONAtAShutdown`).
- [x] 4. `CONNECT` and `GET *` get problem+json (404, 400) (`TestRequestTargetsOutsideTheRoutes`).
- [x] 5. `OPTIONS *` passes through the handler: headers, request id, log line (the same test; deferred before).
- [x] 6. A 400 of bounded size, in linear time: over 30 s before, 1.1 s for the whole test now; `maxItems: 100` in the spec.
- [x] 7. `//api/syncs/5` and `//api/imports/5` get the redirect (`TestUncleanPathsWithAParameter`).
- [x] 8. A method that isn't standard is logged as `other` (`TestLogsNameOnlyKnownMethods`).
- [x] 9. A failed response write is logged as aborted (`TestFailedWriteOfAStartedResponseIsNotA500`; deferred before).
- [x] 10. Settings: the rebuild status is read before the settings (`TestSettingsWhileARebuildEnds`).
- [x] 11. A leap second names `/from` or `/to` (`TestALeapSecondNamesItsField`).
- [x] 12. The spec says the guest heatmap is on by default.
- [x] 13. Pattern search: a page or file whose write fails is logged as aborted too (`TestFailedWriteOfAFileIsAborted`).
- [x] 14. From the review: a client that asked for the close itself still gets its refusal, complete at once; a reset before
      (`TestARefusedBodyOfAClosingClientIsReadOn`, `TestARefusalIsCompleteWhileTheServerReadsOn`,
      `TestAnAnswerWithoutALengthDoesntWaitForTheBody`). It closes the rest of the deferred A3 finding on uploads.
- [x] 15. From the review: the time to answer starts after the body (`TestASlowBodyLeavesTimeForTheAnswer`).
- [x] 16. From the review: writes still stuck 6 s into a shutdown are cut off; 8 s and exit 1 before
      (`TestRunCutsOffAStuckWrite`, `TestServeStopsForAClientThatNeverReads`).
- [x] 17. From the review: a sign-in queued for a verification slot gets its 503 at once at a shutdown, ADR-0015 amendment
      (`TestALoginWaitingForASlotAtAShutdownIsRefused`).
- [x] 18. From the re-review: the body of a request for a page is ignored, as for an API operation that takes none
      (`TestARefusedBodyIsAnsweredAtOnce`).

Docs: ADR-0015, -0020 and -0025, CLAUDE.md's digest, `docs/architecture.md`, `docs/api/openapi.yaml`.

Review (2026-12-23):

- **Areas and passes:** one fresh `bug-reviewer` for routing, validation, errors and logs (ADRs 0004, 0014, 0015, 0020, 0023,
  0025) and one for bodies and the shutdown (ADRs 0015, 0018, 0020, 0021, 0023, 0025); `/code-review` (high) and
  `/security-review` on the branch diff; one fresh re-review of `services/auth` and the shutdown (ADRs 0015, 0018, 0020, 0021,
  0025), since slice 17 touches the security area. Every manifest is complete. `/security-review`: no finding.
- **Findings:** 14, all minor except two that `/code-review` rated important, both in slice 14 before it was committed.
- **Fixed**, each with a test that failed first: slices 13 to 18; `/code-review`'s two and one of the re-review are part of
  slice 14. No re-review after those: the re-review ran on the first two, and the rest are minor (ADR-0023).
- **Not fixed:** the sign-out that waits for the writer (65), a reset with `Expect: 100-continue` (50), queued statistics (30),
  two overlapping timezone changes (30), and the unchecked `schema.d.ts` (95): the findings table has all five.

Handoff (2026-12-23):

- **Done:** every slice above; the eight planned findings are closed, and three deferred ones.
- **Behaviour to know about:** a request still being answered 6 s into a shutdown loses its answer (8 s before).
- **PR:** [#19](https://github.com/tilnp/cassetta/pull/19), 19 commits, under the 80 limit. `make check` and `make docker-test` pass.
- **Next:** the owner's review of this PR; then PR 6, `fix/startup-config`, from `main`.
- **Open questions:** none. The owner decided both on 2026-12-23: the sign-out that waits for the writer is fixed in PR 6,
  and the `schema.d.ts` check joins PR 7.

#### 6. `fix/startup-config` (Sonnet; `/security-review`: auth, trusted proxies) — done, [PR #20](https://github.com/tilnp/cassetta/pull/20)

Findings:

- A1 `serve` on a database with a newer schema, minor, 40, owner-decided (ADR-0029) (`cmd/cassetta/main.go:218`).
- A1 IPv4-mapped trusted proxies never match, minor, 45, owner-accepted (`internal/config/config.go:209`).
- A3 a sign-out, and a sign-in's session writes, wait for the database writer without a limit, minor, 65
  (`internal/services/auth/auth.go`, `login.go`).
- The docs item `docs/deploy.md`, upgrading (ADR-0029).

Owner, 2026-12-23:

- The sign-out's and the sign-in's wait for the writer: a 503 after 30 s, and at once at a shutdown. Import batches hold
  the writer for 13 to 17 s (measured), so 10 s would fail normal sign-ins during an import; 30 s stays under the 60 s
  write deadline, after which the answer is lost anyway. The 10 s wait for a verification slot stays (another resource).
- The saves of the sync schedule and the guest access wait the same way: the same two limits, in this PR if a failing
  test reproduces it. First-run setup keeps its wait: without an account no long job holds the writer.
- One mechanism: PR 5's bounded wait for a slot is generalized and reused, not copied.
- A deferred finding on the same lines joins only if a failing test reproduces it (question 48's rule): A1 SIGTERM during
  startup (40).

Slices (each test fails first, unless it says otherwise):

- [x] 1. Plan check against ADR-0015, -0021, -0024, -0025 and -0029. ADR-0024 doesn't list the trusted proxies' rules: no
      change there.
- [x] 2. A newer schema: `serve` exits 1 before any write; its one error line names both versions and no path; every
      table is unchanged (`TestServeRefusesANewerSchema`, `TestMigrateRefusesANewerDatabase`).
- [x] 3. The same version and an older one still start, the older one migrated
      (`TestServeStartsOnTheSameAndAnOlderSchema`). Passes before too.
- [x] 4. Reproduced: SIGTERM during startup exits 0 (`TestServeStoppedDuringStartupExitsZero`).
- [x] 5. Trusted proxies: an IPv4-mapped prefix (`::ffff:10.0.0.0/104`) is refused at startup with a message to write
      the IPv4 form (`TestIPv4MappedTrustedProxiesAreRefused`).
- [x] 6. A sign-out whose cookie names no session never waits for the writer
      (`TestLogoutOfAnUnknownTokenDoesntWaitForTheWriter`).
- [x] 7. The bounded wait for a verification slot becomes a shared helper, `internal/services/boundwait`, without a change
      in behaviour (its own tests; the sign-in's pass unchanged).
- [x] 8. A sign-out's wait for the writer is bounded, 503 in the spec (`TestLogoutWaitingForTheWriter`,
      `TestServerStopsWhileASignOutWaits`).
- [x] 9. A sign-in's session writes share one such wait (`TestALoginWaitingForTheWriter`).
- [x] 10. Reproduced: the saves of the schedule and the guest access (`TestSavesWaitingForTheWriter`).
- [x] 11. `docs/deploy.md` with an upgrading section: stop, copy the database (with `cassetta.db-wal` if it is there),
      upgrade; going back means the old image with that copy (ADR-0029). R1 writes the rest. Done when README links to it
      and every command has been run once on a throwaway volume.
- [x] 12. From the review: the guide compares the copy with the database, and going back moves the newer database aside
      instead of deleting it (a copy cut off by a full disk, reproduced on a throwaway volume).
- [x] 13. From the review: the sign-in form's 503 says that Cassetta is busy; it blamed too many sign-ins
      (`LoginPage.test.tsx`).
- [x] 14. From the review: a request's write that has the writer runs to its end, so a 503 means that nothing was stored,
      and a sign-in's session writes are one transaction (`TestAWriteThatHasTheWriterIsFinished`,
      `TestAFailedLoginKeepsThePreviousSession`, `TestStartSessionReplacesThePreviousOne`).
- [x] 15. From the review: a sign-out with an expired session never waits for the writer
      (`TestLogoutOfAnExpiredSessionDoesntWaitForTheWriter`).
- [x] 16. From the re-review: the limits also bound the wait for SQLite's write lock while another process holds it; it took
      the 5 s of `busy_timeout` (`TestAWriteWaitsForAnotherProcessOnlyAsLongAsItsContext`).
- [x] 17. From the re-review: a write that fails for its own reason after its wait has ended is reported as that failure, not
      as a wait that took too long or a client's hang-up (`TestDo`).
- [x] 18. From the second re-review: `TestAWriteThatHasTheWriterIsFinished` no longer depends on timing (3 of 480 runs failed
      on a loaded machine): the write itself says when it runs.
- [x] 19. From the second re-review: a write lock that another process holds for the 5 s of `busy_timeout` gives the generic
      503, not a 500 (`TestAWriteWaitsForAnotherProcessOnlyAsLongAsItsContext`).
- [x] 20. From the owner's review (2026-12-23): a sign-in whose cleanup of the expired sessions fails still succeeds, with a
      warning; slice 14 had put the cleanup into the sign-in's transaction. One whose previous session can't be deleted is
      still refused (`TestAFailedCleanupOfExpiredSessionsStillSignsIn`, `TestAFailedLoginKeepsThePreviousSession`,
      `TestLoginBoundsTheCleanup`).

Docs: ADR-0015 (amendment), ADR-0029, the ADR index, CLAUDE.md's digest, `docs/architecture.md`, `docs/deploy.md`, README,
`.env.example`.

Review (2026-12-23):

- **Areas and passes:** one fresh `bug-reviewer` for startup, configuration, migrations and the guide (ADRs 0003, 0015, 0021,
  0023, 0024, 0029) and one for `services/auth`, `boundwait`, the settings saves and the session API (ADRs 0004, 0015, 0020,
  0023, 0025); `/code-review` (high) and `/security-review` on the branch diff at slice 15; two fresh re-reviews of the
  sign-in, the sign-out and the writer (ADRs 0003, 0013, 0015, 0020, 0023, 0025), after slices 12–15 and after 16–17. Every
  manifest is complete. `/security-review`: no finding.
- **Findings:** 12, two of them found by both `/code-review` and a `bug-reviewer`. `/code-review` rated those two important
  (slice 14); the first re-review rated one major: a new test of slice 14 that always failed, which also blocked the push.
  The rest are minor.
- **Fixed**, all 12: slices 12 to 19, that test in a commit of its own, and two texts (the README said "address" for a CIDR;
  the guide now says that going back brings old sessions back). Each code fix has a test that failed first. No re-review
  after slices 18 and 19: both are minor and neither is in `services/auth` or `boundwait`.
- **After the owner's review:** a third fresh re-review, of slice 20 (ADRs 0015, 0020, 0023, 0025), manifest complete: no code
  defect, one minor finding (two texts still said that the cleanup waits 30 s), fixed.
- **Dropped or not fixed:** none.

Handoff (2026-12-23):

- **Done:** every slice above; the three planned findings are closed, and the deferred SIGTERM one. `docs/deploy.md` was walked
  through with real images: upgrade, a refused start, going back, a full disk and a missing copy.
- **Behaviour to know about:**
  - a login whose password is still being verified at a shutdown has 1 s for its session writes, so it still gets its answer;
    a request that already waits for the writer gets the 503 at once;
  - a sign-in whose previous session can't be deleted is refused (it only logged a warning before); a failed cleanup of the
    expired sessions still only logs one;
  - a write lock held by another process gives the 503 after SQLite's own 5 s, not after 30 s.
- **PR:** [#20](https://github.com/tilnp/cassetta/pull/20), 24 commits, under the 80 limit. `make check` and `make docker-test` pass.
- **Next:** the owner's review of this PR; then PR 7, `fix/lint-coverage`, from `main`.
- **Open questions:** none.

#### 7. `fix/lint-coverage` (Sonnet) — done, [PR #21](https://github.com/tilnp/cassetta/pull/21)

Findings:

- A14a the layer test ignores build-tagged files, minor, 85 (`internal/archtest/archtest_test.go:37`;
  `archtest.go:87`).
- A14a the zone lint misses `t.Local()` and `time.Now().Location()`, minor, 60 (`internal/archtest/fold.go:70`).
- A14b `make sqlc-check` doesn't see an orphaned generated file, minor, 60 (`Makefile:73`;
  `internal/buildtest/sqlc_test.go:24`).
- A14b a pre-push hook test's stand-in `gate.sh` outlives a killed test binary, minor, 90, found 2026-12-23
  (`internal/buildtest/prepush_test.go:646`).
- A14b `web/embed.go` is never format-checked, linted or vetted, minor, 55 (`.golangci.yml:8`, `:13`, `:20`).
- A14b nothing checks `web/src/api/schema.d.ts` against the spec, though ADR-0004 says a stale generated file fails the gate,
  minor, 95, found in PR 5's review; the owner put it here (2026-12-23).

Owner, 2026-12-23 (plan approved):

- `schema.d.ts`: the check exists, `web/src/api/schema.test.ts` (since 2026-12-12, run by `make check`), and the finding missed
  it. It is dropped once a temporary spec change has been seen to fail that test; if it doesn't fail, it becomes a fix.
- The zone lint stays syntactic: it reports every call without arguments to a method named `Local` or `Location`, whatever
  the type. Types would need a new dependency. A time that is in the host's zone implicitly (`time.Now().Hour()`) still
  passes: a known limit.
- Of the deferred findings only the `web` half of A14a's "fixed directories" (30) is on a planned line; it joins if a failing
  test reproduces it (question 48's rule).

Slices (each test fails first, unless it says otherwise):

- [x] 1. Plan check against ADR-0002, -0003, -0004, -0014 and -0023.
- [x] 2. The layer test sees build-tagged files: in a fixture module, an `e2e` file in an api package that imports persistence,
      one in a domain package that imports a service, and a file without the tag are all reported
      (`TestLayerRulesSeeTaggedFiles`).
- [x] 3. Reproduced: the layer test sees `web/`; a fixture `web` package that imports `persistence/sqlite` is reported (the
      same test).
- [x] 4. The zone lint: `t.Local()` and `time.Now().Location()` outside `internal/domain/time` are reported; a field, a method
      declaration and a call with arguments of those names are not (`TestCheckZoneLoadingReportsEachUse`).
- [x] 5. `sqlc-check` fails for a query file removed or emptied while its generated file stays, and names that file. The
      developer deletes it: `make gen` deletes nothing (`TestSQLCCheckFailsWhenStale`).
- [x] 6. `web/embed.go` is formatted, linted and vetted, by the pre-commit hook too, and only the top-level `local/` is
      excluded (`TestLintCoversTheWebPackage`).
- [x] 7. `schema.d.ts`: with one word of the spec changed and no `make gen`, `web/src/api/schema.test.ts` failed; reverted. The
      finding is dropped. No code.
- [x] 8. Hook test stand-ins end with their test binary: after a SIGKILL of the binary no process of the hook's group is left
      within 10 s (`TestPrePushStandInsEndWithTheTestBinary`).
- [x] 9. From the review: slice 8's own child process ends when the test that started it is gone; it could have leaked the
      same way (the same test).
- [x] 10. From the review (45 and 25, on slice 2's own lines, reproduced): the layer test lists the module once per build, `e2e`
      and `bench` apart, so a file for `e2e && !bench` is seen, and the fixture covers `bench` too
      (`TestLayerRulesSeeTaggedFiles`).
- [x] 11. From the review (20, on slice 4's own line, reproduced): the zone lint sees `(t.Local)()` too
      (`TestCheckZoneLoadingReportsEachUse`).
- [x] 12. From the review: `sqlc-check` compares with what sqlc generates, instead of looking for a query's name: it passed for
      queries commented out under their names, and refused sqlc's other form of a name (`TestSQLCCheckFailsWhenStale`,
      `TestSQLCGeneratesEveryFile`).
- [x] 13. From the review: `make help` lists the targets with a digit in their name too (`TestMakeHelpListsEveryTarget`).
- [x] 14. From the review: `schema.test.ts` compares with the generator's output instead of a file in a temp directory, which it
      never deleted (one more in `/tmp` per run). Seen by hand before and after; no test of its own.

Docs: ADR-0002, -0003 and -0014 (what the checks cover), CLAUDE.md's golangci-lint command.

Review (2026-12-23):

- **Areas and passes:** `/code-review` (high) on the branch diff at slice 8; after slice 9 one fresh `bug-reviewer` for the lint
  and layer rules (ADRs 0002, 0010, 0014, 0023) and one for the build, the hooks and their tests (ADRs 0003, 0004, 0020,
  0023, 0026). Both manifests are complete. `/security-review` doesn't apply: no auth, import, backup, outbound HTTP, runtime
  SQL or guest visibility in the diff.
- **Findings:** 10. `/code-review` rated its one important (slice 9), which both reviewers' tree already had fixed; the other
  nine are minor, so no re-review.
- **Fixed:** 8, in slices 9 to 14. Three of them were below 50, on this PR's own lines, and reproduced (slices 10 and 11).
- **Deferred:** 2, both older than this PR and below 50: the test cache of a filtered layer test, and layer skips through a
  package outside the layers (the findings table).
- **Dropped:** none of these; of the planned findings `schema.d.ts` (slice 7).

Handoff (2026-12-23):

- **Done:** every slice above; five planned findings and the `web` half of a deferred one are closed, one is dropped.
- **Behaviour to know about:** `make gen` deletes nothing, so after a query file is removed `make sqlc-check` fails until the
  generated file it names is deleted by hand. The zone lint reports any call `x.Location()` or `x.Local()` without arguments,
  also of a type that has nothing to do with time.
- **PR:** [#21](https://github.com/tilnp/cassetta/pull/21), 15 commits, under the 80 limit. `make check` and `make docker-test` pass.
- **Next:** the owner's review of this PR; then PR 8, `fix/sync`, from `main`.
- **Open questions:** none.

#### 8. `fix/sync` (`/security-review`: outbound HTTP) — done, [PR #22](https://github.com/tilnp/cassetta/pull/22)

Findings:

- A10 one undecodable listen fails its whole LB page, minor, 35, owner-accepted (`internal/lbclient/listens.go:47`;
  ADR-0017 amendment of 2026-12-20).
- A9 scheduled syncs stop after the host clock is corrected backwards, minor, 50
  (`internal/services/lbsync/scheduler.go:148`, `:159`).

Owner, 2026-12-23 (plan approved):

- **The clock:** the next run is planned from the current clock and skips only the scheduled time that already ran. No tolerance.
  The gap between two syncs over a correction then stays under three intervals. The plan had said two; the review showed
  three, and the owner kept the rule and had the bound corrected (2026-12-23).
- **A stored listen whose LB copy is undecodable:** the rule for every malformed listen holds. A full or range sync counts the
  copy as rejected and removes the stored listen, within the vanished guard: an accepted limit (ADR-0017).

Slices (rewritten in the plan check of 2026-12-23; each one: failing test, fix, whole suite and `make check`, commit):

- [x] 1. Plan check against ADR-0006, -0017, -0020 and -0025 and docs/schema.md (no schema change). New: slice 2, since the
      walk pages by a malformed listen's time and both readers of it decode strictly; slice 6, since a run on the wrong clock
      stops the syncs too.
- [x] 2. The time and msid of an undecodable listen read (`internal/domain/listen/lbjson.go`): a lone surrogate escape, invalid
      UTF-8 or a duplicate member elsewhere in it doesn't hide them; a duplicated or mangled one stays unread
      (`TestListenedAtOfLB`, `TestRecordingMSIDOfLB`). Fails today.
- [x] 3. A page with such a listen (`internal/lbclient/listens.go`), each of the three kinds: the page is returned, the walk yields
      the listen once as malformed, and a sync in every mode is ok, stores the others, counts one `malformed` and logs PR 4's
      line without a submitted value or decoder text (`listens_test.go`, `walk_test.go`, `lbsync/full_test.go` with `lbfake`).
      Fails today as `upstream`. Everything outside a listen stays strict: `upstream` (pinned).
- [x] 4. The accepted limit pinned: a full sync removes a stored listen whose LB copy is undecodable, passes its count check, and
      refuses the swap over the guard (`lbsync/full_test.go`). Test only.
- [x] 5. The clock set back while the scheduler waits: the hourly check plans again and logs it, and the next scheduled sync runs
      (`lbsync/scheduler_test.go`, a fake clock). Fails today.
- [x] 6. The clock set back after a run on the wrong clock: the next scheduled time runs; a step back of seconds doesn't run the
      same one twice (pinned). Fails today.
- [x] 7. Pattern search. Found and fixed: `/readyz`'s `lastSync` was the run with the latest `finished_at`, so one that finished
      while the clock was ahead hid every later run, failed ones too; now the highest id
      (`TestLastSyncAfterTheClockWasSetBack`, failed before). Other strict decodes read one value (`user.json`,
      `listen-count`), one listen or our own data. Rate limits, the login backoff and LB's pacing compare `time.Now` values,
      which a correction doesn't move. Out of scope, deferred: a session signed in while the clock was ahead (A4 in the
      findings table).
- [x] 8. Docs closing: ADR-0017 (implemented; the clock rule), the spec's `malformed`, CLAUDE.md's digest.
- [x] 9. From the review (60, older, on slice 3's own function): a page of more listens than were asked for is `upstream`. Before,
      a second cut off by one passed for whole, so a full sync could remove its unfetched stored listens, and 16 MiB of tiny
      elements decoded into gigabytes (`TestWalkRefusesAPageLongerThanAskedFor`, `TestListensOfAnEndlessListUsesBoundedMemory`;
      both failed before).
- [x] 10. From the review (80, a test gap): the clock stepped back by seconds during a run doesn't run its time twice
      (`TestSchedulerRunsAScheduledTimeOnceWhenSetBackDuringTheRun`; fails without the skip). Test only.
- [x] 11. From the review (88): the bound on the gap corrected to three intervals, with the sequence that reaches it pinned
      (`TestSchedulerRunsWithinThreeIntervalsOfACorrection`). Test and docs only.

Same-line deferred findings: none of A9's or A10's is on a line this PR changes (question 48's rule).

Docs: ADR-0017 (the amendment of 2026-12-20 implemented, a new one of 2026-12-23), the spec's `malformed`, CLAUDE.md's digest.

Review (2026-12-23):

- **Areas and passes:** `/code-review` (high) and `/security-review` on the branch diff at slice 8: no finding from either. One
  fresh `bug-reviewer` for the LB decoding (`lbclient`, `domain/listen`, `lbfake`, the sync queries; ADRs 0006, 0017, 0018, 0020,
  0021, 0025) and one for the sync service (`lbsync`; ADRs 0006, 0014, 0017, 0020, 0023, 0025). Both manifests are complete.
- **Findings:** 6, all minor, so no re-review (ADR-0023).
- **Fixed:** 3, in slices 9 to 11.
- **Deferred:** 3, all older than this PR and below 50, in the findings table (A9 a schedule change just after a suspend, A10 the
  incremental bound after a sync with the clock ahead, A10 a username of dots); one more from slice 7 (A4, sessions).
- **Dropped:** none.

Handoff (2026-12-23):

- **Done:** every slice above; both planned findings are closed, and two more of the same causes (`lastSync`, an overlong page).
- **Behaviour to know about:** a full or range sync that failed on an undecodable listen now succeeds, and removes the stored
  listen it is a copy of, if there is one, within the vanished guard.
- **PR:** [#22](https://github.com/tilnp/cassetta/pull/22), 12 commits, under the 80 limit. `make check` and `make docker-test` pass.
- **Next:** the owner's review of this PR; then PR 9, `fix/web-session`, from `main`.
- **Seen, not fixed here** (another area; proposed as a PR of its own): `TestALoginWaitingForTheWriter` in `services/auth` (PR 6)
  can fail on a busy machine, 6 of 144 runs under load. The test signs in again on a service it has already told to stop, so the
  result depends on timing; the product is right to refuse. `make check` passes when nothing else runs. **Fixed** in
  `fix/flaky-login-test` (test only): it signs in again on a service of its own. 200 runs each at `-race -cpu 1,4` with every
  core busy, old and new test side by side: 48 of 400 failed before, 0 of 400 after.
- **Open questions:** none.

#### 9. `fix/web-session` (`/security-review`: sessions, guest visibility) — done, [PR #24](https://github.com/tilnp/cassetta/pull/24)

Findings:

- W1 an upload that gets a 401 shows "Something went wrong", not the sign-in page, minor, 75
  (`web/src/api/upload.ts:53`; the 401 handling in `web/src/api/query.ts:11` sees only queries and mutations).
- W1 with / open after the session expires, the page keeps the admin view over guest data, minor, 50
  (`web/src/api/viewer.ts`, `session.ts`).
- W2 `/login?next=%2Flogin` keeps the admin on the sign-in form, minor, 50
  (`web/src/features/auth/LoginPage.tsx:16`, `next.ts:4`).

Owner, 2026-12-23 (plan approved):

- **How `/` notices:** while the cached role is the admin's, the app asks `GET /api/session` every minute and on focus, as it
  does for the viewer, whose answer has no role. No API change. The admin view may stay for up to a minute.
- **An upload that runs when the session ends is canceled** with the admin view: accepted. The server checks the session only
  at the upload's start, so it would have finished before.
- **Polls and the idle limit** (ADR-0015): not decided here; decided later the same day: no change (A4 in the findings table).

Slices (each one: failing test, fix, whole web suite and `make check`, commit):

- [x] 1. Plan check against ADR-0005, -0012, -0014, -0015 and -0025 (no schema, spec or ADR change). New: slice 3, since a failed
      background check would replace a form, and slice 5, a race that slice 4 makes possible. Two R1 issues recorded (A4).
- [x] 2. An upload's 401 switches to the guest role and the sign-in form, as any other 401
      (`web/src/features/import/ImportSection.test.tsx`). Fails today.
- [x] 3. A failed background session check keeps the page and what was typed; a failed first one still shows the error
      (`web/src/api/staleSession.test.tsx`). Fails today.
- [x] 4. An expired session with / open: the next check, after a minute or on focus, turns the page to the guest view and drops
      the admin's answers; a guest's page doesn't poll the session (`staleSession.test.tsx`). Fails today.
- [x] 5. A session check answered late doesn't undo a sign-in or sign-out, nor drop the new session's answers (`staleSession.test.tsx`). Fails after slice 4.
- [x] 6. `next=/login`, in every spelling the router takes for it, isn't a safe next; after signing in the admin lands on /
      (`web/src/features/auth/next.test.ts`, `LoginPage.test.tsx`). Fails today.
- [x] 7. Pattern search, nothing new found: the upload is the only request outside the query client. The other views that a failed
      background refetch replaces are polled ones: the settings' is the deferred W2 finding, the runs' and the import job's
      keep polling, recover and hold no input. No other `next` leads back to a form. docs/architecture.md updated.
- [x] 8. From the review (50): when the first session check failed while the other answers came, `/` never asked for the session
      again, and a later "guest" kept what had been fetched as the admin. Asked again unless the role is a guest's, and the
      answers dropped (`staleSession.test.tsx`; failed before).
- [x] 9. From the review (55, older; guest visibility, ADR-0012): a guest's page kept charts it had asked for while another tab of
      the same browser was signed in, hidden artists included. The statistics are dropped when what the viewer may use changes
      (owner, 2026-12-23; not by polling the session). A new day alone drops nothing (`staleSession.test.tsx`; failed before).
- [x] 10. From the re-review: slice 8's checks replaced a settings page's error, and its Try again, every minute (50); only the
      overview, which shows no such error, asks again now. And slice 9 had hidden slice 8's drop from its test (85): the test
      triggers the session's check alone and fails without the drop (`staleSession.test.tsx`).

Same-line deferred findings: none is on a line this PR changes (question 48's rule).

Docs: docs/architecture.md (the web client's session handling).

Review (2026-12-23):

- **Areas and passes:** `/code-review` (high) and `/security-review` on the diff at slice 7, no finding from either; one fresh
  `bug-reviewer` for the web client's session handling, sign-in and upload (ADRs 0005, 0012, 0014, 0015, 0025). Slice 9 counts
  as a security fix (owner), so another `/security-review` (no vulnerability) and a fresh re-review followed. Both
  manifests are complete. Slice 10's fixes are minor: no third pass (ADR-0023).
- **Findings:** 7, all minor. **Fixed:** 4, in slices 8 to 10, each with a test that failed before.
- **Deferred:** 2, both older and below 50, in the findings table (W2: a sign-out that fails after leaving the page; mounted
  views that don't ask again after a second sign-in).
- **Dropped:** 1: a large upload's 401 lost to a connection reset (25). Chromium showed the sign-in form in 5 of 5 uploads of
  300 MB with an ended session. Other browsers weren't tried.

Accepted limits: another tab that signs in and out between two of a guest page's viewer checks (a minute apart, and on focus
once the last is 30 s old) goes unnoticed, and what that page asked for in between stays until it is asked for again. While
the server can't be reached, or answers the checks with errors, the page stays as it is.

Handoff (2026-12-23):

- **Done:** every slice above; the three planned findings are closed.
- **PR:** [#24](https://github.com/tilnp/cassetta/pull/24), 11 commits, under the 80 limit. `make check` and `make docker-test` pass. Checked in Chromium against the
  real server too, not in Firefox or Safari.
- **Next:** the owner's review of this PR; then PR 10, `fix/web-views`, from `main`.
- **Open question, since decided** (owner, 2026-12-23; A4 in the findings table): background polls count as session activity; the
  30-day absolute limit (ADR-0015) caps it. No change.

#### 10. `fix/web-views` (`/security-review`: import, what a guest's page asks for) — done, [PR #25](https://github.com/tilnp/cassetta/pull/25)

Findings:

- W2 a sync stopped by the vanished guard shows "5,000 removed", minor, 70
  (`web/src/features/settings/SyncCard.tsx:48`).
- W2 a 409 before setup says another job is running, minor, 60 (`web/src/features/settings/SyncCard.tsx:79`;
  `import/ImportSection.tsx:62`); question 49: these 409s get problem types of their own (ADR-0025 amendment).
- W2 "Schedule saved." stays after an unsaved change, minor, 60 (`web/src/features/settings/ScheduleForm.tsx:64`;
  `SyncCard.tsx:131`).
- W3a the heatmap tooltip stays on the hovered day while arrow keys move focus, minor, 70
  (`web/src/features/home/Heatmap.tsx:242`).
- W3b the top-25 dialog closes when a press starts inside it and ends over the scrim, minor, 60
  (`web/src/features/home/TopModal.tsx:122`).
- W3b top lists never refresh while the overview stays open, minor, 50 (`web/src/features/home/TopList.tsx:78`;
  `HomePage.tsx:29`); question 47: refetch on visibility and every 15 minutes while visible.
- A6 the guest access hint, minor, 55, owner-decided (`web/src/features/settings/GuestAccessCard.tsx`;
  `docs/design.md`, Guest access).
- W3a the custom range's error isn't linked to its fields, minor, 45, owner-decided (`web/src/features/home/TimeframePicker.tsx`).
- With a failing test only: W2 the sign-in error isn't linked to the password field, minor, 40
  (`web/src/features/auth/SignInForm.tsx`; the same pattern); W2 a failed settings poll drops the card, minor, 35 (its cause is
  `QueryView`, which slice 13 changes); W3b a double click closes the dialog it opened, minor, 35 (question 48).

Owner, 2026-12-23 (plan approved):

- **The 409 types:** `job-running` wherever the job lock or the upload guard refuses (sync, import, the timezone change),
  `setup-required` and `account-changed`. A second `POST /api/setup` stays the generic 409.
- **A failed background refresh keeps the data shown**, everywhere (`QueryView`): the error shows only when nothing has loaded.
- **"Becomes visible" means every time**, without the viewer's 30 s threshold: the server caches these answers.
- Still deferred: `ScheduleForm`'s 400 that shows nothing (W2, 45); its line isn't changed here.
- **Reminder:** after this PR is merged, run `/graphify . --update`.

Slices (each one: failing test, fix, whole suite of the layer and `make check`, commit):

- [x] 1. Plan check against ADR-0005, -0012, -0014, -0015, -0017, -0018 and -0025, and docs/design.md. ADR-0025 is amended (slice 2). M11a's
      requirement, the R1 decision and the graphify reminders recorded.
- [x] 2. The 409 types, server (question 49; spec first): each type with its fixed title and detail, a plain conflict generic
      (`problem_test.go`, `syncs_test.go`, `upload_test.go`, `settings_test.go`, `setup_test.go`, the services' tests);
      docs/api/problems.md, ADR-0025 amended. Fails today.
- [x] 3. The 409 types, client: a message per type, `setup-required` with a link to /setup (`SyncCard.test.tsx`,
      `ImportSection.test.tsx`, `problems.test.ts`). Fails today.
- [x] 4. Vanished: a failed run's `vanished` reads as what would have been removed (`SyncCard.test.tsx`). Fails today.
- [x] 5. "Schedule saved." goes when a choice changes, also during the save (`ScheduleForm.test.tsx`). Fails today.
- [x] 6. "Sync started." goes when the run it started has ended, ok or failed (`SyncCard.test.tsx`; `sync.spec.ts`). Fails today.
- [x] 7. The tooltip follows the active day under arrow keys (`Heatmap.test.tsx`). Fails today.
- [x] 8. The dialog stays open when a press starts inside and ends on the scrim; a click on the scrim still closes it
      (`TopModal.test.tsx`; a real drag in `home.spec.ts`). Fails today.
- [x] 9. A double click on "Show more" leaves the dialog open (`home.spec.ts`), only if the test fails today: it did, in Chromium.
- [x] 10. The custom range's error is linked to its fields and marks them invalid (`TimeframePicker.test.tsx`). Fails today.
- [x] 11. The sign-in error is linked to the password field (`LoginPage.test.tsx`), only if the test fails today: it did.
- [x] 12. The guest access hint: turning off Day removes that period for guests, but a day's activity can still be worked out by
      comparing periods (ADR-0012 amendment of 2026-12-20); docs/design.md (`GuestAccessCard.test.tsx`). Fails today.
- [x] 13. A failed background refresh keeps what is shown (`ViewState.test.tsx`, `HomePage.test.tsx`, `SettingsPage.test.tsx`: a
      failed poll during a timezone rebuild). Fails today.
- [x] 14. The overview refreshes (question 47): top lists, totals, streaks and heatmap when the tab becomes visible and every 15
      minutes while it is, never while hidden, on a reconnect neither (`HomePage.test.tsx`, `TopList.test.tsx`). Fails today.
- [x] 15. Pattern search, nothing new found. Messages that outlive their state: none left. Errors not linked to fields: the other
      form errors are about the whole form. 409 checks: the timezone's can only be `job-running`, setup's only "already done".
      Views that a failed background refetch replaces: the latest syncs and the import's progress, as recorded in PR 9 (they
      keep polling, recover and hold no input), left as they are.
- [x] 16. Review: while the browser says it is offline, a view shows that Cassetta can't be reached and a form fails at once
      (minor, 65, older than this PR); an overview refresh begun offline doesn't go out later in a hidden tab (minor, 50): one
      cause, TanStack's `networkMode` (`query.test.tsx`, `refresh.test.tsx`). Fails today.
- [x] 17. Review: the viewer is asked for each time the tab becomes visible, as the statistics are, so a sign-in and sign-out in
      another tab between two checks drops the admin's answers (minor, 50, guest visibility; `viewer.test.tsx`). Fails today.
      M11a's requirement stays: it narrows the gap, it doesn't close it.
- [x] 18. Review: "Sync started." doesn't come back when newer runs push the ended one off the list (minor, 55;
      `SyncCard.test.tsx`). Fails today.
- [x] 19. Re-review: "Sync started." is said also when the list can't be asked for again after the start; slice 18 had taken it
      away (minor, 60; `SyncCard.test.tsx`). Fails today.
- [x] 20. Re-review: the test of the session check's drop after a failed first check passed without that drop, since the viewer now
      drops the statistics at the same moment (50, a test gap, no defect); it checks another answer too and fails without
      the drop (`staleSession.test.tsx`).

Docs: docs/design.md (the hint, the refresh rule), docs/architecture.md, docs/api/problems.md, ADR-0025, CLAUDE.md's digest.

Review (2026-12-23):

- **Areas and passes:** `/code-review` (high) and `/security-review` on the diff at slice 15, no finding from either; one fresh
  `bug-reviewer` each for the web views (ADRs 0005, 0012, 0014, 0015, 0017, 0025) and the 409 types (ADRs 0004, 0015, 0017, 0018,
  0020, 0025). Slice 17 concerns guest visibility, so a fresh re-review of slices 16 to 18 followed. Every manifest is complete.
  Slices 19 and 20 are minor: no third pass (ADR-0023).
- **Findings:** 11, all minor. **Fixed:** 6, in slices 16 to 20, each with a test that failed before (slice 20's fails with the
  guarded code taken out).
- **Deferred:** 5, all below 50, in the findings table (A3, W2, W3a, W3b twice).

Handoff (2026-12-23):

- **Done:** every slice above; every finding placed in this PR is closed. The PWA is recorded for iteration 3 (owner's request).
- **Checked:** `make check` and `make docker-test` pass; the changed views in Chromium against the real server with sample data, not in
  Firefox or Safari.
- **Not explained:** one push's `make check` failed in a Go test, while other work ran on the machine; those commits changed no Go code.
  The output kept didn't name the test. The Go suite alone and the next push's whole `make check` passed. If it shows again: keep
  the whole output and name the test.
- **PR:** [#25](https://github.com/tilnp/cassetta/pull/25), 23 commits, under the 80 limit.
- **Next:** the owner's review of this PR; after the merge, run `/graphify . --update`; then R1.
- **Open question:** 50, what the PWA's service worker may cache. It blocks only the PWA.

M9 documents restore-from-backup as the rollback path (ADR-0029; noted in M9's plan below).
