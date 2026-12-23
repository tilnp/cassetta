# M8a: app shell, auth, setup, import, admin settings

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M8 Frontend, iteration 1

Split in two (2026-12-12), each with its own branch and PR, because the whole milestone doesn't fit one session:
**M8a** app shell, auth, setup, import and the admin settings UI (`feat/m8a-shell-admin`); **M8b** the homepage:
timeframe picker, heatmap, totals and streaks, top lists (`feat/m8b-homepage`, from main once M8a is merged).

Every slice starts with its tests: component tests for each view state (Vitest + MSW), plus the skeleton geometry
check for a view and the named Playwright flow, then the implementation until green. README and docs change in the
same commit. Done for every slice: its named tests pass and `make check` is green.

Re-checked against ADR-0004/0005/0015/0018/0020/0025 and the spec (2026-12-12): there is no API to change the LB
user before M9, so the settings page shows it read-only; guests can't read `GET /api/settings`, so M8b needs a way
for a guest to learn the timeframe kinds it may use (spec first, below). The CSP (`style-src 'self'`) forbids inline
`<style>` and `style="…"` markup: styles come from the bundled CSS only (React's `style` prop sets CSSOM properties,
which the CSP allows). Playwright tests share one server and data directory, so the flows that change global state
(setup, import, sync) run in a fixed order as Playwright projects with dependencies.

### M8a App shell, auth, setup, import, admin settings

- [x] 1. Generated API client: `openapi-typescript` writes `web/src/api/schema.d.ts` from `docs/api/openapi.yaml`
      (`npm run gen:api`, also from `make gen`); `openapi-fetch` client sends `X-Cassetta-CSRF: 1` on every
      mutation. Tests: a typed `GET /api/session` against MSW; a POST carries the CSRF header, a GET doesn't; the
      checked-in schema equals a fresh generation (so `make check` fails when it is stale). openapi-typescript
      7.13 declares a TypeScript 5 peer; `overrides` in `web/package.json` gives it the project's TypeScript 6,
      which it runs on without error (the staleness test checks every output)
- [x] 2. TanStack Query setup and error mapping: `viewStateOf(error)` maps 401 → unauthorized, 404 → not-found, a
      network failure → offline, 409 → busy, 5xx → error with the problem's `requestId`, other 4xx → error; no retry
      on a 4xx. A test per mapping and one for the retry rule
- [x] 3. Theme tokens and the app shell: Tailwind 4, tokens as CSS variables (light and dark from
      `prefers-color-scheme`); header, nav, main landmarks and a skip link. Tests: the landmarks render; every
      Tailwind color token resolves to a `--color-*` variable defined for both schemes
- [x] 4. Router (`react-router`): `/`, `/login`, `/setup`, `/import`, `/settings`; an unknown route → the not-found
      page. Tests: each route renders its page; an unknown one renders not-found with a link home
- [x] 5. View-state components (idle, loading, success, empty, error, not-found, unauthorized, offline; busy as an
      error variant). A test per state: its text and, where it has one, its retry or sign-in action; the error shows
      the request id
- [x] 6. Login page (success, 401, 429 with Retry-After, 503) and logout; the nav shows admin links only to the
      admin. Tests: each outcome's message; logout returns to the guest view; admin pages send a guest to sign in
- [x] 7. First-run setup (LB username): the admin is sent to `/setup` until `GET /api/setup` is complete; 400 shows
      the field error, 409 (already done) goes home. Tests: each outcome. Playwright (`first-run` project, runs
      first): fresh start → sign in → setup → the empty homepage. The homepage is a placeholder until M8b: totals
      for all time, or the empty state with links to import and settings
- [x] 8. Admin settings page, LB user (read-only; changing it is M9) and the page's skeleton. Tests: loading
      (skeleton), success, error, unauthorized
- [x] 9. Skeleton geometry harness (Playwright): with the API held back, every `[data-skeleton]` element's bounding
      box equals the loaded element's of the same name; the settings page is its first case
- [x] 10. Admin settings: sync status (the latest runs incl. `skipped` and failed with their error class, a
      reconciliation mismatch flagged, `lbBehind` shown as info) and manual trigger (incremental or full; 409 and
      429 with Retry-After shown; a running sync polled until it ends). Tests: each run state, each trigger outcome
- [x] 11. Admin settings: sync schedule (off or every 1, 2, 3, 4, 6, 8, 12, 24 h; a 400 shows the field error).
      Tests: save, the field error
- [x] 12. Admin settings: timezone (a zone from the browser's list; 202 → "rebuilding" polled until ok or failed;
      409 while another job runs; 400 `ianaZone`). Tests: each outcome
