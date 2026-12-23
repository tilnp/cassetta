# M8b: homepage

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

### M8b Homepage (PR #12; redesign in progress, see below)

Branch `feat/m8b-homepage`, from main after PR #11's merge. Re-checked against ADR-0005/0012/0013/0014/0015/0027,
docs/design.md and the spec (2026-12-13): the client can't know "today" in the configured zone (a guest can't read
`GET /api/settings`), yet the current month, week or day and the stepper's end depend on it, so the viewer answer
gains `today` (slice 3, spec first); `Streaks` lacks the days active and the average (slice 4, spec first). The
stats block and the heatmap are all time; the picker drives the top lists (docs/design.md, Home).

#### Owner decisions (2026-12-13, at the start of M8b)

- **Search is admin-only:** no Search item for guests, no guest search API, no public-search setting (ADR-0027
  amendment). `GET /api/viewer` has no search field (dropped rather than "always false for guests": search follows
  the session's role, which the client already has). When the search API lands it keeps the spec's default admin
  security, so `TestEveryOperationIsGuarded` covers it.
- **Where a guest sees statistics:** only the overview (with its "View all" charts) and Rewind, within the scope the
  admin allows; otherwise only Settings (appearance, sign in). Any later page with statistics is admin-only unless a
  later decision says otherwise (ADR-0012 amendment). A guest's navigation: Home, Rewind (if allowed), Settings.
- **Accepted limit:** a guest who checks daily can infer daily plays from periods that grow or shift daily (current
  month or year, all time, rolling windows); no extra hints or mitigations (ADR-0012 amendment).
- **Guest access layout:** *Periods* (the timeframe checkboxes, shared by the overview and Rewind) and *Revealing
  details* (the heatmap; M10 adds its own revealing sections, each its own toggle, off by default).

#### Slices

Each slice: its tests first, then the code, the whole suite and `make check` green, commit, push.

- [x] 0. Docs: the owner decisions above in ADR-0012, ADR-0027, docs/design.md, the digest and these slices; the
      M10 and iteration-3 notes
- [x] 1. Guest access in two groups, *Periods* (hint: shared by the overview and Rewind) and *Revealing details*
      (the heatmap). Tests: `GuestAccessCard.test.tsx` finds both groups by name, the kinds in the first and the
      heatmap in the second; the saved body is unchanged
- [x] 2. Rename `TestStatsGuestShortCustomRangeIs403` to `TestStatsGuestCustomRangeOfPartMonthsIs403` (the
      whole-month rule; its comment too). Done when `go test ./internal/api` passes and the old name is gone
- [x] 3. Spec first: `Viewer.today` (the configured zone's local date, for both roles: the current period and the
      stepper's end); the viewer's description says why it has no search field. `period.Service` reads the zone
      and a clock. Tests: period (admin and guest get the zone's date
      at a clock just before and after midnight UTC in a +5:45 zone; an unset zone fails), API (the field), web
      schema regenerated
- [x] 4. Spec first: `Streaks.activeDays` and `Streaks.averageDailyPlays`, derived from the cached heatmap read (no
      new query): days with plays, and plays ÷ calendar days (ADR-0014: a past timeframe all its days, the current
      one up to and including today, all time from the first listen's day to today; 0 without plays). Shown to
      guests too (counts; `firstDay` is never returned). Tests (stats): a past month, the current month, a rolling
      preset, all time, no listens, a guest's equal to the admin's; API: the fields
- [x] 5. Web: `useViewer()` (fetched with the session at startup) and the timeframe model in `src/timeframes.ts`:
      parse the URL (`timeframe`, `anchor`, `from`, `to`), the default kind (month, year, all time, then the
      viewer's first), a disallowed or malformed one → the default; anchors from `today`; previous/next and the
      stepper's end; the period's label; a guest's custom range from whole months. Tests: unit tests for each rule
- [x] 6. Web: the timeframe picker: desktop segmented groups as links with `aria-current`, the stepper (native
      input to jump, next stops at the current period), the custom row (a guest's as months); on phones the native
      select with optgroups and the stepper row; the skeleton with the viewer's number of segments. Tests: the
      guest's kinds only, links, stepping, jumping, custom (admin days, guest months), the select, the skeleton
- [x] 7. Web: the all-time stats block: totals and days tiles; the listening-time button (minutes → hours → days,
      starts in minutes, name says what a press does, `aria-live`); streak dates only when given. Tests: every
      tile, the cycle and its announcement, dates present and absent, the skeleton
- [x] 8. Web: the heatmap (last 53 weeks to `today`, levels by quartile, month and weekday labels, legend; one tab
      stop, arrows/Home/End move the focused day, tooltip and live announcement). Tests: the grid's first and last
      day, levels, keyboard moves and edges, the announcement, nothing rendered when the viewer may not see it
- [x] 9. Web: the top list cards (artists and albums: lead tile + 9 rows; tracks: 10 rows; rank 1 in accent;
      initials placeholders; a track's credit list, else its artist); "Show more" (entries 11–50, skeleton rows,
      focus to row 11, "Showing 50 of N artists" announced) and "Show less"; "View all" when total > 10. Tests:
      each list, show more/less with focus and announcement, view all's link keeps the timeframe, empty and error
- [x] 10. Web: `/top/artists|albums|tracks`: the picker, tabs as links, 50 rows a page (`?page=`), the pager
      (previous, compact page list, next, "N artists"), ranks continuing. Tests: tabs, paging, a page past the end,
      the timeframe kept
- [x] 11. Web: the homepage put together: one empty state for a guest without timeframes; the stats block only
      with all time; the heatmap only when allowed; the empty homepage (no listens) with the admin's import and
      sync buttons; each region's loading, error and offline state. Tests: each viewer case, each state
- [x] 12. Playwright: guest vs admin (no admin controls for a guest; a kind the guest may not use absent from the
      picker and refused by the API; the heatmap and streak dates only with the toggle on; no periods → one empty
      state). Done in `e2e/tests/guest-access.spec.ts`, its own project between import and the shared tests (it
      changes the guest access, then puts the default back). A hidden entity can't be hidden in the browser before
      M11's edits: until then `internal/api` TestStatsThroughTheAPI and TestStatsTrackCreditForGuests plus the
      services' Leaves…Hidden…Out tests cover the guest's lists and counts; M11 adds the Playwright case.
- [x] 13. Playwright: keyboard (picker, heatmap, show more) and axe on the homepage and the full chart, both
      schemes, desktop and phone; the skeleton geometry case for the homepage. Done in `e2e/tests/home.spec.ts`
      and `a11y.spec.ts`. The geometry case found three jumps, fixed: the streak tiles' dates line (now reserved,
      empty without dates), a skeleton margin collapsing into it, and the heatmap legend's line height; while the
      viewer loads, the overview's skeleton now guesses from the role (the admin always has the heatmap) and the
      address (the stepper), and the full chart's has its tabs and card. A list card keeps its place and width,
      not its height: that follows its entries.
- [x] 14. Iteration-1 wrap-up: `make docker-test` also runs the Playwright smoke (setup → import → homepage) against
      the container started with an empty `/data`. Done: `e2e/docker/smoke.spec.ts` with its own config
      (`playwright.docker.config.ts`, the container's loopback port in `CASSETTA_DOCKER_URL`), secure cookies on;
      it turns the sync schedule off first (no real ListenBrainz). Green (22 s for the whole target).
- [x] 15. Review: `/code-review` of the branch, `/security-review` (guest visibility), each finding fixed test
      first; screenshots on the owner's real data in `local/screenshots/m8b/` (not committed); the PR. Done, below.

Review (2026-12-14). `/code-review` (high): 7 findings, 6 fixed test first (the stepper's input jumping on every
keystroke, "Show more" focus on a second press, the heatmap's active day after a new today and its tooltip
clipping, a huge page number refused by the API, custom range text not checked); the seventh (plays ÷ the all-time
average names the first listen's day) went to the owner as open question 37: accepted (ADR-0012 amendment).
`/security-review`: no finding. Full-area `bug-reviewer` (M8b closes iteration 1; M8b's own areas, fresh
contexts): pass 1, areas A (timeframes, picker, overview, stats block, viewer), B (top lists, full charts, heatmap,
guest access card), C (Go: viewer today, streaks' days and average). No critical or major finding; 10 minor
findings at confidence ≥ 50, all fixed test first (custom-range skeleton row, the viewer refreshing after midnight,
a zone change and on focus, a 401 dropping the admin's cached answers, top list state per timeframe, paging keeping
focus, the singular count, the tooltip's edge weeks, clicking a heatmap day, scrolling the active day into view,
"saved" after a change); 4 below 50 left (a listen after today in the current period's average, 40; rank digits
past 9,999, 40; top-ten and 11–50 from different data versions, 35; the Next button disabled while focused, 40).
Pass 2 (the fixes): one major (a failed background viewer refetch replaced the whole page), fixed test first, and a
minor regression of an earlier fix (Save re-enabled during a save), fixed. Pass 3: no critical or major; one minor
(85: "saved" after a change during the save), fixed. The screenshots then showed two more, fixed test first: list
cards widening a phone's page with a long name, and a streak's dates spilling out of a narrow tile.

### Handoff (M8b, 2026-12-14)

- **Done:** slices 0 to 15. The overview shows the all-time stats (plays, listening time cycling minutes → hours →
  days, artists, albums, tracks; days active, average daily plays, longest and current streak), the activity
  heatmap (last 53 weeks, keyboard and tooltip), the timeframe picker (segments, a phone's select, the stepper, the
  custom row; guests get only their kinds and whole months) driving the top lists (show more, view all), and the
  full charts with tabs and a pager. `GET /api/viewer` tells the page what the viewer may use and today's date in
  the configured zone; `Streaks` gained `activeDays` and `averageDailyPlays`. Search is admin-only (ADR-0027
  amendment); guest access is Periods and Revealing details.
- **Choices made here:** the viewer has no search field (the role decides, which is cleaner than an always-false
  field); its Rewind field comes with M10's Rewind endpoint (spec first), not before; the full charts behind "View
  all" are part of the overview for guests (ADR-0012 amendment). A hidden entity can't be hidden in the browser
  before M11, so its Playwright case waits for M11 (Go tests cover it now).
- **Checks:** `make check` green (310 web tests, 64 Playwright tests); `make docker-test` green, with the new
  Playwright smoke against the container. Screenshots on the owner's data: `local/screenshots/m8b/` (104, not
  committed).
- **Notes:** one unidentified Playwright failure under a full `make check` (pushed after an immediate green rerun;
  five later full runs green; a suspected flake, see G5 of owner review 2). The commits that failed `make check` on
  their own were fixed in the history rewrite (G0): every commit passes now.
- **PR:** https://github.com/tilnp/cassetta/pull/12 (open, waiting for the owner's review).
- **Next:** the owner reviews the PR. Iteration 1 ends with M8b: a full-area review of the code outside M8b (the
  review procedure's end-of-iteration pass) could be its own unit before M9. Then M9 (backup, LB user change) from
  main after the merge.
- **Open:** none (question 37 settled).

The notes recorded before the milestone started (kept for their reasons):

- Guests' timeframe kinds (owner, 2026-12-13): `GET /api/viewer` (built in M8a's owner review, slice O6) returns
  what the current viewer may use: the timeframe kinds, the heatmap, and whether a custom range must be whole
  calendar months (`customRangeWholeMonths`, true for a guest). The picker reads it, so its skeleton has the real
  number of buttons; the homepage leaves the heatmap out when `heatmap` is false, a guest's custom range picks
  months (first and last month) rather than days, and streak dates are shown only when the API gives them.
- From the restyle (docs/design.md): the viewer answer also decides whether a guest sees Rewind once it exists
  (M10; search is admin-only, decided at the start of M8b); a guest with no timeframe kinds gets one empty state in
  place of the stats, picker and lists; on phones the picker is a native select plus a stepper row, and its
  skeleton matches that.
- **Listening time** (owner's review of PR #11, 2026-12-13) is a button that cycles minutes → hours → days on each
  press, always starting in minutes (never remembered); the new value is announced to screen readers
  (`aria-live="polite"`), and the button's name says what a press does. `Totals.durationMs` has what it needs.
- **All time also shows** days active, the longest streak and average daily plays. Average daily plays = total
  plays ÷ calendar days in the timeframe; for all time, from the first listen's local day to today (open question
  36, confirmed by the owner on 2026-12-13): a past timeframe is divided by all its days; the current one (this
  month, this year, a rolling preset) by its days up to and including today; days without plays count.
- **Guests** (open question 35) always see the counts: days active and the streak lengths (and the average). A
  streak's first and last dates are null for a guest while `guest_heatmap` is off (built in O17); the homepage
  shows a streak's dates only when the API gives them.
- **What M7's API has** (checked 2026-12-13): plays and listening time (`GET /api/stats/totals`), the longest and
  current streak (`GET /api/stats/streaks`). **Missing:** the number of days active and, for an average per
  calendar day, the first listen's day (the all-time timeframe resolves to `first: null`): slice 4 returns
  `activeDays` and the average itself (`averageDailyPlays`), never `firstDay`, which would name a single day.

### M8b redesign (owner review of PR #12, 2026-12-14)

The owner asked for the overview's layout to follow the reference screenshots (`local/design-reference/`) in
Cassetta's own style, before PR #12 merges. Re-checked against ADR-0005/0012/0014/0015 and the spec (2026-12-14):
the rolling 24 hours is a new timeframe kind (spec first); the guest top-list cap and its toggle are a new setting
and a viewer field (spec first); `guest_timeframes` stays one list, grouped in the UI (the overview's and Rewind's
kinds don't overlap). docs/design.md (Home, picker, heatmap, "Show more", guest access) and the ADR-0012/0014/0015
amendments of 2026-12-14 come first, in the first commit.

#### Slices

Each slice: its tests first, then the code, the whole suite and `make check` green, commit, push.

- [x] R1 `last-24-hours`: spec enum; `timeframe.Last24Hours` resolves to `[local_ts(now) − 86400, local_ts(now) + 1)`,
  first day = its start's, last = today. Test: `TestRangeLast24Hours` (DST spring and fall nights, a +5:45 zone),
  the stats handler accepts the kind. Done: `go test ./internal/...` green.
- [x] R2 new guest defaults: `DefaultGuestKinds` = all-time, last 365 and 30 days, year, month; `guest_heatmap`
  seeded true. Test: the seed test reads them back. Done: suite green.
- [x] R3 `guest_show_more` (default false): seeded; `GuestAccess.showMore` in the spec, read and written in the same
  transaction; malformed fails closed. Tests: settings service and handler round trip, 400 on a missing field.
- [x] R4 `services/period.TopListLimit` (admin: the spec's max; guest: 10, or 25 with show more) and
  `Viewer.topListLimit` (spec first). Tests: period unit tests for each role and setting, viewer handler.
- [x] R5 top lists clipped for guests: window `[offset, offset+limit)` clipped to the cap, `total` ≤ cap, for
  artists, releases and tracks. Tests: a guest asking 50 from 0 gets 10; offset 10 gets none; 25 with show more;
  the admin uncapped.
- [x] F1 `timeframes.ts`: the overview's kinds (Day … Year rolling, All, Custom), `last-24-hours`, default Month →
  Year → All → first; a calendar kind in the address falls back. Tests: `timeframes.test.ts`.
- [x] F2 picker: six segments, no stepper, no select; each segment's `title` names its window; custom row kept.
  Tests: `TimeframePicker.test.tsx` (segments per viewer, custom row, skeleton segment count).
- [x] F3 container: `main` 87.5 rem; every page but the overview within 75 rem; the overview's `h1` sr-only. Tests:
  `Page.test.tsx` (wide and narrow bodies, the hidden h1, main 87.5 rem).
- [x] F4 all-time stats: two inline columns (minutes button, plays, tracks, albums, artists | days active, longest
  streak + dates, average daily plays); skeleton the same columns. Tests: `StatsBlock.test.tsx`.
  The current streak moves to the heatmap's footer (F5).
- [x] F5 heatmap: weeks fitting the measured width, ending today, Mon/Wed/Fri/Sun labels, centred block, footer
  current streak + legend, skeleton sized by the same measure. Tests: `Heatmap.test.tsx` (week count for widths, no
  cell after today, labels, keyboard).
- [x] F6 top row: stats 2 : heatmap 3 from 1280 px, stats full width without the heatmap. Tests: `HomePage.test.tsx`.
- [x] F7 top lists: 5 / 5 / 10 equal-height columns 1 : 1 : 1.3, the lead cover filling, "Show more" in the header
  when `topListLimit` ≥ 25 and more exist. Tests: `TopList.test.tsx`.
- [x] F8 the top-25 modal: `?top=kind`, columns 5 | 10 | 10, phone one column, Esc/close/back, focus to the close
  button and back to Show more, loading/error/empty. Tests: `TopModal.test.tsx`.
- [x] F9 remove the "View all" pages and the `/top/:kind` route. Tests: route test (`/top/artists` is not found).
  F1, F2 and F9 landed in one commit: the overview's kinds broke the picker's and the full chart's calendar tests
  at once.
- [x] F10 guest access card: Overview periods, Rewind periods, Revealing details (heatmap, Show more), hints.
  Tests: `GuestAccessCard.test.tsx`.
- [x] F11 e2e: home, guest access, skeleton geometry, axe, keyboard, the modal (URL, back, Esc, focus), the overview
  fits 1920 × 1080 without scrolling, no sideways scroll on a phone. Done: `make check` green.
  Most landed with their slices (F4–F10); this adds the fit: with full lists the content is 1,049 px of 1,080.
- [x] F12 screenshots on the owner's data (`local/screenshots/m8b-redesign/`, next to the reference), README and
  handoff; then stop for the owner before the flake check and the history rewrite.

**Handoff (2026-12-14).** R1–R5 and F1–F12 are done and pushed, each with `make check` green; PR #12 stays open.
Screenshots (local, not committed): `local/screenshots/m8b-redesign/` (admin and guest, heatmap on and off, the
top-25 dialog, 1920 × 1080 and 390 × 844, light and dark; `compare-overview-admin` and `compare-overview-guest` put
the reference beside the redesign; script `local/screens-m8b-redesign.cjs`). The screenshots found one bug, fixed
with a test: the dialog stretched to the screen's height. Measured: the overview with full lists is 1,049 px tall
in a 1,080 px viewport (a maximized browser window, its toolbars taking part of the 1,080, scrolls a little).
The owner's review, the flake check and the history rewrite followed (owner review 2, below); the fit question
was answered there: a 1920 × 930 viewport.

#### Owner review 2 (2026-12-14)

The owner's second look at the redesign: a few layout changes, the fit in a maximized browser window, the flake
check and the history rewrite (owner's go-ahead, this unmerged branch only). Re-checked against ADR-0005 (the
skeletons keep the loaded layout) and docs/design.md; no API change.

- [x] G0 history rewrite: R2's defaults folded with the `./cmd` test that follows them, the dialog's height fix
  folded into F8's commit, the jsdom `scrollIntoView` stub moved before the first commit that calls it. Done: the
  rewritten tip's tree is the old tip's (c43985d), every commit passes `make check` on its own, pushed with
  `--force-with-lease`.
- [x] G1 the "Show more" dialog: the tracks' #1 is the lead tile with its big picture, like the artists' and albums';
  the overview's tracks keep ten equal rows. Tests: `TopModal.test.tsx` (lead tile and its skeleton for tracks, none
  in the overview's card). Done: web suite green.
- [x] G2 all-time stats order: minutes, plays, tracks, albums, artists, days active, average daily plays, longest
  streak, in DOM order. Tests: `StatsBlock.test.tsx`. Done: web suite green.
- [x] G3 desktop grids (≥ 768 px): heatmap on, 2 columns × 4 rows filled row by row; heatmap off, 4 columns × 2
  rows when the block is 56 rem wide or more, else 3 columns with the last row's two tiles in columns 2 and 3; phones
  keep the two columns 5 | 3. Tests: `StatsBlock.test.tsx` (the layout per prop), e2e `home.spec.ts` (rows and
  columns at 1920 px with and without the heatmap, at 900 px without it; the phone's 5 | 3 either way). Measured: at
  1024 px the block is 896 px (56 rem), four 200 px columns, the widest tile 157 px, so four from 1024 px.
- [x] G4 the fit: the overview with full lists fits a 1920 × 930 viewport (a maximized browser on a 1920 × 1080
  screen), 5 / 5 / 10 rows kept, by tighter spacing. Test: e2e `home.spec.ts` (content height ≤ 930 and no scroll at
  1920 × 930: admin and guest, heatmap on and off). Done: `make check` green. Spacing alone was enough: ranked rows
  56 → 48 px, the overview's cards 16 px padding and 8 px under the title, top row → picker 32 → 24 px, picker →
  lists 24 → 16 px, the stats' heading 12 → 8 px. Measured: 1,042 → 919 px with the heatmap, 959 → 847 without.
  The lead covers fill what the rows leave, so they shrank with the tracks' column (no size of their own).
- [x] G5 flake check: the one-off Playwright failure under `make check` (facbc0c's push, 2026-12-13), repeated with
  `--repeat-each=30`; fixed test-first if it fails, else recorded as a suspected flake. **Suspected flake, not
  reproduced.** The session log has only the run's summary ("1 failed, 59 passed" in the pre-push `make check` of
  "test(e2e): keyboard, axe and skeleton geometry on the overview"): the output was cut to its last lines, so the
  test's name is lost, and the rerun a minute later was green. Since the spec can't be named, the whole suite was
  repeated: `cd e2e && npx playwright test --repeat-each=30` (2026-12-14, this branch's tip): 2,078 passed; the
  only failures were the 29 repeats of `sync.spec.ts`, which needs a fresh server ("No syncs yet.", and the manual
  sync's rate limit), so it was run 30 times on its own, each on a fresh server (`for i in $(seq 30); do
  E2E_DATA_DIR=$(mktemp -d) npx playwright test tests/sync.spec.ts; done`): 30 green. The commit itself passed
  `make check` again in the history rewrite's per-commit run. To reproduce if it recurs: keep the full output (`make
  check 2>&1 | tee check.log`), then repeat the named spec with `--repeat-each=30`; the trace is kept on failure
  (`e2e/test-results/`).
- [x] G6 screenshots at 1920 × 930 (admin and guest, heatmap on and off; the dialog), the PR description, handoff.
  `make docker-test` found the container smoke still expecting 53 heatmap weeks and no heatmap for a guest (out of
  date since F5 and R2; it runs only there), fixed in "test(docker): the container smoke follows the redesign".

**Handoff (owner review 2, 2026-12-14).** G0–G6 done and pushed, each slice with `make check` green; `make
docker-test` green. The history rewrite: the rewritten tip's tree was the old tip's, and all 57 rewritten commits
pass `make check` on their own (run one by one in a separate worktree); pushed with `--force-with-lease`. The fit
needed spacing only (919 px of 930 with the heatmap, 11 px to spare). The flake is not reproduced (G5). Screenshots
(local): `local/screenshots/m8b-redesign/20-…` to `26-…` at 1920 × 930, light and dark (the admin always has the
heatmap, so the heatmap-off shots are a guest's; `25` also at 900 px, the three-column case); script
`local/screens-m8b-review2.cjs`. PR #12's description is updated. Next: the owner's review of PR #12. Open: none.

#### Owner review 3 (2026-12-15)

Three small changes to the top lists, test first. Re-checked against ADR-0005 (skeletons keep the loaded layout),
ADR-0012 (no change to what a guest sees) and docs/design.md (updated first); no API change. The art layout is
option A (owner, 2026-12-15): the text over the art on a dark bottom gradient.

- [x] H1 plays with their unit on every entry ("1,234 plays", "1 play"), rows and lead tiles, overview and dialog.
  Tests: `TopList.test.tsx` and `TopModal.test.tsx` (the unit is visible text, not `sr-only`; "1 play"). Done: web
  suite green.
- [x] H2 no rank numbers on the overview's top artists and top albums (rows and the lead tile's hidden rank); the
  top tracks keep them; the dialog keeps them on all three. Tests: `TopList.test.tsx` (no "02" in the artists' and
  albums' rows, "01" … in the tracks'), `TopModal.test.tsx` (ranks on artists' rows). Done: web suite green.
- [x] H3 square lead art, layout A: the tile is the largest square that fits (beside ten rows: min(the width, the
  height the rows leave); alone: the width, at most 24 rem), the name, sub-line and plays over a dark bottom
  gradient; the skeleton the same square. Tests: `TopList.test.tsx` (the text is inside the art's box), e2e
  `home.spec.ts` (the lead is square and the list still ends at the card's padding at 1920 × 930 on the overview;
  square in the dialog for artists and tracks; the fit tests unchanged and green). Done: `make check` green.
  Found on the way: a dialog list of five or fewer collapsed its lead's art (nothing set the column's height); the
  dialog's grid row is now at least 480 px (ten rows), a row rather than the column's `min-height`, since Chrome
  resolves the lead's container units to 0 in a column sized only by its `min-height`. Measured at 1920 × 930: the
  overview's lead 285 px square (the cards' widths 356 px), the dialog's 285 px, a three-artist dialog's 371 px.
- [x] H4 contrast measured: e2e `home.spec.ts` paints the cover white, screenshots the gradient behind the lead's
  text, and every text colour composited on its brightest pixel is ≥ 4.5 : 1 (overview and dialog, light and dark).
  Done: `make check` green. It bit twice: with the shade at 20 % (a trial) it measured 1.4 : 1, and with the real
  shade it found the text dark in the light theme: Tailwind's palette is off (ADR-0005), so `text-white` was no
  class at all and the text kept `fg`. New tokens `on-art` (white) and `art-shade` (black), the same in both
  schemes (token test). Measured: the backdrop under the text 72 / 255 over a white cover, the name 9.2 : 1, the
  sub-line and plays (85 %) 7.2 : 1. The PNG reader for the screenshots is `e2e/tests/png.ts`; it first checks the
  bare white cover reads (255, 255, 255). The lead's boxes are read once the dialog's entrance has ended (it was
  flaky mid-animation).
- [x] H5 `make docker-test`, screenshots at 1920 × 930 (`local/screenshots/m8b-redesign/27-…` on), the PR
  description, handoff.

**Handoff (owner review 3, 2026-12-15).** H1–H4 are done and pushed, each slice with `make check` green (316 web
tests, 80 Playwright tests); `make docker-test` is green. The art layout is option A, the owner's choice. The overview
still fits 1920 × 930: the square takes the lead tile's old space. Screenshots (local):
`local/screenshots/m8b-redesign/27-…` to `35-…` at 1920 × 930, light and dark: the overview, the three dialogs, the
covers painted white (`32`, `33`), and a guest's overview and dialog. Script: `local/screens-m8b-review3.cjs`. PR #12's
description is updated (through the REST API: `gh pr edit` fails on the retired Projects (classic) API). Next: the
owner's review of PR #12. Open, for the owner:
- Beside the ten rows the square is narrower than its column (285 px in 356 px), so it is left-aligned with empty
  space to its right. Centring it instead is a one-line change.
- The lead keeps its sub-line over the art (the album's artist, the track's credit) besides the name and plays.
- H4's commit, "test(e2e): …", also carries the fix it found: the `on-art`/`art-shade` tokens.

#### Owner review 4 (2026-12-15)

Fluid sizes on large screens, the lead art as wide as its column, settings as pages, the custom range beside the
picker. Re-checked against ADR-0005 (skeletons keep the loaded layout; reduced motion), ADR-0012 and ADR-0015 (a
guest keeps one settings page; the admin's sections stay admin-only, the API unchanged) and docs/design.md (updated
first); no API change. The full-width art takes priority over the fit (owner): if the overview no longer fits, the
fit tests take the new measured height, and the art and rows stay.

- [x] I1 the heatmap in rem: its cell, gap and labels' sizes in rem, the weeks that fit measured in the root's rem
  (`weeksFor(width, rootPx)`), the tooltip placed in rem. Tests: `Heatmap.test.tsx` (`weeksFor` at 16 px and at
  21.33 px gives the same weeks for a 4/3 wider card). Done: web suite green.
- [x] I2 fluid root size and rem everywhere: `html` font size `clamp(100%, 100vw / 120, 400% / 3)` (16 px to a 1920 px
  window, 21.33 px from 2560 px), the radii in rem, every arbitrary px size in the components in rem. Tests:
  `styles/units.test.ts` (the root's clamp; no arbitrary px size in any component's classes); e2e `home.spec.ts`
  (every `[data-geometry]` box at 2560 × 1300 is its 1920 × 930 box × 4/3 within 1 % or 2 px (1 px borders don't
  grow), the heatmap's weeks the same;
  the fit tests at 1920 × 930 and 2560 × 1300). Done: `make check` green.
- [x] I3 the lead art as wide as its column: the artists' and albums' #1 on the overview and every list's #1 in the
  dialog are a square as wide as their column (no fill-the-height sizing, no 24 rem cap); the tracks' ten-row
  minimum and the dialog's 480 px row go. Tests: `TopList.test.tsx` (the art box is `w-full aspect-square`, no
  container sizing), e2e `home.spec.ts` (the art's width is its column's, square, overview and dialog, a short list
  too; the fit tests take the measured height at both viewports, the overflow recorded here). Done: `make check`
  green. Measured with full lists (the fit tests now fake five albums too): with the heatmap 990.3 px at 1920 × 930
  (60 px over) and 1,318.8 px at 2560 × 1300 (19 px over); without it 918.3 px and 1,222.9 px (fits). The artists'
  and albums' cards are the row's tallest now (at 1920 px a 356 px square above four rows), the top tracks' card
  stretched to them.
- [x] I4 the custom range beside the picker: the from/to inputs and Apply to the right of the segmented control, one
  row (labels before their inputs) from 768 px; on phones the form wraps to the next row. Tests:
  `TimeframePicker.test.tsx` (the form is in the picker's row, after the nav), e2e `home.spec.ts` (at 1920 × 930 the
  inputs' row is the segments' row and the picker as tall with a custom range as without; no sideways scroll on a
  phone; the skeleton's geometry for a custom range). Done: `make check` green.
- [x] I5 settings pages and their old links (I5 and I6 of the first plan in one slice: apart, the old links and the
  import's address would have landed on the wrong page in between):
  `/settings/{appearance,timezone,guest-access,sync,schedule,data,account}` (Account: the ListenBrainz account and
  signing out; Schedule out of Sync, its own card "Sync schedule"), the index on the left as route links
  (`aria-current="page"`), `/settings` → the first section for the admin, the document title naming the section; a
  guest's every settings address is the single page (Appearance and Sign in, back to the same address); old links:
  `/settings#sync` → `/settings/sync` (each old section id, `#listenbrainz` → `/settings/account`),
  `/settings?job=N#data` → `/settings/data?job=N`, `/import?job=N` → `/settings/data?job=N`; the overview's empty state
  and the import's job address use the new paths; `SetupGate` keeps every `/settings/` page open. Tests:
  `SettingsPage.test.tsx` (each page shows its own section alone and its title; the index; old links; a guest's page
  at any section's address; unknown section not found; open before setup), `AppRoutes.test.tsx` (`/import`),
  `ImportSection.test.tsx`, `staleSession.test.tsx` and `SetupPage.test.tsx` (on the pages that load the settings),
  e2e `settings-index.spec.ts` (index, old link, each page scrolls only by its own content, short pages don't scroll
  at 1280 × 700), `skeleton.spec.ts` (each page that loads the settings), `a11y.spec.ts` (axe on every page), and
  the specs that open settings. Done: `make check` green.
- [x] I6 later polish recorded (iteration 3, under Iterations 2 and 3), the code-review note in the handoff, `make
  docker-test`, screenshots at 1920 × 930 and 2560 × 1300 (`local/screenshots/m8b-redesign/36-…` to `43-…`), the PR
  description, handoff.

**Handoff (owner review 4, 2026-12-15).** I1–I6 are done and pushed, each slice with `make check` green (347 web
tests, 117 Playwright tests); `make docker-test` is green. Screenshots (local, not committed):
`local/screenshots/m8b-redesign/36-…` to `43-…`, at 1920 × 930 and 2560 × 1300, light and dark: the admin's overview
(`37` the whole page, below the window too), the top tracks' dialog, a custom range, the Sync and Guest access
settings pages, a guest's overview and settings. Script: `local/screens-m8b-review4.cjs`. PR #12's description is
updated. Next: the owner's review of PR #12.

- **The overview no longer fits with the heatmap** (the full-width art took priority, owner): with full lists it is
  990.3 px tall at 1920 × 930 (60 px over) and 1,318.8 px at 2560 × 1300 (19 px over); without the heatmap it fits
  (918.3 and 1,222.9 px). At 1920 × 930: main's padding 32 + 32, the top row 182 (the heatmap card), 24 to the picker,
  the picker 38, 16 to the lists, the list cards 626 (the artists' 356 px square, its four rows 196, the card's
  padding, border, header and gaps 74), the footer 40. The top tracks' ten rows take 489 px, so their card has 63 px
  free under them. Owner's decision: where to save space.
- **Code review pending** for all commits since 971d632 ("docs: M8b done, PR #12", the last commit `/code-review`
  covered): the overview redesign (R1–R5, F1–F12), owner review 2 (G0–G6), plays units, rank removal, square art
  layout A, contrast tokens, fluid scaling, full-width art, settings pages, inline custom range. Run `/code-review`
  over them before PR #12 merges.
- Open, for the owner: the lead art is as wide as its column everywhere, also where the column is wide: at
  768–1279 px on the overview (two columns) and in the dialog's one column at 768–1023 px (up to about 900 px
  square). A cap there (centred) would bring back space beside the art; not done, as the rule says no space beside it.
- Found on the way: the root's clamp first read `0.8333vw` (21.3325 px at 2560 px, not 4/3); it is `100vw / 120` and
  `400% / 3` now, exact. 1 px borders don't grow, so the 2560 px layout is up to 1 % short of 4/3 (ten rows' borders:
  3 px), which the e2e scale test allows.

#### Owner review 5 (2026-12-15)

Large screens and level top lists, test first, on the reference's proportions (`local/design-reference/`, 2560 px
wide: content 1,345 px, rail 64 px, columns 392 : 392 : 509 with 57 px rows, the art six rows plus the cards'
frame difference). Re-checked against ADR-0005 (skeletons keep the loaded layout) and docs/design.md (updated first:
Scale on large screens, Ranked list rows, Lead entry, "Show more", Home); no API change. If the overview still
overflows 1920 × 930 or 2560 × 1300 after J1–J2, nothing is removed: the overflow and the options go to the owner.

- [x] J1 large screens: the root at the browser's default size at every width (no growth past 1920 px); the content
  `clamp(87.5rem, 87.5rem + (100vw − 120rem) / 8, 92.5rem)` (1,400 px at 1920 px, 1,480 px from 2560 px); so the
  rail is 64 px everywhere. Tests: `styles/units.test.ts` (the root is 100 %), `Page.test.tsx` (main and the footer
  take the content's width), e2e `home.spec.ts` replacing "4/3 larger": at 1920 × 930 and 2560 × 1300 the rail is
  64 px, main 1,400 / 1,480 px and centred beside the rail, no `[data-geometry]` box outside main's content box; the
  fit tests take the 2560 px height measured. Done: `make check` green. Measured at 2560 × 1300 with full lists:
  1,014.5 px with the heatmap, 942.5 px without (it fits; 1,318.8 and 1,222.9 px before). 1920 × 930 is unchanged.
- [x] J2 the overview's columns end level: each row exactly `--row` tall (its border inside), `--row` =
  `max(3rem, 3.59cqw)` of the lists' width, the artists' and albums' columns `6 × row + 1.5rem + 2px`, the tracks the
  rest (from 1280 px). Tests: `TopList.test.tsx` (rows and the row skeleton take `--row`), `HomePage.test.tsx` (the
  lists' grid), e2e `home.spec.ts`: the three lists' last rows end level (within 1 px) at the cards' padding at
  1920 × 930 and 2560 × 1300, artists = albums < tracks; the fit tests: fits without scrolling at both sizes (or the
  overflow recorded for the owner). Done: `make check` green. Measured with full lists: at 1920 × 930 the columns
  314 : 314 : 660 px, rows 48 px, the cards 546 px, the overview 910.0 px with the heatmap (20 px to spare; 990.3
  before) and 838.0 px without; at 2560 × 1300 331 : 331 : 706 px, rows 50.83 px, the cards 574.3 px, the overview
  938.3 px and 866.3 px. It fits both, so no overflow question for the owner.
- [x] J3 the dialog's columns end level: the first column `6 × row − 0.5rem`, the other two the rest, rows 3 rem.
  Tests: `TopModal.test.tsx` (the grid), e2e `home.spec.ts`: the three columns' last rows level (within 1 px) at
  1920 × 930 and 2560 × 1300 for each list, the lead square as wide as its column. Done: `make check` green. The
  dialog is 75 rem at both sizes: columns 280 : 416 : 416 px, each 480 px tall.
- [x] J4 `make docker-test`, screenshots at 1920 × 930 and 2560 × 1300 (overview admin and guest, the three dialogs;
  `local/screenshots/m8b-redesign/44-…` on, beside the reference), the measured sizes in docs/design.md, handoff.

**Handoff (owner review 5, 2026-12-15).** J1–J4 are done and pushed, each slice with `make check` green (121
Playwright tests); `make docker-test` is green. No API change.

- **Large screens:** the root stays at the browser's default size (no growth past 1920 px); the content grows by an
  eighth of the extra width, 1,400 px at 1920 px to 1,480 px at 2560 px (58 % of the window, was 73 %; the
  reference: 52 %), so about 500 px of margin either side; the rail is 64 px everywhere (85 px before). The overview's
  parts follow the content: the top lists' row is a container unit of the lists' width (48 px to 1,336 px of lists,
  50.8 px at 2560 px), which also sizes the lead columns; the heatmap shows as many weeks as fit. The e2e test
  "4/3 larger" is replaced by one checking the content's width, the rail, and every part inside main.
- **Level columns:** derived from the reference, whose 390 px art is six of its 57 px rows plus the difference of its
  cards' frames. Here every row is exactly one row tall (its border inside), and the artists' and albums' columns
  are six rows plus their card's frame less the 8 px under the art, so the art and four rows are as tall as ten
  rows; the tracks take the rest: 314 : 314 : 660 px at 1920 px, 331 : 331 : 706 px at 2560 px. The row height is
  the same in all three lists. The fit at 1920 × 930 leaves room for tracks' rows of up to 50 px, so per-list heights
  (taller track rows, wider lead columns) could only gain about 20 px of column width before the page scrolls. The
  dialog: 280 : 416 : 416 px, each column 480 px. e2e: the three lists' bottoms are level within 1 px, at the cards'
  padding, at both sizes, on the overview and in the dialog (all three lists).
- **Fit:** with full lists the overview fits both windows, with and without the heatmap, for the admin and a guest:
  910 px at 1920 × 930 (990 before), 938 px at 2560 × 1300. Nothing was removed, so there is no overflow question.
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/44-…` to `50-…` at 1920 × 930 and
  2560 × 1300, light and dark: the admin's overview (`44`), a guest's (`45`, the default guest access), the three
  dialogs (`46` artists, `47` albums, `48` tracks), and the reference beside the overview (`49` admin, `50` guest,
  dark). Script: `local/screens-m8b-review5.cjs`.
- **Not done:** PR #12's description isn't updated for this review (it still describes the 4/3 scale of review 4).
- **Code review pending** for all commits since 971d632 ("docs: M8b done, PR #12"), now including owner review 5:
  run `/code-review` over them before PR #12 merges.
- **Next:** the owner's review of PR #12. Open, for the owner: whether the 2560 px view should keep a little growth
  in type (now the reference's default size); the content's 58 % at 2560 px is between the reference's 52 % and the
  old 73 %.

#### Owner review 6 (2026-12-15)

The overview's columns back to the reference's proportions, the dialog sized to its own columns, test first. The
reference's layout code (read only): its top lists are a grid of `1fr 1fr 1.3fr` with 24 px gaps in a 1,336 px
row (its page `max-width` 1,400 px less 2 × 32 px padding, the same at 1920 and 2560 px), so 390 : 390 : 507 px;
every row 57 px (10 px padding, a 36 px thumbnail, a 1 px divider); the lead art as wide as its column. It has no
"Show more" dialog, so the dialog takes the same lead-to-list ratio (1 : 1.3) from the overview. Priorities (owner):
(1) proportions close to the reference (the tracks at most 1.5 × a lead column, never beyond 2), (2) columns end
level (the e2e level tests stay), (3) the fit at 1920 × 930 and 2560 × 1300; if (3) fails, nothing is dropped: the
overflow and the options go to the owner. Re-checked against ADR-0005 (skeletons keep the loaded layout) and
docs/design.md (updated in each slice); no API change.

- [x] K1 the overview's columns 1 : 1 : 1.3, level by the tracks' row height: from 1280 px a lead column is
  `(100cqw − 3rem) / 3.3` of the lists' width, the tracks the rest (1.3 ×); the artists' and albums' rows 3 rem
  (no longer growing with the width); the tracks' rows `(lead − 1.5rem − 2px + 4 × 3rem) / 10`, so their ten rows
  are as tall as the lead's art and four rows. Tests: `styles/units.test.ts` (the lead column and the tracks' row
  in the CSS), `TopList.test.tsx` (rows still take `--row`), `HomePage.test.tsx` (the grid unchanged), e2e
  `home.spec.ts`: at 1920 × 930 and 2560 × 1300 the columns 1 : 1 : 1.3 (within 1 px), the lead rows 48 px, the
  tracks' rows the derived height, the three lists end level (within 1 px) at the cards' padding; the fit tests
  (fits, or the overflow measured and recorded for the owner). Done: `make check` green. Measured with full lists:
  at 1920 × 930 390.3 : 390.3 : 507.4 px, tracks' rows 55.6 px, the overview 986.3 px with the heatmap (56 px over;
  the fit test pins that bound) and 914.3 px without; at 2560 × 1300 414.5 : 414.5 : 538.9 px, rows 58.1 px,
  1,010.5 px and 938.5 px (fits).
- [x] K2 the dialog sized to its columns, 1 : 1.3 : 1.3: from 1024 px the first column (the lead square and four
  rows) six rows less the 8 px under the art (280 px), the other two 1.3 × that (364 px), rows 48 px, the dialog as
  wide as its columns and padding (68.5 rem) and never wider than the window less 4 rem (then the two list columns
  narrow). Tests: `styles/units.test.ts`, `TopModal.test.tsx` (the grid and the dialog's width), e2e `home.spec.ts`:
  at 1920 × 1080 the columns 280 : 364 : 364 and the dialog 1,096 px; level at 1920 × 930 and 2560 × 1300 for each
  list; fits both windows. Done: `make check` green. Measured: 1,096 × 577 px, 280 : 364 : 364, at 1920 × 930 and
  2560 × 1300 (centred, no scrolling); in a 1,100 px window 1,036 px, 280 : 334 : 334; at 1,024 px 960 px,
  280 : 296 : 296, level in each.
- [x] K3 `make docker-test`, screenshots at 1920 × 930 and 2560 × 1300 (the admin's overview, the three dialogs,
  each beside the reference; `local/screenshots/m8b-redesign/51-…` on), the measured sizes in docs/design.md,
  handoff (code review still pending).

**Handoff (owner review 6, 2026-12-15).** K1–K3 are done and pushed, each slice with `make check` green (121
Playwright tests); `make docker-test` is green. No API change.

- **The reference's layout** (read only; it scales nothing: the same pixels at 1920 × 1080 and 2560 × 1440, only the
  side margins grow): the page `max-width` 1,400 px with 32 px padding, so a 1,336 px row; the top lists a grid of
  `minmax(0,1fr) minmax(0,1fr) minmax(0,1.3fr)` with 24 px gaps: 390 : 390 : 507 px. The artists' and albums' cards
  have their title above the card and the art edge to edge, `aspect-square w-full` (388 px inside the border), then
  four rows; the tracks' card is padded 20 px with its title inside, then ten rows. Every row is 57 px (10 px padding
  around a 36 px thumbnail, a 1 px divider). Nothing sizes the columns to end level: the padding and title of the
  tracks' card make up for the art being about 6.8 rows tall, so they end within 6 px (645 and 639 px).
  **It has no "Show more" dialog** (none in its code, branches, stash or build); its only large modal (settings,
  tabs) is a fixed `max-w-5xl` (1,024 px) × 80 % of the height. The dialog therefore takes the overview's ratio.
- **The overview:** 1 : 1 : 1.3 (was 1 : 1 : 2.1): 390.3 : 390.3 : 507.4 px at 1920 px, 414.5 : 414.5 : 538.9 px
  at 2560 px. Level within 1 px because the tracks' rows grow (55.6 px at 1920 px, 58.1 px at 2560 px; the
  reference's 57 px) while the artists' and albums' rows stay 48 px.
- **The dialog:** 1 : 1.3 : 1.3, 280 : 364 : 364 px with 48 px rows, the dialog 1,096 × 577 px at both sizes (was
  1,200 px with 280 : 416 : 416); level, no scrolling.
- **Open for the owner: the overview overflows 1920 × 930 with the heatmap**: 986.3 px, 56 px over (without the
  heatmap 914.3 px; at 2560 × 1300 1,010.5 px, fits). The fit test pins that bound (`OVER` in e2e `home.spec.ts`).
  Nothing was removed. Options (computed at 1920 px; the tracks' card height is set by the lead art): (a) 1 : 1 : 1.5
  (the owner's cap): 964 px, still 34 px over; (b) about 1 : 1 : 1.86, the narrowest tracks column that fits:
  930 px; (c) tighter vertical rhythm, which must save 56.3 px (main's 32 px padding top and bottom to 16: 32 px;
  the gaps around the picker 24 + 16 to 16 + 8: 16 px; the footer's 40 px to 32: 8 px; together 56 px, still
  0.3 px short, so one more pixel elsewhere); (d) 44 px lead rows (the
  reference's thumbnail is 36 px): 970 px, 40 px over, so only with (c); (e) accept a scroll at 1920 × 930 (a
  maximized window on a 1080 px screen is about 930–970 px tall).
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/51-…` to `56-…` at 1920 × 930 and
  2560 × 1300: the admin's overview (`51`, light and dark), the three dialogs (`52` artists, `53` albums, `54`
  tracks), and beside the reference (dark): `55` the overview, `56-…-{artists,albums,tracks}` each dialog (beside
  the reference's overview, as it has no dialog). Script: `local/screens-m8b-review6.cjs` (a server built from this
  branch on a copy of the screenshot data; `MEASURE=1` prints the sizes).
- **Not done:** PR #12's description (still review 4's).
- **Code review pending** for all commits since 971d632 ("docs: M8b done, PR #12"), now including owner reviews 5
  and 6: run `/code-review` over them before PR #12 merges.
- **Next:** the owner's review of PR #12 and the fit decision above.

#### Owner review 7 (2026-12-15)

The fit decided (option (e): a small scroll at 1920 × 930 with the heatmap), the footer gone into Settings › Info,
one tabbed settings layout for everyone, the dialog's columns equal, and three phone fixes; test first. Re-checked
against ADR-0005 (skeletons keep the loaded layout; reduced motion), ADR-0012 and ADR-0015 (a guest's tabs hold
nothing of the admin's, and never ask for `GET /api/settings`; the admin's sections stay admin-only, the API
unchanged), ADR-0025 (the landmarks change: no `contentinfo`) and docs/design.md (updated in each slice); no API
change.

- [x] L1 one tabbed settings layout for everyone: the admin's tabs Appearance, Account, Sync, Schedule, Timezone,
  Guest access, Data (in that order, `/settings` the first); a guest's Appearance and Sign in
  (`/settings/sign-in`: the sign-in form in the tab); a guest at an admin-only address is sent to
  `/settings/sign-in?next=` that address (its search kept), and signing in there goes back to it; the admin at
  `/settings/sign-in` goes to its `next` (else the first tab); no request for the admin's settings for a guest. The
  sign-in form is shared by `/login` and the tab. Tests: `SettingsPage.test.tsx` (each viewer's index and order;
  a guest at every admin address lands on Sign in with `next`, nothing of the admin's, no `GET /api/settings`;
  signing in on the tab goes back to `next`; the admin's sign-out and an ended session land on Sign in;
  the admin at sign-in goes to `next`), `LoginPage.test.tsx` (unchanged behaviour), e2e `settings-index.spec.ts` (a
  guest's index, an admin address → sign in → back). Done: `make check` green.
- [x] L2 Settings › Info and no footer: an Info tab last for both viewers (`/settings/info`): the app's name, its
  version (`readBootstrap().version`, "dev" in a development build), a short description, the link to the GitHub
  repository, a place for the license (R1); the footer and its `contentinfo` removed. The fit tests pin each
  overview's height (admin and guest, heatmap on and off, 1920 × 930 and 2560 × 1300, within 1 px) and keep "no
  scrolling" where it fits. Tests: `AppShell.test.tsx` (no footer), `SettingsPage.test.tsx` (Info for both, its
  version, the link), e2e `home.spec.ts` (fit), `settings-index.spec.ts` (heights without the footer). Done:
  `make check` green. Measured (admin = guest): 1920 × 930 946.3 px with the heatmap (scrolls 16 px), 874.3 px
  without; 2560 × 1300 970.5 px and 898.5 px.
- [x] L3 the settings tab bar scrolls the current tab into view (phones: a horizontal row), on a tap, a key or the
  page's load: `scrollIntoView({ block: "nearest", inline: "nearest" })`, smooth unless reduced motion. Tests:
  `SectionIndex.test.tsx` (called on the current link, `behavior` per reduced motion), e2e `settings-index.spec.ts`
  at 390 px (a tab partly out of the bar is fully inside after choosing it; a page loaded at its address shows its
  tab). Done: `make check` green.
- [x] L4 the dialog's columns 1 : 1 : 1, level by the row height: from 1024 px three equal columns of the dialog's
  body (a container), every row `(column + 0.5rem) / 6` so the square art (as wide as the column) and four rows are
  as tall as ten rows; the dialog stays 68.5 rem (at most the window less 4 rem). Tests: `styles/units.test.ts`,
  `TopModal.test.tsx` (the grid, the body a container), e2e `home.spec.ts` (equal columns, level, the rows, fits
  1920 × 930 and 2560 × 1300 without scrolling). Done: `make check` green.
- [x] L5 the dialog's one column (below 1024 px): the separator before the 6th and the 16th entry, like every other
  pair. Tests: `TopModal.test.tsx` (those rows' class), e2e `home.spec.ts` at 390 px (every row after the first has
  the same top border; none at 1920 px on a column's first row). Done: `make check` green.
- [x] L6 the all-time stats on a phone: the desktop's 2 columns × 4 rows, row by row, the longest streak bottom
  right, with and without the heatmap. Tests: e2e `home.spec.ts` at 390 px (replacing "the first five on the
  left"). Done: `make check` green. One list (`dl`) is the grid at every width now. Found on the way: in a 163 px
  column a label drops under its figure when the figure is long (the skeleton's block, or "47.8"), which the
  grid's shared rows made visible (the skeleton test failed by 20 px); so on a phone the label is always under its
  figure (e2e: each label under its figure).
- [x] L7 the listening time's figure in `accent` (owner, 2026-12-15, added to this round), no underline; still a
  real button (its name, the pointer cursor, the focus-visible ring); the accent text at least 4.5 : 1 on the page's
  background in both themes. Tests: `StatsBlock.test.tsx` (no underline, the accent class, the button's name), e2e
  `home.spec.ts` (the figure's contrast in light and dark, the cursor, the ring on keyboard focus). Done:
  `make check` green. Measured: 5.2 : 1 on `bg` in light, 8.4 : 1 in dark; on the hover's `surface-2` 4.8 and 7.0
  (a new pair in `tokens.test.ts`).
- [x] L8 the heatmap's tooltip floats above the page (owner, added to this round; as in the reference): on hover,
  on a tap (phones) or on keyboard focus, a popup over the square, not clipped by the heatmap card, kept inside the
  window; two lines: the date without the weekday ("4 Dec 2026") and the plays ("1,234 plays", "1 play"); a tap
  elsewhere or Esc closes it; the square's accessible name keeps the full information (weekday included). Tests:
  `Heatmap.test.tsx` (the two lines, singular, Esc, the accessible name), e2e `home.spec.ts` (hover, focus and tap
  show it over the square, outside the card's box where it reaches past it, inside the window at the edges; a tap
  elsewhere closes it on a phone). Done: `make check` green. The reference's mechanism (a portal to the body,
  `position: fixed` from the square's box, above unless there's no room, clamped to the window) with the
  tooltip's measured size instead of the reference's estimates; the old fixed placement table (`tipPlace`) is gone.
- [x] L9 `make docker-test`, screenshots at 1920 × 930 and 2560 × 1300 (the admin's overview, the three dialogs, a
  guest's settings tabs, the admin's Info; `local/screenshots/m8b-redesign/57-…` on), handoff (code review still
  pending). Done: `make docker-test` green on the last commit; the screenshots below. The screenshots showed the
  tooltip in the window's top-left corner for one frame under reduced motion (the global 0.01 ms transition on a
  freshly placed element), so the tooltip has `transition-none` (unit test; the e2e hover test runs with reduced
  motion).

**Handoff (owner review 7, 2026-12-15).** L1–L9 are done and pushed, each slice with `make check` green (133
Playwright tests, 376 web tests); `make docker-test` is green. No API change.

- **The fit (option (e)):** without the footer, the overview is 946.3 px at 1920 × 930 with the heatmap (scrolls
  16 px, accepted), 874.3 px without; at 2560 × 1300 970.5 and 898.5 px (fits). Admin and guest are the same. The
  four heights are pinned within 1 px (`HEIGHT` in e2e `home.spec.ts`), and "no scrolling" is checked wherever it
  fits.
- **Settings:** one tabbed layout. The admin's tabs are Appearance, Account, Sync, Schedule, Timezone, Guest
  access, Data and Info; a guest's are Appearance, Sign in and Info, each its own route. A guest at an admin-only
  route lands on `/settings/sign-in?next=…` and goes back there after signing in. A guest never requests
  `GET /api/settings` (unit and e2e). `/login` still exists and shares the form. Info shows the name, the version
  ("dev" in a development build), a short description and the repository link; the license joins in R1.
- **The dialog:** three equal columns, 336 px each in a 1,096 × 670 px dialog at both sizes. The rows are 57.3 px,
  derived from the column width, so the columns end level at any width (at 1,100 px: 316 px columns, 54 px rows).
  It fits without scrolling. On phones, the separators before the 6th and 16th entries are back.
- **Phones:** the all-time stats use the 2 × 4 grid with the longest streak at bottom right. **My choice, for
  review:** on a phone, each label sits under its figure. In a 163 px column, a long figure pushed its label under
  it anyway, so the rows were uneven and the skeleton didn't match. The settings tab bar scrolls the selected tab
  fully into view.
- **The listening time:** the figure is in `accent` with no underline and is still a button (focus ring, pointer
  cursor, name). Contrast: 5.2 : 1 (light) and 8.4 : 1 (dark) on `bg`; 4.8 and 7.0 on the hover's `surface-2`.
- **The heatmap's tooltip:** works like the reference: a portal to the body, `position: fixed`, placed from the
  square's box, above it unless there's no room, clamped to the window. It shows two lines (date without weekday,
  plays), opens on hover, focus or tap, and closes on Esc or a tap elsewhere. The square's accessible name keeps
  the weekday.
- **Screenshots** (`local/screenshots/m8b-redesign/`, light and dark at each size; script
  `local/screens-m8b-review7.cjs`): 57 admin overview, 58–60 the three dialogs, 61–63 a guest's Appearance, Sign in
  and Info, 64 the admin's Info, 65 the heatmap tooltip, 66 the overview at 390 × 844, 67–69 side by side with the
  reference.
- **Still pending:** `/code-review` (and `/security-review`: this round touches sign-in routing) on every commit
  since 971d632, reviews 5–7 included, before the merge. PR #12's description doesn't cover reviews 5–7 yet. The
  timezone no-op is recorded under Maintenance for later.
- **Next:** the owner's review of PR #12.

#### Final review before the merge (2026-12-15)

No new features, except the owner's stats order (added to this round). Each fix test first, one commit each.

- [x] M1 `/code-review` over every commit since 971d632 (the redesign, owner reviews 1–7): five findings, three
  accepted and fixed below, two recorded for the owner (open questions under the handoff).
- [x] M2 the admin's top lists page past rank 500: `period.TopListLimit` gives the admin `NoTopListCap` (the viewer
  still reports 500, one page; ADR-0012: the admin's charts are uncapped). Test: `TestAdminTopListsPagePastTheLimitMaximum`
  (offset 500 of 520: 20 entries, total 520). Done: `make check` green.
- [x] M3 the last 24 hours aren't cached (their key moved every second and pushed out entries that are read again).
  Test: `TestCacheSkipsTheLast24Hours` (the warm all-time totals survive two such reads in a 1-entry cache). Done:
  `make check` green.
- [x] M4 signing in from Settings › Sign in while setup isn't done leads to setup (the page redirected to `next` and
  unmounted the form before its setup check navigated). The page owns the login and holds the tab only at the
  address the sign-in succeeded at. Tests: `SettingsPage.test.tsx` "goes straight to setup …" (visits exactly
  Sign in, then setup) and "leads the admin on when the sign-in's next is Sign in itself" (from the second, short
  `/code-review`). Done: `make check` green.
- [x] M5 the all-time stats order (owner, final review): minutes, plays, tracks, average daily plays, artists, days
  active, albums, longest streak; the longest streak bottom right in every layout (albums starts the 3-column last
  row). Tests: `StatsBlock.test.tsx` (order, the 3-column offset on albums), e2e `home.spec.ts` (each layout's rows,
  phones included); docs/design.md. Done: `make check` green. Replaces G2's order.
- [x] M6 a short `/code-review` of M2–M5: the sign-in hold lasted while the page stayed mounted (fixed in M4's
  second test), two stale comments fixed; the rest nits.
- [x] M7 `/security-review` over 971d632..HEAD, focus on the sign-in routing (guest tabs, `?next=` and `safeNext`,
  admin-only redirects, `/login`) and on what guests can request or see: no finding.
- [x] M8 PR #12's description rewritten for the final state; `local/` cleaned (older screenshots, scripts and
  screenshot databases deleted; 57–69 and `screens-m8b-review7.cjs` kept); `make docker-test` green.

**Handoff (final review, 2026-12-15).** Both reviews are done: `/code-review` (three fixes, test first, plus the
second pass) and `/security-review` (no finding). `make check` green (378 web tests, 133 Playwright tests),
`make docker-test` green. PR #12's description matches the final state. The screenshots 57–69 predate M5's order.

- **Open questions for the owner** (not fixed: ADR-0014 decides them):
  - the average daily plays of `last-24-hours` divide by two days (the window's start day and today), as ADR-0014's
    rule for a current period reads; the UI only asks for all-time streaks. Should the 24 hours count as one day?
  - on a DST fall-back night the last 24 hours (a local wall-clock range) leave out, during the repeated hour,
    listens from its first pass (their `local_ts` lies after now's). Accept, or read `listened_at` for this kind?
- **Next:** the owner's review and merge of PR #12.

#### Owner review 8 (2026-12-15)

The stats order once more, column fill without the heatmap, and the owner's answers to the final review's two
ADR-0014 questions; test first. Re-checked against ADR-0005 (skeletons keep the loaded layout), ADR-0014 and
docs/design.md (updated in each slice); the spec's `averageDailyPlays` description changes, no schema change.

- [x] N1 the all-time stats order: minutes listened, plays, tracks, average daily plays, albums, days active,
  artists, longest streak (artists and albums swapped); the longest streak bottom right in every layout (artists
  starts the 3-column last row). Tests: `StatsBlock.test.tsx` (order, the 3-column offset on artists), e2e
  `home.spec.ts` (each layout's rows, phones included). Done: `make check` green.
- [x] N2 without the heatmap on a desktop, the stats fill column by column: 4 × 2 (minutes, plays | tracks, average |
  albums, days active | artists, longest streak: the heatmap-on layout's pairs), and the 3-column fallback 3 × 3 by
  columns (minutes, plays, tracks | average, albums, days active | an empty cell, artists, longest streak), the
  longest streak bottom right; rows keep their own height (no tile grows). Phones unchanged (2 × 4, row by row).
  Tests: `StatsBlock.test.tsx` (the grid's flow and rows, the artists' placement), e2e `home.spec.ts` (the rows at
  1920 px and 900 px; the fit tests' pinned heights unchanged). Done: `make check` green.
- [x] N3 ADR-0014: a rolling window's average daily plays divide by its length in days (the last 24 hours 1, the
  last 7, 30 and 365 days 7, 30, 365); "days so far" only for a timeframe of calendar days that includes today.
  Tests: `TestWindowDays` (timeframe), `TestStreaksAverageOverARollingWindow` (the last 24 hours over 1 day, also when
  they start yesterday; the last 30 and 365 days). Done: `make check` green; ADR-0014, the spec's description.
- [x] N4 ADR-0014: the last 24 hours on a DST fall-back night can leave out listens from the repeated hour's first
  pass (their `local_ts` lies after now's): an accepted limit, no code change. Done: ADR-0014 and the range's
  comment say so.
- [x] N5 screenshots at 1920 × 930, light (`local/screenshots/m8b-redesign/70-…` the admin's overview with the
  heatmap, `71-…` a guest's without it), `make docker-test`, PR #12's description, handoff.

**Handoff (owner review 8, 2026-12-15).** N1–N5 are done and pushed, each slice with `make check` green (378 web
tests, 133 Playwright tests); `make docker-test` is green. PR #12's description covers review 8.

- **Stats order:** minutes listened, plays, tracks, average daily plays, albums, days active, artists, longest
  streak. Beside the heatmap and on phones 2 × 4 row by row; without the heatmap on a desktop column by column:
  4 × 2 with the heatmap-on layout's pairs in its columns, or 3 × 3 with the third column's first cell empty
  (artists `row-start-2` in a column-flow grid; the longest streak follows it to the bottom right). Rows are auto,
  so the fit tests' pinned heights didn't change.
- **ADR-0014 amendment (2026-12-15):** a rolling window's average daily plays divide by its length
  (`timeframe.Kind.WindowDays`: 1, 7, 30, 365); only `last-24-hours` changed (2 days → 1), the other windows
  already ended today. "Days so far" stays for a calendar period or a custom range that includes today (custom
  ranges confirmed by the owner, 2026-12-15; open question 40). The DST fall-back limit of
  the last 24 hours is recorded as accepted (no code change). Open questions 38 and 39 settled; the digest updated.
- **Screenshots** (local, not committed): `70-admin-overview--1920x930-light.png` (heatmap on) and
  `71-guest-overview-no-heatmap--1920x930-light.png` (guest access set to heatmap off for the shot, then put back),
  on a fresh database with the owner's export imported (50,000 listens, Europe/Ljubljana; the database was deleted
  afterwards). Script: `local/screens-m8b-review8.cjs`.
- **`/code-review`** of review 8's code commits (981bdcd to 0c76bd7; owner, 2026-12-15): three findings, all nits
  in the docs, no code defect, so no failing test to write; all three fixed in one docs commit: the spec's
  `getStreaks` description no longer says `activeDays` and `averageDailyPlays` count over the same days (they
  differ for a rolling window; `make gen`); the README's `/streaks` sentence states the 2026-12-15 rule; N3 names
  its test, `TestStreaksAverageOverARollingWindow`. `make check` green.
- **Next:** the owner's review and merge of PR #12.

#### Owner review 9 (2026-12-15)

The "Show more" dialog bigger, so long names are cut less; test first. Re-checked against ADR-0005 (the skeleton keeps
the loaded layout: its rows take the same `--row`), docs/design.md (updated in each slice); no API change. Phones
unchanged.

- [x] P1 the dialog sized to the window, from 1024 px: its columns (still 1 : 1 : 1, the square art as wide as its
  column, every row `(column + 0.5rem) / 6`, so the three end level) as wide as the window's height allows with a
  2 rem margin above and below: column `0.6 × (100dvh − 4rem − header − 2.5rem) − 0.5rem`, the header a fixed
  `3.5rem + 1px`; the dialog three columns, two gaps and its padding wide, never wider than the window less 4 rem
  (then the columns narrow and stay level), never narrower than today's 68.5 rem (21 rem columns: a shorter window
  scrolls the body, as before). Tests: `styles/units.test.ts` (the formula), `TopModal.test.tsx` (the header's
  height), e2e `home.spec.ts`: at 1920 × 930 and 2560 × 1300 the columns' widths pinned, the dialog's top and bottom
  margins 32 px, equal, level, no scrolling, the art square (all three lists); a window bound by its width (1920 ×
  1200: the dialog the window less 64 px, level, fits); a short window (1280 × 700: 21 rem columns, the body
  scrolls); 1920 × 1080 updated. Done: `make check` green; the widths in docs/design.md. Measured: at 1920 × 930
  columns 453.4 px (were 336), rows 76.9 px, the dialog 1,448 × 866 px; at 2560 × 1300 columns 675.4 px, rows
  113.9 px, the dialog 2,114 × 1,236 px; level, no scrolling.
- [x] P2 names that don't fit: the single-line ellipsis, the full name (and sub-line) in `title` for the hover, the
  full text in the accessible tree; rows and the lead tile's overlaid text. Tests: `TopList.test.tsx` (a row's and a
  lead's name and sub-line: the whole text, `title` the whole text, `truncate`), e2e `home.spec.ts` (a long name in
  the dialog at 1920 × 930: cut, its `title` and the list item's aria snapshot the whole name; the lead's too).
  Done: `make check` green. Already so since the lists were first written (6eb5ad0: `title` on every name and
  sub-line, CSS `truncate`); now pinned by both tests (checked: dropping the lead's `title` fails the unit test).
  The list item's aria snapshot holds each text exactly once.
- [x] P3 `make docker-test`, `/code-review` of this round, screenshots of the three dialogs at 1920 × 930 and
  2560 × 1300 (`local/screenshots/m8b-redesign/72-…` on), PR #12's description, handoff.
  - [x] `/code-review` of 87e359b..4ce257d (P1, P2): five findings. (1, "important") the body sized with no slack
    could overflow by a rounding pixel and bring up a classic scrollbar (Firefox, fractional scaling): **dropped, no
    failing test**: Chromium with classic scrollbars shown, at 1 ×, 1.25 × and 1.5 ×, every window height from 740
    to 1,300 px at 1920 px wide: the body never scrolls (a throwaway probe, not committed); Firefox isn't installed
    for Playwright and the e2e suite is Chromium-only, so not checked there. (5) the fixed header also on phones: on
    a touch phone it was 57 px, not the 65 px it was before (the 40 px close button), against "phones unchanged":
    **fixed** test first (e2e `home.spec.ts` "the top 25 on a touch phone": 57 → 65), the fixed height only from
    1024 px. Three nits fixed: (2) docs/design.md said "never narrower than 68.5 rem", but the window less 64 px
    wins below 1,160 px; (3) the short-window test pinned 336 px columns, which holds only where the scrollbar takes
    no room (331 px with scrollbars shown, measured): it now derives them from the body's width; (4) the 1920 × 1080
    test now checks the body doesn't scroll. `make check` green.
  - [x] `make docker-test` green on the last code commit; screenshots `72`–`74`; PR #12's description.

**Handoff (owner review 9, 2026-12-15).** P1–P3 are done and pushed, each slice with `make check` green (379 web
tests, 137 Playwright tests); `make docker-test` is green. No API change; phones unchanged.

- **The dialog sized to the window:** from 1024 px its three equal columns are as wide as the window's height allows
  with 32 px above and below (the header a fixed 57 px from 1024 px). Rows are still a sixth of a column and the
  8 px under the art, so the columns end level and the body doesn't scroll. Measured with full lists:
  | Window | Columns | Rows | Dialog |
  |---|---|---|---|
  | 1920 × 930 | 453.4 px (were 336) | 76.9 px | 1,448 × 866 px |
  | 2560 × 1300 | 675.4 px (were 336) | 113.9 px | 2,114 × 1,236 px |
  | 1920 × 1080 | 543.4 px | 91.9 px | 1,718 × 1,016 px |
  | 1920 × 1200 | 589.3 px (width-bound: the window less 64 px) | 99.6 px | 1,856 × 1,093 px |

  It is at least 68.5 rem where the window allows it (21 rem columns; a window shorter than about 735 px scrolls the
  body, as before). On the owner's data, cut names and sub-lines went from 5 of 125 (336 px columns) to 1 at
  1920 × 930 and none at 2560 × 1300.
- **For the owner to look at:** at 2560 × 1300 the rows are 114 px tall around 40 px thumbnails, which follows from
  "rows derived from the column width" with equal columns. If that reads too airy, options are a cap on the column
  width (the dialog then narrower), or larger thumbnails and type in the dialog's rows.
- **Long names:** already cut with an ellipsis and their full text in `title` since the lists were first written;
  now pinned by unit and e2e tests (the aria snapshot holds each text once: the `title` adds no second reading),
  for rows and the #1 tile's overlaid text.
- **`/code-review`:** five findings (P3 above): one fixed test first (the touch phone's header), three nits fixed,
  one dropped without a failing test (Chromium only; Firefox not checked).
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/72-show-more-artists--…`, `73-…-albums--…`,
  `74-…-tracks--…`, at 1920 × 930 and 2560 × 1300, light and dark, on a fresh database with the owner's export
  imported (50,000 listens, Europe/Ljubljana; deleted afterwards). Script: `local/screens-m8b-review9.cjs` (it also
  prints the sizes and how many lines are cut).
- **Next:** the owner's review and merge of PR #12.

#### Owner review 10 (2026-12-15)

Undo review 9's "the dialog sized to the window": back to the fixed-size "Show more" dialog (1 : 1 : 1 columns, the
square #1 art as wide as its column, rows from the column width, the columns level), but about 10 % wider than the
overview's content (`max-w-content`, so 1,540 px at 1920 px, 1,628 px from 2560 px), never closer than 32 px to the
window's sides, and shrunk to fit the window's height as in review 9 where it is too tall. Long names (P2) and phones
unchanged; test first. Re-checked against ADR-0005 (the skeleton takes the same `--row`) and docs/design.md (updated
in the slice); no API change.

- [x] Q1 the dialog's width: column `max(21rem, min((1.1 × content − 5.5rem) / 3, 0.6 × (100dvh − 4rem − header −
  2.5rem) − 0.5rem))`, the dialog three columns, two gaps and its padding wide, at most the window less 4 rem (the
  columns then narrow, still level). Tests: `styles/units.test.ts` (the formula), e2e `home.spec.ts`: 1920 × 930
  (height-bound: 453.4 px columns, 32 px above and below), 2560 × 1300 (1.1 × the overview's 1,480 px content: the
  dialog 1,628 px, columns 513.3 px), 1440 × 900 (width-bound: the window less 64 px, columns 429.3 px), 1920 × 1080
  (1,540 px, columns 484 px, more than 32 px above and below); level, square art, no scrolling in each; the short
  window (1280 × 700) still 21 rem columns that scroll. Done: `make check` green; the widths in docs/design.md.
  One CSS line (`--top-column` in index.css); the fixed header (review 9, from 1024 px) stays, as the height fit
  needs it. At 1920 × 930 the height bounds it (1,540 px would be 917 px tall, 51 px more than fits), so that
  window's dialog is review 9's 1,448 × 866 px; 1,540 px needs a 981 px tall window.
- [x] Q2 `make docker-test`, screenshots of the three dialogs and the overview at 1920 × 930 and 2560 × 1300
  (`local/screenshots/m8b-redesign/75-…` on), PR #12's description, handoff.

**Handoff (owner review 10, 2026-12-15).** Q1 and Q2 are done and pushed, `make check` green (379 web tests, 137
Playwright tests), `make docker-test` green. No API change; phones and long names (P2) unchanged.

- **The dialog's size:** from 1024 px, three equal columns in a dialog 1.1 × the overview's content wide, never
  closer than 32 px to the window's edges, shrunk to fit the height (32 px above and below) where it would be too
  tall; at least 21 rem columns (a shorter window scrolls the body), as before. One CSS line, `--top-column` in
  index.css; review 9's fixed 57 px header from 1024 px stays, as the height fit needs it. Measured with full lists:
  | Window | Bound by | Columns | Rows | Dialog |
  |---|---|---|---|---|
  | 1920 × 930 | the height | 453.4 px | 76.9 px | 1,448 × 866 px |
  | 1920 × 1080 | 1.1 × content | 484 px | 82 px | 1,540 × 917 px |
  | 2560 × 1300 | 1.1 × content | 513.3 px | 86.9 px | 1,628 × 966 px |
  | 1440 × 900 | the window's width | 429.3 px | 72.9 px | 1,376 × 826 px |
- **Open question for the owner:** at 1920 × 930 the height is the limit. The 1,540 px dialog would be 917 px
  tall, 51 px over what fits with 32 px margins, so that window's dialog is the same as review 9's (1,448 px). A
  1920 px window needs 981 px of height for 1,540 px. If the owner wants 1,540 px there, the options are smaller
  margins above and below (about 6 px each), or rows that no longer derive from the column width (the columns would
  then not end level), or a shorter header or padding.
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/75-overview--…`, `76`–`78` the three
  dialogs (light and dark), and `79-overview-and-<kind>--…` each dialog next to the overview, at 1920 × 930 and
  2560 × 1300, on a fresh database with the owner's export imported (50,000 listens, Europe/Ljubljana; deleted
  afterwards). Script: `local/screens-m8b-review10.cjs`. Cut lines: 1 of 125 at 1920 × 930, none at 2560 × 1300.
- No `/code-review` was run on this round (one CSS formula and its tests).
- **Next:** the owner's review and merge of PR #12.

#### Owner review 11 (2026-12-15)

The "Show more" dialog's rows smaller and filled like the overview's: rows of about 70 px at 1920 × 930 (the
overview's track rows are 55.6 px), so columns of about 420 px (1.25 × the original 336 px) and the dialog narrower,
scaled the same way at other sizes and never wider than review 10's; and the rows' parts in the overview's
proportions. Columns 1 : 1 : 1, the square #1 art as wide as its column and the level ends stay; phones unchanged;
test first. Re-checked against ADR-0005 (the skeleton's rows take the same sizes) and docs/design.md (updated in
each slice); no API change.

Measured on the overview (the owner's data, 1920 × 930): the top tracks' rows 55.6 px with a 40 px thumbnail (0.72;
58.0 px and 0.69 at 2560 px), the artists' and albums' rows 48 px (0.83); name 14 px, sub-line and plays 13 px, rank
12 px in 20 px, gap 12 px, padding 4 px, thumbnail radius 4 px, its initials 13 px.

- [x] R1 the column 0.3 × the overview's content (`--container-content`): 420 px at 1920 px (rows 71.3 px), 444 px
  at 2560 px (rows 75.3 px), in the same rule (at most the height fit, at least 21 rem, the dialog at most the window
  less 4 rem); 0.3 × content is less than review 10's (1.1 × content − 88 px) / 3 for any content over 440 px, so
  never wider. Tests: `styles/units.test.ts` (the formula), e2e `home.spec.ts`: 1920 × 930 and 2560 × 1300 bound by
  the content (420 px, 444 px; the dialog 0.9 × content + 88 px), 1920 × 800 by the height (375.4 px), 1280 × 900 by
  the window's width (376 px); 1920 × 1080 (1,348 × 810.3 px); level, square art, no scrolling in each; the short
  window (1280 × 700) still 21 rem columns that scroll. Done: `make check` green; the sizes in docs/design.md.
  The new 1920 × 930, 2560 × 1300 and 1920 × 1080 sizes failed on review 10's CSS (checked); the height- and
  width-bound windows pass on both, as that part of the rule is unchanged.
- [x] R2 the rows filled: from 1024 px, in the dialog's columns, a square thumbnail 0.8 × the row (`--row-art`,
  between 2.5 rem and 4 rem: the owner's ~80 %; the overview's rows are 0.72 and 0.83), vertically centred, and the
  rank, name, sub-line, plays, gap, padding and initials the overview's track-row sizes × row / 56 px
  (`--row-rem`, the row clamped to 3.5–5 rem, so never smaller than the overview's); the skeleton's rows the same.
  Below 1024 px (phones) and on the overview the sizes are unchanged (the variables are set only there; the classes
  fall back to today's). Tests: `styles/units.test.ts` (the variables), `TopList.test.tsx` (the classes and their
  fallbacks), e2e `home.spec.ts`: at 1920 × 930 a dialog row 71.3 px, its thumbnail 57.1 px square and centred, name
  17.8 px, sub-line and plays 16.6 px, rank 15.3 px, gap 15.3 px; the skeleton's row the same; the overview's and a
  phone's rows unchanged (40 px, 14 px). Done: `make check` green (142 Playwright tests); docs/design.md. The
  thumbnail keeps radius `sm` (4 px). The new dialog checks failed before the change (thumbnail 40 px; the unit
  tests against the old TopList.tsx too); the overview's and the phone's pass on both.
- [x] R3 `make docker-test`, screenshots of the three dialogs next to the overview at 1920 × 930 and 2560 × 1300
  (`local/screenshots/m8b-redesign/80-…` on), cut names counted, PR #12's description, handoff.

**Handoff (owner review 11, 2026-12-15).** R1–R3 are done and pushed, `make check` green (382 web tests, 142
Playwright tests), `make docker-test` green on 9f8ca80. No API change; phones and the overview unchanged.

- **The dialog's size:** a column is 0.3 × the overview's content (one CSS line, `--top-column`): 420 px at 1920 px
  (1.25 × 336 px), 444 px from 2560 px; the height fit, the 21 rem floor and the window cap as in review 10, never
  wider than review 10. Measured with full lists:
  | Window | Bound by | Columns | Rows | Dialog |
  |---|---|---|---|---|
  | 1920 × 930 | the content | 420 px | 71.3 px | 1,348 × 810.3 px |
  | 2560 × 1300 | the content | 444 px | 75.3 px | 1,420 × 850.3 px |
  | 1920 × 800 | the height | 375.4 px | 63.9 px | 1,214.2 × 736 px |
  | 1280 × 900 | the window's width | 376 px | 64 px | 1,216 × 737 px |
- **The rows:** from 1024 px a square thumbnail 0.8 × the row (`--row-art`), centred, and every other part the
  overview's track-row size × row / 56 px (`--row-rem`, the row clamped to 56–80 px). The overview's measured ratio:
  0.72 for the top tracks' rows (55.6 px, 40 px thumbnail; 0.69 at 2560 px), 0.83 for the artists' and albums'
  (48 px); used: 0.8, the owner's target, between them. At 1920 × 930: thumbnail 57.1 px, name 17.8 px, sub-line
  and plays 16.6 px, rank 15.3 px, gap 15.3 px, padding 5.1 px; at 2560 × 1300 thumbnail 60.3 px, name 18.8 px.
- **Cut lines** (owner's data): 6 of 125 at both 1920 × 930 and 2560 × 1300 (5 names, 1 sub-line: albums 3 names,
  tracks 2 names and a sub-line, artists none); review 10 had 1 and 0.
- **For the owner to look at:** the #1 tile's overlaid text (20 px name, 13 px sub-line and plays) is unchanged, so
  its sub-line is now smaller than the rows' (16.6 px). Not changed, as it wasn't asked.
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/80-overview--…`, `81`–`83` the three
  dialogs (light and dark), `84-overview-and-<kind>--…` each dialog next to the overview, at 1920 × 930 and
  2560 × 1300, on a fresh database with the owner's export imported (50,000 listens, Europe/Ljubljana; deleted
  afterwards). Script: `local/screens-m8b-review11.cjs`.
- No `/code-review` was run on this round.
- **Next:** the owner's review and merge of PR #12.

#### Owner review 12 (2026-12-15)

The "Show more" dialog's final sizing: columns 1.18 × the original 336 px (about 396 px at 1920 × 930, rows about
66 px, still from the column width, so the square #1 art and the level ends hold), scaled from the overview's content
in the same rule (the height fit with 32 px margins, never wider than review 11's); the rows' text, gap and padding
exactly the overview's track rows' (no scaling with the row), a thumbnail of about 46 px (the overview's 40 px),
square and centred; the #1 tile's overlaid text the overview's #1 tile's. Phones unchanged; test first. Re-checked
against ADR-0005 (the skeleton's rows take the same sizes) and docs/design.md (updated in each slice); no API change.

- [x] S1 the column 1.18 × 0.24 = 0.2832 × the overview's content (0.24 × 1,400 px is the original 336 px):
  396.5 px at 1920 px (rows 67.4 px), 419.1 px at 2560 px (rows 71.2 px), the rest of the rule as in review 11
  (0.2832 < 0.3: never wider). Tests: `styles/units.test.ts` (the formula), e2e `home.spec.ts`: 1920 × 930 and
  2560 × 1300 bound by the content (the dialog 0.8496 × content + 88 px: 1,277.4 and 1,345.4 px), 1920 × 800 still by
  the height (375.4 px), 1280 × 900 by the window's width (376 px); 1920 × 1080 (1,277.4 × 771.1 px); level, square
  art, no scrolling. Done: `make check` green; the sizes in docs/design.md. The units test failed on review 11's
  formula; review 11's rows test now takes the new row (67.4 px) until S2 replaces it.
- [x] S2 the rows: from 1024 px only the thumbnail changes, a fixed 2.875 rem (46 px) square (`--row-art`), centred;
  `--row-rem` goes, so rank, name, sub-line, plays, initials, gap and padding are the overview's (12, 14, 13, 13,
  13 px, gap 12 px, padding 4 px); the skeleton's rows the same; the #1 tile's overlaid text already the overview's
  (one component), now pinned. Tests: `styles/units.test.ts` (`--row-art: 2.875rem`, no `--row-rem`),
  `TopList.test.tsx` (the overview's classes, the thumbnail's variable), e2e `home.spec.ts`: at 1920 × 930 a dialog
  row 67.4 px, the thumbnail 46 px square and centred, the text, gap and padding the overview's, the skeleton's rows
  the same; the #1 tile's name, sub-line and plays the overview's #1 tile's sizes; the overview's and a phone's rows
  unchanged. Done: `make check` green (382 web tests, 143 Playwright tests); docs/design.md. The thumbnail and
  text checks failed on review 11's rows (a 53.9 px thumbnail); the #1 tile's check passed before and after (the
  same component on both).
- [x] S3 `make docker-test`, screenshots of the three dialogs next to the overview at 1920 × 930 and 2560 × 1300
  (`local/screenshots/m8b-redesign/85-…` on), cut names counted, PR #12's description, handoff.

**Handoff (owner review 12, 2026-12-15).** S1–S3 are done and pushed, `make check` green (382 web tests, 143
Playwright tests), `make docker-test` green on 723ed5a. No API change; phones and the overview unchanged.

- **The dialog's size:** a column is 0.2832 × the overview's content (1.18 × 0.24; one CSS line, `--top-column`):
  396.5 px at 1920 px, 419.1 px from 2560 px; the height fit, the 21 rem floor and the window cap as before, never
  wider than review 11. Measured with full lists:
  | Window | Bound by | Columns | Rows | Dialog |
  |---|---|---|---|---|
  | 1920 × 930 | the content | 396.5 px | 67.4 px | 1,277.4 × 771.1 px |
  | 2560 × 1300 | the content | 419.1 px | 71.2 px | 1,345.4 × 808.9 px |
  | 1920 × 800 | the height | 375.4 px | 63.9 px | 1,214.2 × 736 px |
  | 1280 × 900 | the window's width | 376 px | 64 px | 1,216 × 737 px |
- **The rows:** the overview's track-row text, gap and padding exactly; a 46 px thumbnail (`--row-art`, the only
  dialog-specific size; 0.68 of the row at 1920 × 930, 0.65 at 2560 × 1300), square and centred; `--row-rem` is
  gone. The #1 tile's overlaid text was already the overview's #1 tile's (one component); now pinned by e2e.
- **Cut lines** (owner's data): 3 of 125 at both 1920 × 930 and 2560 × 1300, all names (albums 2, tracks 1, artists
  none); review 11 had 6, review 10 had 1 and 0.
- **Screenshots** (local, not committed): `local/screenshots/m8b-redesign/85-overview--…`, `86`–`88` the three
  dialogs (light and dark), `89-overview-and-<kind>--…` each dialog next to the overview, at 1920 × 930 and
  2560 × 1300, on a fresh database with the owner's export imported (50,000 listens, Europe/Ljubljana; deleted
  afterwards). Script: `local/screens-m8b-review12.cjs`.
- **`/code-review`** of b1862d4..ababb9d (owner reviews 10–12, the dialog's sizing): three findings.
  (1, "important") where the window narrows the columns (1024 px to about 1,340 px) the rows shrink but the
  thumbnail stayed 46 px, 0.92 of a 49.8 px row at 1024 × 768: **fixed** test first (e2e `home.spec.ts` "the top
  25's rows in a 1024 px window" failed with 46 px; `styles/units.test.ts`), `--row-art: clamp(2.5rem, 0.72 ×
  row, 2.875rem)`: 0.72 of the row (the overview's top-track share), at most 46 px, never less than the overview's
  40 px; every size from 1280 × 900 up keeps 46 px (0.72 × 64 px = 46.1 px). Same pattern elsewhere: none (the
  rows' fixed text, 38.6 px of lines, still fits a 49.8 px row). Two nits fixed in docs/design.md: (2) the Modals
  section gave the dialog's 1,277.4 px as a column's width; (3) "below 1024 px (phones)" now says one column:
  tablets and phones. `make check` green (382 web tests, 144 Playwright tests).
- **Split into two PRs** (owner, 2026-12-15): GitHub's "Rebase and merge" handles at most 100 commits, and PR #12
  had 135 (GitHub reported it as "conflicts"; the commits replay onto `main` cleanly). PR #13
  (https://github.com/tilnp/cassetta/pull/13, branch `feat/m8b-homepage-part1`) holds the first 100, up to e7a54ed
  ("docs: owner review 7 done, handoff"; `make check` green on that commit in a clean worktree, 133 Playwright
  tests). PR #12 now targets that branch and shows the remaining commits (owner reviews 8–12, the code review).
- **Done:** the owner rebase-merged PR #13 (2026-12-15); `feat/m8b-homepage` was rebased onto the new `main`
  (`git rebase --onto origin/main e7a54ed`: the remaining 36 commits, the files identical to before) and
  force-pushed with `--force-with-lease` (the owner's go-ahead); PR #12 targets `main` again, rebaseable.
- **Next:** the owner rebase-merges PR #12.
