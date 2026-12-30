# 0005. Frontend stack and view-state model

- **Status:** Accepted; amended 2026-12-25 (see [Amendment](#amendment-2026-12-25-own-bar-charts)) and 2026-12-30
  (see [Amendment](#amendment-2026-12-30-themes))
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