- [x] 13. Admin settings: guest-visible timeframes (checkboxes in `TimeframeKind` order; none = guests see no
      statistics, said so). Tests: save, the empty-list notice
- [x] 14. Export import page: upload with progress (XHR: fetch has no upload progress), the report (inserted,
      duplicates, rejections per reason), errors (over 1 GiB refused before upload, 413, 415/400 `zip`, `archive`,
      `export`, 409 busy, 429, the `username-mismatch` problem with a confirm-and-retry). Tests: each outcome.
      Playwright (`import` project, after `first-run`): import an export of the fake LB user's listens → the
      homepage shows them
- [x] 15. Playwright (after the `import` project): the manual full sync from the settings page end to end against
      the fake ListenBrainz server (replaces the API-only sync test): the run shows OK, 3 fetched, 0 new (the import
      stored the same listens), reconciled 3 = 3
- [x] 16. Playwright: the error, empty and not-found pages (a 5xx shows the request id; offline)
- [x] 17. Playwright: keyboard navigation (skip link, tab order, visible focus) and axe on every M8a page, light and
      dark; reduced motion turns off transitions

### Review (M8a, 2026-12-13)

- **`/code-review`** of the branch diff: 5 findings, each fixed test first in its own commit:
  1. a stale admin session (ended by the server) couldn't sign in again: a 401 on any query or mutation now sets the
     cached session to guest (`staleSession.test.tsx`);
  2. leaving the import page during an upload kept it running and its answer dragged the admin back to
     `/import?job=N`: the page aborts the upload on unmount;
  3. a failed sign-out said nothing: the nav shows "Couldn't sign out: …";
  4. a tab or newline in `?next=` passed the prefix check (`/\t/evil.example` parses as `//evil.example`):
     `safeNext` parses the target and keeps it only if it is same-origin;
  5. a 200 whose body isn't JSON (a proxy's HTML page) showed as offline and was retried: only a request without
     an answer is a `NetworkError`.

  Where else: the other mutations use per-call `mutate` callbacks, which TanStack doesn't run after unmount, and
  every other form shows its errors.
- **`/security-review`:** no finding. One hardening applied anyway (test first): a next path that starts with two
  slashes after dot segments (`/.//evil.example`) goes home; react-router already normalised it, so not exploitable.
- **`make docker-test`:** passed (the image now carries the web bundle). **`make check`:** green on every push.
- **Screenshots** on the owner's real export (50,000 plays) with the release binary: 74 PNGs in
  `local/screenshots/` (not committed): every M8a page in light and dark, desktop and mobile, plus loading, empty,
  error, offline and the import's upload states.

### Handoff (M8a, 2026-12-13)

- **Done:** slices 1 to 17 and the review above. The web app has the shell, sign-in and sign-out, first-run setup,
  the import page (upload progress, report, every error), and the settings page (LB user read-only, sync status and
  trigger, schedule, timezone with its rebuild, guest timeframes); the homepage shows the all-time totals until M8b.
  Every view state is handled; skeletons are the real layout (Playwright geometry check); axe passes on every page
  in both schemes.
- **Checks:** `make check` green (166 web tests, 24 Playwright tests); `make docker-test` passed.
- **PR:** https://github.com/tilnp/cassetta/pull/11 (open, waiting for the owner's review).
- **Next:** the owner reviews PR #11. M8b (homepage) from main after the merge, starting with `GET /api/viewer`
  (above).
- **Open:** none.

### Restyle (owner, 2026-12-13, PR #11)

The owner asked for the UI to be reworked before the merge: the reference app's layout (vertical sidebar, page
structure) in Cassetta's own style. [docs/design.md](../design.md) is the design, approved with the owner's changes
(navigation of at most five items, the same on the rail and the phone's bottom bar; sign in and out only in
Settings; Settings for guests with their display preference; Import under Settings → Data; the header holds the
logo, the navigation is its own landmark). Only iteration-1 parts are built; the rest stays in the design doc.

- [x] R1. `docs/design.md` with the owner's changes, and these slices
- [x] R2. Tokens: the new palette as `light-dark()` pairs, the root's `color-scheme` choosing one (`light dark`, or
      `light`/`dark` from `data-scheme`); `accent-soft` added; radius and float-shadow tokens. Tests: the token test
      reads each pair and checks every text pair (incl. `fg` and `accent` on `accent-soft`) in both schemes; axe
      in both schemes stays green
- [x] R3. Display preference: `src/theme.ts` reads and stores System/Light/Dark in `localStorage`, an unknown stored
      value is System, applying sets or clears `data-scheme` on the root as the app starts. Tests: read, write,
      apply, the invalid value
