# 0005. Frontend stack and view-state model

- **Status:** Accepted; amended 2026-12-25 (see [Amendment](#amendment-2026-12-25-own-bar-charts)), 2026-12-30
  (see [Amendment](#amendment-2026-12-30-themes)) and 2026-12-31 (see
  [Amendment](#amendment-2026-12-31-unsaved-changes-and-the-router))
- **Date:** 2026-12-04

## Context

The UI is a dashboard: many independent panels, each loading its own data, viewed by an admin and by guests,
on desktop and phone. Loading placeholders that don't match the final layout make the page jump, and views that
forget an error or empty state show blank boxes.

## Decision

- React 19, Vite, TypeScript in strict mode (plus `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`),
  Tailwind with design tokens as CSS variables (themes swap the variables).
- Server state with TanStack Query; API calls through the generated `openapi-fetch` client (ADR-0004).
- Charts with Recharts where a chart is needed; the heatmap is custom.
- **Every view handles eight states:** idle, loading, success, empty, error, not-found, unauthorized, offline.
  Shared components render each state, so a view cannot leave one out.
- **Skeletons are the real layout components in a loading mode**, not separate drawings. They take the same space
  as the loaded view, including the number of items (e.g. a timeframe picker renders as many placeholder buttons as
  it will have real ones). A Playwright test compares skeleton and loaded bounding boxes (M8).
- Accessibility baseline: semantic landmarks and headings, full keyboard navigation with visible focus, `aria-live`
  for async status, reduced-motion support, WCAG AA contrast. ESLint `jsx-a11y` (strict) and axe in Playwright.
- Tests: Vitest + Testing Library + MSW for components (one test per view state); Playwright + `@axe-core/playwright`
  for flows.

## Consequences

- More up-front component work (state wrappers, skeleton modes) in M8; less layout jump and fewer blank states.
- Node 24 is needed for the web build (`engines` in `web/package.json`).

## Amendment (2026-12-25): own bar charts

Owner decision for M10 (ADR-0033). Rewind's charts are bars only (days, months, years, hours, weekdays), so they are components of our own, like the
heatmap, and Recharts isn't added. Each value can be reached and read with the keyboard and by a screen reader. A chart that needs more than bars
is a new decision.

## Amendment (2026-12-30): themes

Themes swap the token variables, as decided above; ADR-0035 says which themes there are and how. Colours are written down only in the stylesheet's tokens and in `web/src/theme/`; a test
refuses them anywhere else. Every theme meets the contrast pairs of `docs/design.md`.

## Amendment (2026-12-31): unsaved changes, and the router

Owner decision for [#192](https://github.com/tilnp/cassetta/issues/192). A settings form with unsaved changes was lost without a word when its page was left.

**One guard asks first** (`web/src/unsaved/`): for links, keyboard shortcuts, Back and Forward, signing out by hand, and closing the theme editor. Closing or reloading the tab asks with the browser's own dialog (`beforeunload`),
with a listener that is there only while something is unsaved.

- **"Stay" has the focus,** and Esc stays too. It leaves the address, the form and the focus as they were. "Discard changes" goes on.
- **Forms report through `useChoices`,** where a value equal to the stored one is no change. The theme editor has a draft of its own and reports to the same place; an imported theme is unsaved as it is. The current password alone doesn't count: password managers fill it in by themselves.
- **What the app does itself never asks:** a redirect, or a session that has ended. Every redirect of the app replaces the address, and nothing a person does to get to another page does; a test checks the redirects.
- **While a save runs,** leaving waits for it, at most 300 ms without a word. Then the dialog says that the changes are being saved, offers "Leave anyway", and goes on by itself once they are saved. If the save fails, it says so and asks as usual.
  If something was changed again since, it asks at once, and says that only that isn't saved: it never claims to discard a save that is running.
- **One form per page.** No page has two that can have unsaved changes. One that gets a second needs a rule first: all of them count, and unsaved changes in one come before a save that runs in the other.
- **Not covered:** the setup page, a file chosen for an import or a restore, and uploads, which have rules of their own (ADR-0036).

**The router is React Router's data router** (`createBrowserRouter`), because only that one can hold a navigation back (`useBlocker`). It has one route, with the app's routes in it as before; loaders and actions stay unused, since TanStack
Query has the server state.

- It costs about 18 kB of compressed JavaScript, 12 % more.
- It catches a page that crashes. Our own page shows then, with no details of the error; before, the screen went blank.
- Back can only be undone after the browser has changed the address, so that changes for a moment. Entries that the router didn't make can't be held back. So nothing in the app adds one: the skip link only moves the focus.
