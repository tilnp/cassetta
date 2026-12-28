# M10: Rewind

Archived from [docs/TODO.md](../TODO.md) on 2026-12-28, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M10 Rewind

Issue: [#33](https://github.com/tilnp/cassetta/issues/33). Planned and approved on 2026-12-25. Two parts, each its own PR; the decisions are in
[ADR-0033](../adr/0033-rewind-computation.md) and [ADR-0034](../adr/0034-rewind-for-guests.md). If something doesn't match the plan, stop and ask. If
part 1 passes 65 commits before group E, stop and propose a further split.

Rules the owner added on 2026-12-26 (they are in the ADRs):

- **Only periods that are over:** a week from the Monday after it, a month from the 1st of the next; a running one is like a future one, for both roles. A year from 25 December as a
  preview up to today, compared with the same dates of the year before; final from 1 January. The landing is the newest available period of the first kind the viewer may open.
- **Upcoming:** `GET /api/rewind` names each open kind's running period with the day it opens, never any data of it; its address refuses as before.
- **64 MiB** for one computation, one at a time.

### Part 1: rules, guest access, computation, API (branch `feat/m10-rewind`)

**Start**

- [x] 0a. These slices, checked against the ADRs and the schema; M9's moved to the history. Test: `TestDocLinksResolve`.
- [x] 0b. ADR-0033 and 0034; ADR-0005, 0012, 0013, 0014, 0015 and 0019 amended, digest, `schema.md`. Same test.

**A. Periods** (`internal/domain/rewind`, `internal/domain/timeframe`)

- [x] 1. Read and write `2025`, `2025-03`, `2025-W14` and `all`; previous and next. `TestPeriod`: week 53, New Year, a day refused; `FuzzPeriod`.
- [x] 2. The span a period is compared with, today included. `TestPreviousSpan`: 31 March, 29 February, 25 December of a leap year, week 53.
- [x] 3. The window a lookback opens. `TestLookbackWindow`: 0, n and "all"; never before the first listen.

**B. Guest access** (`services/settings`, `services/period`, `services/art`, `services/backup`, `internal/api`, `web`)

- [x] 4. The setting `guest_rewind`, filled once from `guest_timeframes`. `TestRewindAccessFromOldKinds`: off stays off, `guest_timeframes`
      unchanged, a second start changes nothing.
- [x] 5. `AuthorizeRewind`. `TestGuestRewindWindow`: one refusal for every reason; an unset or malformed setting fails closed.
- [x] 7. Covers for a guest who has only Rewind. `TestGuestCoverWithRewindOnly`; none when nothing is open. (6 was dropped in planning.)
- [x] 8. How exact a guest's date is. `TestDatePrecision`: day, week, month, none; never finer than what the guest may open.
- [x] 9. `PUT /api/settings/guest-access` and `GET /api/viewer` gain `rewind`. API tests: a 400 per field, 401, CSRF.
- [x] 10. Backup format version 2. `TestRestoreVersion1`: its `guest_rewind` is filled as in slice 4; `TestEverySettingIsDecided`.
- [x] 10b. The way back to 0.3 with the published image: it starts, imports, and `cassetta check` passes. If a step fails, stop and ask. The result
      goes into ADR-0029, `deploy.md` and the CHANGELOG.
- [x] 11. The settings: Rewind's kinds with their lookbacks, the two toggles, the warning; the old group becomes "Overview: calendar periods".
      `GuestAccessCard.test.tsx`.

**C. The computation** (`persistence`, `domain/rewind`, `internal/bench`)

- [x] 12. The history scan. `TestHistory`: equal to a plain recount of random listens; time and memory in `make bench`. If it misses, stop and ask.
- [x] 13. The period scan, all time included. `TestPeriodScan`, and its bench. The same stop.
- [x] 14. The cache and the shared reads serve both services. The tests of `services/stats` stay as they are; `TestCacheSizeOfRewind`.

**D. The cards** (`services/rewind`). Every test covers the numbers, when the card is absent, admin against guest, a hidden and an excluded entity.

- [x] 15. Main card with ± %. `TestMainCardChange`: none for all time, for a previous period that isn't covered, or with 0 plays in it.
- [x] 16. Top artists with share and "with you since", top albums, top tracks. `TestTopCards`.
- [x] 17. Cover wall, with the guest's cap. `TestCoverWall`.
- [x] 18. New discoveries. `TestDiscoveries`: absent for the periods with the first listen and all time; a find needs 5 plays.
- [x] 19. Comebacks. `TestComebacks`.
- [x] 20. Breakdown, with its gates and each month's track. `TestBreakdown`.
- [x] 21. Diversity. `TestDiversity`: never over 100 %.
- [x] 22. Listening clock and weekdays, behind "Listening habits". `TestHabits`.
- [x] 23. Top days and longest streak, behind "Single days". `TestTopDays`.
- [x] 24. On repeat. `TestOnRepeat`.
- [x] 25. Deep dives. `TestDeepDives`.
- [x] 26. Loyal favourites. `TestLoyalFavourites`.
- [x] 27. Climbers and fallers, against the span of slice 2. `TestClimbers`.
- [x] 28. Best duo. `TestBestDuo`.
- [x] 29. Your milestones: plays and listening time. `TestPlayMilestones`: a guest never gets the track.
- [x] 30. Artist, album and track milestones. `TestEntityMilestones`.
- [x] 31. Longest session and biggest binge. `TestSessionAndBinge`.
- [x] 32. Bookends. `TestBookendsAreAdminOnly`: a guest never gets the card, with every setting on and nothing hidden.

**E. The API and warming**

- [x] 33. `GET /api/rewind/{period}`. Tests: 400, 403, 503, the body and log line of a 5xx, no listens, before setup.
- [x] 34. `GET /api/rewind`: the periods and which have listens. `TestRewindPeriodsForGuests`.
- [x] 35. `TestGuestRewindNamesNothingHidden`: random catalogs; no hidden name, id or exact date anywhere in a guest's answer.
- [x] 36. Warm after an import, a sync, a restore, a timezone change and a start. `TestRewindIsWarm`; a shutdown ends it at once.

**F. Finish**

- [x] 37. The bench's numbers in ADR-0013; usage, SECURITY, architecture, CHANGELOG. Test: `TestDocLinksResolve`.
- [x] 37a. Only periods that are over, a year from 25 December as a preview. `TestAvailable`, `TestNewest`, `TestPreviousSpan`, `TestThePreviewChangesFromDayToDay`
      (without new listens), `TestARunningPeriodIsEmpty`, `TestRunningPeriodsAreNotOffered`.
- [x] 37b. The running period of each kind as upcoming, with the day it opens. `TestUpcoming`, `TestUpcomingPeriods`: the admin, a guest, a kind that is off, never data.
- [x] 38. Reviews (`/code-review`, `/security-review`, `bug-reviewer` per area), fixes, the way back again, `make docker-test`,
      `make e2e-browsers`, the PR "M10 Rewind (part 1)" ([#141](https://github.com/tilnp/cassetta/pull/141)), the handoff on the issue.

### Part 2: the page (branch `feat/m10-rewind-ui`)

Every slice is in `web/src/features/rewind` unless it names another place. A period is opened, stepped to and linked only between an offer's `from` and `to` (`GET /api/rewind`), or it is
the offer's upcoming one.

- [x] 39. These slices, checked against what part 1 became: periods that are over, the preview, upcoming periods. Test: `TestDocLinksResolve`.
- [x] 40. Addresses, labels, stepping and switching kinds, always to a period the viewer may open. `periods.test.ts`: 2025-W01, 2026-W01 and 2026-W53 to their month and year; a year's
      preview to its newest month that is over; the landing.
- [x] 41. Route, navigation item and icon, only with a kind of Rewind to open; `/rewind` leads to the landing period. A change of what the viewer may open drops the cached Rewinds.
      `Nav.test.tsx`, `RewindPage.test.tsx`, `viewer.test.tsx`.
- [x] 42. The header: kinds and stepper; sticky on phones, no swipe. The stepper's last entry is the upcoming period, marked. `RewindHeader.test.tsx`.
- [x] 43. The picker's years, with empty ones dimmed but selectable, and the upcoming one last, marked (so in 44 and 45). `PeriodPicker.test.tsx`: keyboard and focus too.
- [x] 44. The picker's months. Same test file.
- [x] 45. The picker's weeks. Same test file.
- [x] 46. The packing function. `pack.test.ts`: main first, no holes, the same result every time, in 4, 2 and 1 columns.
- [x] 47. The collage, its skeleton and the card frame; a preview says up to which day it runs. A test per view state.
- [x] 48. Main card. Slices 48 to 56: a test at every size the card declares.
- [x] 49. Top artists, albums and tracks.
- [x] 50. Cover wall.
- [x] 51. The bar chart and the breakdown.
- [x] 52. Clock and weekdays.
- [x] 53. Discoveries, comebacks, climbers.
- [x] 54. Top days, on repeat, session, binge.
- [x] 55. Deep dives, loyal favourites, duo, diversity.
- [x] 56. The milestone cards and bookends.
- [x] 57. Empty and refused states, with links to the nearest periods that have listens; an upcoming period says when it opens ("This week's Rewind is available on Monday,
      4 January", "December's Rewind is available on 1 January", "Your 2027 Rewind opens on 25 December"). A test per state.
- [x] 58. ← and →. Test: nothing happens in a field, a menu or a dialog.
- [x] 59. The heatmap opens the week or the month, if it is available already (61d: a running one too). `Heatmap.test.tsx`: mouse, touch, keyboard, a guest without access, a running week and month.
- [x] 60. The staggered entrance. Test: none with reduced motion.
- [x] 61. `rewind.spec.ts`: admin and guest, axe, desktop and phones of 390, 360 and 320 px, skeleton against loaded size, three browsers.
- [x] 61a. Decided by the owner on 2026-12-26, like 61b and 61c: a bar whose month or year isn't over (December in a year's preview, the running year in all time) stays, for guests
      too, and is marked "so far". `Breakdown.test.tsx`, `index.test.tsx`.
- [x] 61b. A track and its artist on one line are separated by a dot, not by a comma that reads like a second artist. `Breakdown.test.tsx`, `Milestones.test.tsx`.
- [x] 61c. The heatmap's tooltip gets no third line. An info button at the card's top opens a small popover (click, or hover with a mouse; keyboard and screen reader) that says a click
      on a day opens its Rewind; only where a day can open one. `InfoButton.test.tsx`, `HomePage.test.tsx`, axe in `rewind.spec.ts`.
- [x] 61d. Decided by the owner on 2026-12-26, after looking at the page: a click on a day in a week or month that isn't over opens that upcoming period's page, which says when it is
      available; who gets the week, the month or no link stays as in 59. `periods.test.ts`, `HomePage.test.tsx`, `rewind.spec.ts`.
- [x] 62. Screenshots from made-up data, README, design, usage, CHANGELOG; then the owner looks at the page. Test: `TestDocLinksResolve`.
**What the reviews of part 2 found** (2026-12-26; `/code-review`, two `bug-reviewer`s; `/security-review` found nothing), each with its failing test first:

- [x] 63a. A press inside the picker, or on the info button's text, keeps it open (Safari's too). `PeriodPicker.test.tsx`, `InfoButton.test.tsx`, `rewind.spec.ts`.
- [x] 63b. The picker's year buttons and the stepper keep the focus at an end, so Esc still closes the picker. `PeriodPicker.test.tsx`, `RewindHeader.test.tsx`.
- [x] 63c. Going Back or Forward closes the picker. `PeriodPicker.test.tsx`.
- [x] 63d. `/rewind` left open follows what the viewer may open. `RewindPage.test.tsx`.
- [x] 63e. The heatmap leaves keys with a modifier to the browser. `Heatmap.test.tsx`.
- [x] 63f. A guest without a period with listens isn't told that there are no listens at all. `RewindPage.test.tsx`.
- [x] 63g. The dates of Bookends and On repeat are never cut. `Milestones.test.tsx`, `rewind.spec.ts`.
- [x] 63h. Loyal favourites shows as many covers as fit. `Favourites.test.tsx`, `rewind.spec.ts`.
- [x] 63i. A shortened line has its full text in its `title`. `rewind.spec.ts`.
- [x] 63j. A click on a bar keeps the focus on the chart. `Breakdown.test.tsx`.
- [x] 63k. The names of 9 to 12 years don't touch on a phone. `Breakdown.test.tsx`.
- [x] 63l. Loyal favourites says how many there are, more than ten too: `count` in the API. `TestLoyalFavouritesOfManyEquals`, `Favourites.test.tsx`.
- [x] 63m. Cards that change places don't come in again. `Collage.test.tsx`, `rewind.spec.ts`.
- [x] 63n. "over 99%", not "100%", while something else was played. `dates.test.ts`.
- [x] 63o. A session of listens without a known length is 0 min long, not 1. `dates.test.ts`.
- [x] 63p. The browser test asks for a period before the first listen that is within the guest's reach. `rewind.spec.ts`.

  The re-review of these fixes (a fresh `bug-reviewer`; nothing critical or major):

- [x] 63q. Dropped: Chromium was said to lose the stepper's focus at an end; it doesn't, nor does another browser. The test stays. `rewind.spec.ts`.
- [x] 63r. The info button closes its text with a second press in Safari after a press on the text. `InfoButton.test.tsx`.
- [x] 63s. Back gives the focus from the picker to the title. `PeriodPicker.test.tsx`.
- [x] 63t. The dates and figures of the milestones are whole in the smallest card, and the days of Top days. `rewind.spec.ts`.
- [x] 63u. The browser test of a year before the first listen holds on any date. `rewind.spec.ts`.
- [x] 63v. No card cuts a figure or its title in a system font wider than ours (found by CI on #147). `fit.test.ts`, `rewind.spec.ts`.
- [x] 63w. The layout's browser tests, the overview's too, run once more in a wide font that is the same on every machine, and look for anything cut at every width. `cut.spec.ts`,
  `wide-font.spec.ts`, `home.spec.ts`, `rewind.spec.ts`.
- [x] 63x. A name with nothing under it is level with its cover again (since 63t). `rewind.spec.ts`.
- [x] 63. Reviews, fixes, the way back once more, `make docker-test`, `make e2e-browsers`, the PR "M10 Rewind (part 2)" ([#147](https://github.com/tilnp/cassetta/pull/147)), the handoff.

**The owner's answers of 2026-12-26 and where they are:**

| Answer | Status |
|---|---|
| The hanging backup test (#143) gets its own small PR | done: #144 |
| Bars of a month or year that isn't over stay for everyone, marked "so far", all time's running year too | done: 61a; ADR-0034 |
| Rewind requests wait for each other | accepted: ADR-0033, nothing to build |
| No third line in the heatmap's tooltip; an info button instead | done: 61c |
| A dot between a track and its artist, not a comma | done: 61b |
| Help for the guest-access settings, with the real cards and made-up numbers | done: #148 (below) |
| A day in a running week or month opens the upcoming period's page | done: 61d; ADR-0034 |
| Check A: some milestones have no date for guests | intended, no change: the month isn't open to guests, or isn't over (ADR-0034, "Dates"); an idea for later: [#145](https://github.com/tilnp/cassetta/issues/145) |
| Check B: 2024 has no ± % | intended, no change: the listens begin during 2023 (ADR-0033, "Comparisons") |
| Check C: what "Overview: calendar periods" does | explained, no change; its text joins the help in the settings; off by default or removed: [#146](https://github.com/tilnp/cassetta/issues/146) |

### After part 2: help in the settings (its own small PR)

Decided by the owner on 2026-12-26. A help button beside a guest-access setting opens a modal that explains it, with the real cards filled with made-up numbers as the example (no image files). "Single
days": top days and plays per day. "Listening habits": clock and weekdays. "Activity heatmap": a small heatmap. "Show more (top 25)" and "Overview: calendar periods": text only. Branch `feat/settings-help`:

- [x] H1. These slices, and the ideas for after iteration 3 (below) with what is decided about Connect. Test: `TestDocLinksResolve`.
- [x] H2. The help button and its icon. `HelpButton.test.tsx`: its name, mouse and keyboard, Esc and Close, the focus goes back, a form around it isn't submitted.
- [x] H3. A checkbox with a help button keeps its name and its description. `form.test.tsx`.
- [x] H4. The heatmap's tooltip shows in a modal too, not behind it. `Heatmap.test.tsx`.
- [x] H5. "Single days" and "Listening habits", with Rewind's cards. `GuestAccessCard.test.tsx`: the cards, "Example with made-up numbers", unsaved choices stay.
- [x] H6. "Activity heatmap", "Show more (top 25)" and "Overview: calendar periods". Same test file; the groups keep their names.
- [x] H7. `settings-help.spec.ts`: axe in light and dark, desktop and phone; keyboard only; the tooltip over the modal; nothing cut, in the wide font too. It found the line under
      the heatmap running into the days in a wide font at 320 px: the legend now goes under it there.
- [x] H8. Design, usage, CHANGELOG, the screenshot of the guest access. Test: `TestDocLinksResolve`.
- [x] H8a. Found by `/code-review`: the heatmap's card grew after its skeleton where the legend goes under the streak. `home.spec.ts` at 320 px, and with a long streak up to
      400 px. And an open help closed when the settings arrived: no help until they are there. `GuestAccessCard.test.tsx`.
- [x] H9. `/code-review`, fixes, `make docker-test`, `make e2e-browsers`, the PR ([#148](https://github.com/tilnp/cassetta/pull/148)), the handoff on [#33](https://github.com/tilnp/cassetta/issues/33).

### Cards on Rewind (its own PR)

Planned and approved by the owner on 2026-12-27: the admin chooses which cards Rewind has, for everyone; guest access applies on top, unchanged. The decisions are in
[ADR-0033](../adr/0033-rewind-computation.md#amendment-2026-12-27-the-admin-chooses-the-cards) and [ADR-0034](../adr/0034-rewind-for-guests.md#amendment-2026-12-27-the-admin-chooses-the-cards).
If something doesn't match the plan, stop and ask. Branch `feat/rewind-cards`:

- [x] C1. The release rule: when an rc is required. `docs/releasing.md`, ADR-0032. Test: `TestDocLinksResolve`.
- [x] C2. These slices, the ADRs, the digest, `schema.md`. Same test.

**Server**

- [x] C3. One definition of the cards and the periods each appears on, which Rewind uses. `TestCardsOnTheirPeriods`, `TestCardsAreTheAPIs`.
- [x] C4. One function for what keeps a card, or a part of it, from guests. `TestGate`; the guest tests there are stay unchanged.
- [x] C4a. The way back, early: the published 0.4.0 on a database with `rewind_cards` in it (2026-12-27): it starts, Rewind is the same for the admin and a guest, saving the
  guest access works, a backup works without the setting, `cassetta check` finds nothing, and the setting is unchanged.
- [x] C5. Reading the list of cards that are off. `TestParseSwitchedOff`: unknown ones ignored; null, an object, numbers refused.
- [x] C6. The setting `rewind_cards`, its seed, backup format 3. `TestRestoreVersion2`, `TestEverySettingIsDecided`; a list with an unknown card is backed up.
- [x] C7. Rewind leaves the cards out. `TestSwitchedOffCards`: each one, admin and guest, the rest identical; `TestSwitchingComputesNothing`; a damaged setting is a generic 500.
- [x] C8. `GET /api/settings` and `PUT /api/settings/rewind-cards`. API tests: 400 (unknown, repeated, `main`, a missing or null `off`), 401, CSRF, 503, no value in the body or the log.

**Web**

- [x] C9. The layout check over many sets of cards, at every column count the page uses. `pack.test.ts`.
- [x] C10. Settings › Rewind: groups, checkboxes, Save. `RewindCardsCard.test.tsx`, `SettingsPage.test.tsx`; the cached Rewinds are gone after saving.
- [x] C11. The periods of each card as tags. Same test file.
- [x] C12. What guests get of each card, with a link where a guest switch hides something. Same test file.
- [x] C13. Guest access: a note under "Listening habits" while both of its cards are off. `GuestAccessCard.test.tsx`.
- [x] C14. In the browser: off for the admin and a guest on the next load (`rewind-cards.spec.ts`, a project of its own); axe, nothing cut, skeleton and index; Rewind with very few cards. Then first screenshots.

**Examples**

- [x] C15. A help button per card; the four examples of the guest access shared. `cardExamples.test.tsx`: nothing is rendered before a help is opened.
- [x] C16. The other 19 cards' examples. Same test file: the card with the row's name, no request, no id twice. The bundle grew by 2.3 kB, gzipped (limit: about 20 kB).
- [x] C17. `rewind-settings.spec.ts`: click, tap, keyboard; axe in light and dark, desktop and phone; nothing cut; no request.

**Finish**

- [x] C18. Design, usage, architecture, CHANGELOG. Test: `TestDocLinksResolve`.
- [x] C19. The way back to 0.4 in full, with the published image, in both directions (2026-12-27): all checks passed (ADR-0029, `deploy.md`, CHANGELOG).
- [x] C20. `/code-review`, `/security-review`, `bug-reviewer`; fixes. A second `bug-reviewer`, as one fix concerned what guests see. Result in [#33](https://github.com/tilnp/cassetta/issues/33); left: [#155](https://github.com/tilnp/cassetta/issues/155).
- [x] C20a. What Settings says guests get of "On repeat" (owner, 2026-12-27): "the week only if guests may open it", never less than they see. Tests: `TestOnRepeatAsTheSettingsSayIt`,
  `TestNoExactDayWithoutSingleDays`.
- [x] C21. `make check`, `make docker-test`, `make e2e-browsers`, screenshots; the owner's OK (2026-12-27). Left: [#156](https://github.com/tilnp/cassetta/issues/156), a test of the overview that failed once.
- [x] C22. The PR ([#157](https://github.com/tilnp/cassetta/pull/157)), the handoff on [#33](https://github.com/tilnp/cassetta/issues/33).

### The running week or month, and the Cover wall first (its own PR)

Planned and approved by the owner on 2026-12-27: guests read the week or month that is still running ([ADR-0034](../adr/0034-rewind-for-guests.md#amendment-2026-12-27-the-week-or-month-that-is-still-running)),
and the Cover wall comes before Top artists. Branch `feat/rewind-running-month`:

- [x] D1. These slices, the ADR, the digest, `SECURITY.md`. Test: `TestDocLinksResolve`.
- [x] D2. The rule in `date.go`. `TestDatePrecision`, `TestDateIsNeverFinerThanWhatIsOpen`, `TestDateOfWeek`, `TestGuestsReadTheRunningPeriod`.
- [x] D3. `RewindDate` in the spec, CHANGELOG.
- [x] D4. The Cover wall first in the API's list of cards. `TestSpecRewindCardsAreTheDomains`, `TestSetRewindCardsThroughTheAPI`.
- [x] D5. The Cover wall first on Rewind, in its loading layout (now the first five of `CARDS`) and in Settings. `pack.test.ts`, `RewindCardsCard.test.tsx`, `skeleton.spec.ts`; CHANGELOG.
- [x] D6. The README's two pictures of Rewind.
- [x] D6a. The rule after the first reviews (owner, 2026-12-27): the running week where weeks are open, else the running month where months are. The ADR first, then `date.go`:
  `TestDateInTheRunningWeek`, `TestDateIsNeverFinerThanWhatIsOpen`, `TestExactDaysOfTheRunningWeek`, `TestGuestsReadTheRunningPeriod`.
- [x] D6b. What Settings says of "On repeat", the help of "Single days", the spec, `usage.md`. `TestOnRepeatAsTheSettingsSayIt`, `RewindCardsCard.test.tsx`, `GuestAccessCard.test.tsx`.
- [x] D7. `/code-review`, `/security-review`, `bug-reviewer` before and after D6a; fixes. Result in [#33](https://github.com/tilnp/cassetta/issues/33).
- [x] D8. `make docker-test`, `make e2e-browsers`, the PR ([#158](https://github.com/tilnp/cassetta/pull/158)), the handoff on [#33](https://github.com/tilnp/cassetta/issues/33).