- [x] R4. Icons (`src/components/icons.tsx`, inline SVG, square caps): cassette, bars, sliders, tray-in, sun, moon,
      half-disc, alert, chevron-left. Test: every icon is an `aria-hidden` SVG in `currentColor`
- [x] R5. Navigation items and Settings for everyone (one slice: the nav can only drop sign-in once Settings has
      it): `/settings` is public; a guest sees Appearance (System/Light/Dark) and "Are you the owner? Sign in" and
      never requests `/api/settings`; the admin sees Appearance, the admin sections, Data (a link to Import) and
      Account (Sign out, its failure shown there). The navigation holds Home and Settings for everyone; Sign in, Sign
      out and Import leave it; Settings is active under `/import`. Tests: the guest's sections and requests; the
      admin's; the theme choice applies and persists; sign out and its failure; a 401 turns the page into the
      guest's; the navigation's items and active item; Playwright flows moved to Settings (auth, first-run, import,
      tab order, keyboard sign in and out, axe on the guest's settings)
- [x] R6. Shell visuals: `header` (banner) with the brand mark, `nav "Main"` as the rail (≥ 768 px) and the bottom
      bar on phones, icon tiles with their names as tooltips (captions on phones), the active bar. Tests: the
      landmarks (the banner holds the brand mark link, the navigation is separate); each item has its icon and
      name; Playwright: on a phone viewport the bottom bar is the `Main` navigation and stays in view
- [x] R7. Settings section index: sticky anchor links on the left (≥ 1024 px), a row of links on phones; every
      section has an `id`. Tests: the index lists exactly the viewer's sections and each link targets its section
- [x] R8. Components: buttons (primary, secondary, ghost, danger), inputs, cards, page header, view states (empty
      with icon and buttons, error with the request id chip, offline and busy in `warning` tone). Tests: the existing
      view-state and form tests stay green; the skeleton geometry check passes
- [x] R9. Pages: sign-in and setup as a centred card; Import under Settings (a "Settings / Data" back link, the
      dropzone, the progress bar); Home's stat tiles and its empty states (the admin's import and sync as buttons; a
      guest without statistics gets one empty state). Tests: the back link; the existing page tests
- [x] R10. Playwright: axe on every page in the phone viewport too, both schemes; every existing flow green
- [x] R11. Screenshots in `local/screenshots/restyle/` (not committed): admin and guest, desktop and phone, light
      and dark

#### Handoff (restyle, 2026-12-13)

- **Done:** R1 to R11. The design is `docs/design.md`; the app has the new palette (`light-dark()` tokens, the
  viewer's System/Light/Dark choice kept in the browser), its own icons, the rail (desktop) and bottom bar (phone)
  with Home and Settings, Settings for everyone (a guest: Appearance and a sign-in link; the admin: every section,
  Data with the import, Account with sign out, a sticky section index), and the restyled components and pages.
  Sign in and out left the navigation; `/settings` is no longer admin-only (the server still guards every admin
  call). The admin's sections now stack in one column with Sync last (its run history has no fixed length).
- **Checks:** `make check` green on every push (207 web tests, 37 Playwright tests, axe at desktop and phone widths
  in both schemes).
- **Screenshots:** 84 PNGs in `local/screenshots/restyle/`, the earlier set (01 to 20) on a fresh install, then the
  owner's real export (50,000 listens imported), plus 21 the guest's settings, 22 a guest when no timeframe is
  public and 23 the settings index (desktop).
- **PR:** #11, the same branch; its description doesn't mention the restyle yet.
- **Next:** the owner reviews the restyle on PR #11. Not done in this session: `/code-review` of the restyle
  commits, and updating the PR description.
- **Open:** none.

### Owner review (2026-12-13, PR #11)

The owner asked for three changes on the branch before the merge: the import inside Settings › Data, the request
id only for the admin, and clearer guest access (one control per timeframe kind, a guest heatmap toggle, a minimum
span for a guest's custom range), enforced server-side and exposed through `GET /api/viewer` for M8b. ADR-0012,
ADR-0014 and ADR-0015 are amended (2026-12-13). Each slice: its tests first, then the code, then `make check`.

- [x] O1. `timeframe.Spec.ShorterThanAMonth`: a custom range is shorter than a month when its last day comes before
      the day before the same day of the next month (that month's last day when it has no such day: from Jan 31
      the range must reach Feb 27, Feb 28 in a leap year). Test: the boundaries (Jan 1–30 short, Jan 1–31 not;
      Mar 14–Apr 12 short, Apr 13 not; Jan 31 in a common and a leap year; December into the next year; a start in
      9999-12 is always short); no other kind is ever short
- [x] O2. `SettingsStore.SetSettings`: several settings in one transaction. Tests (sqlite): both stored; a value
      that isn't JSON stores neither
- [x] O3. `period.Authorize` takes the parsed `timeframe.Spec`: a guest's custom range shorter than a month is
      `errs.ErrForbidden` (403); the admin's isn't. Tests: period (guest short, guest a month, admin short); stats
      (a guest's short custom range reads nothing); API (403 problem)
- [x] O4. The setting `guest_heatmap` (JSON bool, seeded `false`) and `period.AuthorizeHeatmap`: a guest without it
      gets 403 from `GET /api/stats/heatmap`, fail closed when it is unset or malformed; the admin always may.
      Tests: seed (default, kept), period (each case), stats (refused before anything is read), API (403)
- [x] O5. Spec first: `Settings.guestAccess {timeframes, heatmap}` replaces `guestTimeframes`, and
      `PUT /api/settings/guest-access` replaces `PUT /api/settings/guest-timeframes`, both settings stored in one
      transaction (O2). Tests: service (admin only, validation paths `/timeframes/N` and `/heatmap`, both stored,
      returned in canonical order), API (200, 400, 401 by the guard test), web schema regenerated and the card
      saving the new body
- [x] O6. Spec first: `GET /api/viewer` (security `[{}, {session: []}]`): `{timeframes, heatmap,
      customRangeMinimumMonths}`, the admin every kind, the heatmap and 0, a guest the settings and 1; no admin
      setting in it. Tests: service (each role, fail closed), API (guest, admin, 500 on an unreadable setting),
      the spec lint's mixed-operation list
- [x] O7. Web: the error view shows the request id only to the admin; a guest (or a session not known yet) sees
      the generic message alone. Tests: ViewState (guest, admin), Playwright's 5xx case as the admin and a guest
- [x] O8. Web: the guest access section: one checkbox per kind in the order all time, year, month, week, day, last
      7 / 30 / 365 days, custom range, each with its name; a hint on day, week and last 7 days that they reveal
      daily habits, on custom range that a guest's spans at least a month; a separate heatmap checkbox ("shows
      plays per day"); one save. Tests: order and hints, the saved body, the empty-list notice, a failure
- [x] O9. Web: the import inside Settings › Data (the settings page with its section index, Data marked when the
      address names it); `/import` redirects to `/settings#data`, keeping `?job=`. Tests: the Data section holds
      the upload form and follows `?job=`, the index marks Data for `#data`; `/import` and `/import?job=7`
      redirect; a guest at `/import` goes to sign in; Playwright's import flow from Settings › Data
- [x] O10. M8b notes (below): listening time, the all-time extras and what M7's API lacks for them
- [x] O12. Security review finding: a guest's custom range counts only up to today in the configured zone, so one
      that runs into the future (today alone) is 403 (`timeframe.Spec.UpTo`, `period.Authorize` takes today; test:
      `TestUpToCapsACustomRangeAtToday`, `TestAuthorizeGuestCustomRangeCountsUpToToday`,
      `TestGuestCustomRangeCountsUpToToday`)
- [x] O11. `/code-review` of the restyle and these commits, each finding fixed test first; the PR description
      updated

#### Review (owner review and restyle, 2026-12-13)

- **`/code-review`** of every commit since M8a was marked done (the restyle and O1–O10): 4 findings.
  1. An admin who signed in before setup couldn't sign out: sign-out lives only in Settings, which the setup gate
     sent to `/setup`. Settings now stays open before setup; signing in goes to setup while it isn't done (the
     first-run Playwright flow caught that follow-up).
  2. The guest's Sign in link on Settings dropped `?job=N#data`, so a followed import was lost after signing in.
     It keeps the query and hash now. Where else: the unauthorized view's link had the same bug and is fixed too;
     `RequireAdmin`'s routes (`/setup`, `/import`) carry no hash.
  3. A comment on `useIsAdmin` named the wrong caller (fixed).
  4. Streaks reveal day-level facts with the guest heatmap off. That is the owner's decision: open question 35,
     named in ADR-0014's known limits.
- **`/security-review`:** 1 finding, fixed test first (O12). A guest's custom range from today to a month ahead
  passed the one-month minimum but held only today's plays. The span now counts only up to today. The related
  case, a month-long range with only one day of plays (before the first listen, or across a gap), works like a
  month kind does; it is named under open question 34. Found sound: `Authorize`/`AuthorizeHeatmap` fail closed and
  run before any statistic is read; `PUT /api/settings/guest-access` is admin-only and checked again in the
  service; `GET /api/viewer` holds only what the viewer may use; `safeNext`; the `/import` redirect; no unsafe
  HTML.
- **`make check`:** green on every push (219 web tests, 36 Playwright tests).

#### Handoff (owner review, 2026-12-13)

- **Done:** O1 to O12.
  - **Guest access:** one checkbox per timeframe kind, with hints on day, week and the last 7 days, plus a separate
    activity-heatmap toggle (off by default). Both are stored in one write (`PUT /api/settings/guest-access`, which
    replaces `guest-timeframes`).
  - **Custom range for guests:** off by default. When on, it must span a month up to today, enforced in
    `services/period`.
  - **`GET /api/viewer`:** tells the frontend what the viewer may use.
  - **Request id:** shown only to the admin.
  - **Import:** now Settings › Data, with the section index and Data marked; `/import` redirects there.
  - **Docs:** ADR-0012, 0014 and 0015 amended. The M8b notes record listening time and the all-time extras.
- **Checks:** `make check` green (219 web tests, 36 Playwright tests).
- **PR:** https://github.com/tilnp/cassetta/pull/11, with its description updated.
- **Next:** the owner reviews PR #11; M8b from main after the merge.
- **Open:**
  - Questions 34 (custom-range differencing and sparse ranges), 35 (streaks and days active vs the heatmap
    setting) and 36 (average daily plays per calendar day or per active day).
  - The owner's note on what looked wrong in the old guest access settings came as an empty placeholder, so
    only the listed changes were made.

### Owner decisions on questions 34 to 36 (2026-12-13, PR #11)

The owner answered open questions 34 to 36 on PR #11. They are recorded in ADR-0012, ADR-0014 and the M8b notes
(first commit), then built test first.

- [x] O13. Docs: ADR-0014's amendment (a guest's custom range is whole calendar months; streak dates follow the
      heatmap setting, counts always shown; average daily plays), ADR-0012's, the digest, these slices, the M8b
      notes; questions 34 to 36 settled
- [x] O14. `timeframe.Spec.WholeMonths`: a custom range whose first day is a month's 1st and whose last day is a
      month's last day. Test: one month, several, across a year, February in a common and a leap year; a day
      short or over at either end is not; no other kind is
- [x] O15. `period.Authorize`: a guest's custom range must be whole months (403 otherwise, before anything is read);
      it replaces the one-month minimum and the cap at today (`ShorterThanAMonth`, `UpTo` and `Authorize`'s today
      removed). Tests (period, stats): whole months read, a mid-month start or end refused, the admin any range;
      a range into the future from the 1st is read like the month kind
- [x] O16. Spec first: `Viewer.customRangeWholeMonths` (true for a guest, false for the admin) replaces
      `customRangeMinimumMonths`; the settings hint "A guest's range covers whole calendar months.". Tests: the
      viewer service and handler; the guest access card
- [x] O17. Spec first: a guest's streaks without `guest_heatmap` have their lengths and null `first`/`last`
      (`stats.Streaks` asks `period.AuthorizeHeatmap`; any other error fails closed). Tests (stats, api): a guest
      with the heatmap off gets lengths without dates, with it on the dates; the admin always the dates; an unset
      `guest_heatmap` is an error for a guest
- [x] O18. `make check`, the PR description updated, the handoff

#### Handoff (owner decisions, 2026-12-13)

- **Done:** O13 to O18.
  - **Custom ranges:** a guest's custom range must be whole calendar months, enforced in `services/period`. This
    replaces the one-month minimum and its cap at today, which are removed.
  - **`GET /api/viewer`:** answers `customRangeWholeMonths`, true for a guest.
  - **Settings hint:** "A guest's range covers whole calendar months."
  - **Streaks:** a guest's have their lengths and null dates while `guest_heatmap` is off.
  - **Average daily plays:** recorded for M8b in ADR-0014 and the M8b notes.
- **`/security-review`** of these commits (87be253..ac6c4ee): no finding. Checked:
  - `WholeMonths`' edges (year 9999, `from` after `to`, Parse's bounds);
  - every stats operation passing `Authorize` before any read;
  - streak dates zeroed per request after the cache lookup, so a guest never gets an admin's cached dates;
  - fail-closed settings;
  - `GET /api/viewer` holding only what the viewer may use.
- **Checks:** `make check` green on every push.
- **PR:** https://github.com/tilnp/cassetta/pull/11, with its description updated.
- **Next:** the owner reviews PR #11; M8b from main after the merge.
- **Open:** none. The owner confirmed question 36's reading on 2026-12-13: the current period is divided by its days
  up to and including today, a past one by all its days.
