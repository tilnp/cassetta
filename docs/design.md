# Design

How Cassetta looks and behaves: layout, navigation, components, tokens. It covers features that come later
(search, Rewind, editing, cover art, themes) so the layout has room for them, but only what a milestone ships is
built; everything marked with a milestone below exists in this document until then.

ADR-0005 still rules: every view handles its eight states, skeletons are the real layout in a loading mode, WCAG AA
contrast, full keyboard use, reduced motion. The CSP (`style-src 'self'`) means every style comes from the bundled
CSS; no inline `<style>` or `style="…"` markup (React's `style` prop sets CSSOM properties, which is allowed).

## Principles

1. **Data first.** The numbers are the content: tabular figures everywhere, quiet chrome, no decoration that
   competes with a chart.
2. **Square-rounded, not pill.** Small radii (4–14 px) on every shape; nothing is fully round except avatars and the
   heatmap legend dots. It reads as a tool, and it matches the cassette's rectangular shapes.
3. **Borders over shadows.** Surfaces separate by one step of tone plus a 1 px border. Shadows only on what floats
   (modals, popovers, the search palette).
4. **One accent, used sparingly.** The accent marks the current place (active nav, active timeframe, rank 1) and the
   primary action. A second hue, `edit`, belongs to the admin's editing mode only, so it can never be mistaken for a
   selection.
5. **Nothing dead.** A feature that isn't built has no link, no disabled icon, no "coming soon".

## Layout

### Desktop and tablet (≥ 768 px)

```
┌──────┬────────────────────────────────────────────────────────────┐
│  ▣   │ ← header (banner): the brand mark                          │
├──────┤          ┌──────── content, max 75 rem, centred ────────┐  │
│      │          │ h1 · page actions                            │  │
│      │          │                                              │  │
│  ⌕   │          │ page body                                    │  │
│      │          │                                              │  │
│  ▥   │          │                                              │  │
│  ⏪  │          │                                              │  │
│  ☰   │          │                                              │  │
│      │          │                                              │  │
│      │          └──────────────────────────────────────────────┘  │
│      │          version · small footer                            │
│  ⚙   │                                                            │
└──────┴────────────────────────────────────────────────────────────┘
 64 px: header above, navigation "Main" below
```

- **Rail:** a fixed vertical column, 64 px wide, full height, `surface` tone with a 1 px `border` on its right edge.
  Its top 64 px are the page's `header` (`banner` landmark), which holds only the brand mark (a link home); the rest
  is the `nav` landmark named "Main".
- **Two zones in the navigation:** the **primary group** centred vertically, the **utility group** (Settings) pinned
  to the bottom. Items are 40 × 40 px tiles, 8 px apart. Search (when it exists) sits above Home with 24 px between
  them, so it reads as a tool rather than a place.
- **Content:** to the right of the rail, centred, `max-width: 75rem`, padding 32 px (24 px at 768–1023 px). Each
  page starts with its `h1` row: the title left, page actions right.
- **Footer:** the version, 12 px `muted`, under the content (the `contentinfo` landmark).

### Phone (< 768 px)

- The `header` becomes a 48 px top bar with the brand mark and the word "Cassetta".
- The navigation becomes a **bottom bar**: 56 px plus the safe-area inset, `surface` with a top border, the same
  items in the same order (Search, Home, Rewind, Admin, Settings) as icon-over-label tiles, labels 11 px (touch has
  no hover tooltips). The items share the width equally, so hidden items leave no gaps.
- Content padding is 16 px, plus the bar's height at the bottom so nothing hides behind it.

Why a bottom bar and not a drawer: the items are one tap away on desktop and should stay one tap away on a phone,
within thumb reach.

## Navigation

### Items

| Zone | Item | Admin | Guest | Icon (see Icons) | Route | When |
|---|---|---|---|---|---|---|
| primary | Search | always | never (admin only, ADR-0027) | magnifier | opens the palette (no route) | iteration 3 |
| primary | Home | always | always | bars | `/` | M8a |
| primary | Rewind | always | only if the guest access periods include one Rewind offers | rewind | `/rewind` | M10 |
| primary | Admin (the admin panel and edit tray) | always | never | stack | `/admin` | M11 |
| utility | Settings | always | always (display preferences and sign-in only) | sliders | `/settings` | M8a |

Iteration 1 therefore renders Home and Settings, for everyone. A guest's navigation is never more than Home,
Rewind (when allowed) and Settings: a guest sees statistics only on the overview and Rewind, and any other page
with statistics (search, artist or album pages) is admin-only (ADR-0012 amendment 2026-12-13).

### Rules

- **Five items at most.** The bottom bar has room for five, and the rail shows the same list, so the navigation never
  holds more than five items. A future feature gets a place inside an existing page (as Import lives in Settings →
  Data, and edit mode in the admin panel); taking a sixth slot needs an owner decision that drops or merges another
  one. There is no "More" menu.
- **Not-yet-built items are not rendered.** No disabled tile, no placeholder: an item appears in the milestone that
  ships its route, in the same change.
- **Hidden items leave no gaps.** An item the viewer may not use isn't in the DOM; the primary group stays centred
  around what's left, and the bottom bar shares its width among what's left.
- **Visibility comes from the server.** Whether a guest sees Rewind comes from `GET /api/viewer` (what the current
  viewer may use: timeframe kinds, the heatmap, and from M10 Rewind), never from guessing on the client. Admin-only
  items (Search, Admin) depend on the session's role; the viewer answer has no search field. Items that depend on the
  viewer render once it has answered (it's fetched with the session at startup); until then the rail shows the items
  every viewer has.
- **Sign in and sign out live only in Settings** (the admin session lasts up to 30 days, so signing in is rare). The
  navigation never shows them.
- **Labels:** every tile has its name as text. On desktop the text is visually a tooltip to the right of the rail,
  shown on hover and on keyboard focus; it stays in the accessibility tree either way. On phones it's the visible
  caption under the icon.
- **Active item:** a 3 px `accent` bar on the rail's left edge beside the tile (on the bar's top edge on phones), the
  tile tinted `accent-soft`, the icon `accent`; `aria-current="page"`. Settings is also active under `/import`, its
  alias of Settings › Data.
- **Hover:** tile `surface-2`, icon `fg`. Idle icons are `muted`.
- **Badge** (M11): the Admin tile shows the number of staged edits as a small square-rounded badge at its top-right
  (`edit` on `edit-fg`, 11 px tabular), part of its accessible name ("Admin, 3 staged edits").
- **Tab order:** skip link, brand mark, the navigation top to bottom, then the content.

## Icons

Drawn for Cassetta as inline SVG components (no icon library): 24 × 24 grid, rendered at 20 px, 1.5 px stroke,
**square line caps and mitred joins** (deliberately crisper than the common round-cap sets), `currentColor`, always
`aria-hidden` next to a text label.

| Name | Drawing |
|---|---|
| cassette (brand) | a rounded rectangle (r 3) with two hollow reels and a trapezoid window between them |
| magnifier (search) | a circle and a short square-capped handle at 45° |
| bars (home) | three vertical bars of rising height on a baseline |
| rewind (Rewind) | two left-pointing triangles touching, the tape transport's ⏪ |
| stack (admin panel) | three offset square-rounded sheets, the top one with a check mark |
| pen (edit buttons, edit mode) | a pencil with a square-cut nib and a short line under it |
| tray-in (import, in Settings → Data) | an open tray with an arrow dropping into it |
| sliders (settings) | two horizontal tracks with square knobs at different positions |
| sun / moon / half-disc (appearance) | the light, dark and system choices |
| close, chevrons, check, alert, info, external | utility glyphs in the same style |

## Theme tokens

Colours are CSS variables (Tailwind's own palette is off, ADR-0005). Every token is a `light-dark(light, dark)`
pair, so one declaration serves both schemes, and the root's `color-scheme` picks one: `light dark` (follow the
system) by default, or `light` or `dark` when the viewer chose one in Settings → Appearance (stored in this browser,
applied as the app starts). Themes (iteration 3) set the same variables under `:root[data-theme="…"]`; the
token test checks every pair below for each theme.

| Token | Role | Light | Dark |
|---|---|---|---|
| `bg` | page background | `#f6f4f0` | `#121110` |
| `surface` | rail, cards, inputs | `#ffffff` | `#1a1917` |
| `surface-2` | hover, segmented track, table header | `#eeebe5` | `#24221f` |
| `fg` | text | `#1b1916` | `#f3efe9` |
| `muted` | secondary text, idle icons | `#5b554e` | `#a39c93` |
| `border` | card and divider lines | `#e1dcd4` | `#2f2c28` |
| `control-border` | input and secondary-button edges | `#8a837a` | `#746c63` |
| `accent` | current place, primary action, rank 1 | `#b3410e` | `#ff8f57` |
| `accent-fg` | text on `accent` | `#ffffff` | `#1b1208` |
| `accent-soft` | active nav tile, active segment | `#fbe6d9` | `#3a2518` |
| `focus` | focus ring | `#b3410e` | `#ff8f57` |
| `edit` / `edit-fg` | edit mode only (M11) | `#6a48d7` / `#ffffff` | `#b39dff` / `#160f2e` |
| `danger`, `success`, `warning` | status text and borders | `#b42318`, `#17723a`, `#8a5300` | `#ff7f73`, `#5fd394`, `#f2c14e` |
| `skeleton` | loading blocks | `#e7e2db` | `#2a2724` |
| `scrim` | behind modals and the palette (with the first modal) | `#1b1916` at 50 % | `#000000` at 60 % |
| `heat-0` … `heat-4` | heatmap ramp, empty to most (M8b) | `#e9e4dc` → `#a8400c` | `#26231f` → `#ff8f57` |

Measured contrast: text pairs (`fg`, `muted`, `accent`, status colours on `bg`/`surface`/`surface-2`/`accent-soft`)
are all ≥ 4.7:1 in both schemes; `control-border` on `surface` ≥ 3.4:1; `heat-4` on `heat-0` ≥ 4.8:1. The warm
neutrals and orange accent are Cassetta's own (a cassette label's orange on brown tape); the `edit` violet sits far
from it on the colour wheel.

Other tokens:

- **Radius:** `sm` 4 px (badges, cover thumbnails, heat cells 2 px), `md` 6 px (buttons, inputs, segments, nav
  tiles 8 px), `lg` 10 px (cards, dropzone), `xl` 14 px (modals, palette, sheets).
- **Spacing:** a 4 px base; the scale is 4, 8, 12, 16, 20, 24, 32, 48, 64. Cards pad 20 px (16 px on phones); grid
  gaps are 24 px (16 px on phones); stacked form fields are 16 px apart.
- **Elevation:** `shadow-float` (0 12 32 / 24 % black, 0 2 6 / 12 %) only on modals, popovers, tooltips and the
  palette.
- **Motion:** 120 ms ease-out for hover and toggles, 180 ms for modals and sheets (fade + 8 px rise); none under
  reduced motion.

## Typography

- **Family:** the system UI stack (no web font: nothing to download, nothing to license, crisp at small sizes).
  `font-variant-numeric: tabular-nums` on every number, so ranks, counts and durations line up in columns.
- **Scale** (size / line height, weight):

| Role | Size | Weight |
|---|---|---|
| Rewind title (M10) | 36 / 40 | 700 |
| Stat figure | 28 / 32 | 600 |
| Page title `h1` | 24 / 32 | 600, letter-spacing −0.01 em |
| Card title `h2` | 15 / 20 | 600 |
| Body, inputs, list primary | 14 / 20 | 400 (list primary 500) |
| Secondary, list sub-line | 13 / 18 | 400, `muted` |
| Caption, labels, table header | 12 / 16 | 500, `muted` |

- **Sentence case** for every heading and label; no all-caps section labels. Inputs are 16 px on phones (no zoom on
  focus).

## Components

### Buttons

- **Primary:** `accent` fill, `accent-fg` text, 600 weight. One per view region at most.
- **Secondary:** `surface` fill, `control-border` edge, `fg` text; hover `surface-2`.
- **Ghost:** no fill or edge, `muted` text turning `fg` on hover; toolbars and "Show more".
- **Danger:** `danger` edge and text; the confirming step of a destructive action fills it.
- **Icon button:** square, 32 px (40 px on coarse pointers), the label as accessible text plus a tooltip.
- **Sizes:** 36 px tall by default, 32 px small; padding 12 px; radius `md`; icon and text 8 px apart. A busy button
  keeps its width, shows a small spinner in place of its icon and is `aria-disabled`.

### Inputs

- 36 px tall (40 px on phones), `surface` fill, 1 px `control-border`, radius `md`; focus adds the 2 px `focus`
  ring at a 2 px offset (the global `:focus-visible` rule).
- The label above (13 px, 500), help text below (13 px `muted`), an error below that in `danger` with the alert
  icon, linked by `aria-describedby`; the field edge turns `danger`.
- Checkboxes and radios are native elements with `accent-color: var(--color-accent)`, 16 px, in a 32 px tall row so
  the label is a comfortable target.
- Selects are native, styled like inputs with a chevron.

### Cards

`surface`, 1 px `border`, radius `lg`, padding 20 px. A header row: the `h2` left, a `muted` meta (a count, a date)
after it, actions right. Cards never nest; a sub-section inside a card is separated by a `border` line and 16 px.
Every card has its title inside it (the section's heading), never floating above it.

### Segmented control and tabs

- **Segmented** (the timeframe picker, small choices): a `surface-2` track with 3 px padding and radius 8 px;
  segments radius `md`, 32 px tall, 13 px 500; the active one is `accent-soft` with `accent` text. When a choice
  changes the URL (timeframes), segments are links with `aria-current`; otherwise a radio group.
- **Tabs** (sections of one page, e.g. a full chart's artists / albums / tracks): text tabs with a 2 px `accent`
  underline on the active one, links with `aria-current` so each tab is a URL.

### Tables

Header row 12 px 500 `muted` on `surface-2`; rows 40 px with a `border` line between; numbers right-aligned in
tabular figures; the first column left. On phones a wide table scrolls sideways in its own container (focusable,
labelled), its first column sticky.

### Ranked list rows (top lists)

```
 01  ▢  Good Life                                     124
        OneRepublic
```

- Rank (2 digits, 12 px tabular, `muted`; rank 1 in `accent`), a 40 px cover thumbnail (radius `sm`), the name
  (14 px 500) over the sub-line (13 px `muted`: the credit list or the artist), plays right-aligned (13 px tabular).
  The unit "plays" is the card's column caption, not repeated on every row; screen readers get it in the row text.
- Row height 56 px, a `border` line between rows; hover `surface-2`. A long name truncates with an ellipsis and its
  full text in `title`.
- **Cover placeholders** until M12: a `surface-2` square with the entity's initials (two letters, 13 px 600,
  `muted`). The art, when it comes (M12), fades in over the placeholder in the same box, so nothing shifts.
- **Lead entry** (artists and albums cards): rank 1 is a feature tile at the top of the card: the cover at 4:3
  (wider than tall, so an empty placeholder doesn't dominate), with the name (20 px 600), sub-line and plays on a
  solid `surface` band below the image, not over it, so the text keeps its contrast whatever the art.

### Modals

Native `<dialog>` opened with `showModal()` (focus trap and inert background for free). Radius `xl`,
`shadow-float`, the `scrim` with a 4 px backdrop blur behind. Widths: 480 px (confirm), 640 px (forms). A header
(title, close icon button), a scrolling body, a footer with the actions right-aligned, primary last. Esc and the
close button close it; a click on the scrim closes it only when nothing is unsaved. Focus returns to the control
that opened it. On phones a modal is a bottom sheet, full width, up to 90 % of the height, with a grab handle.

Modals are for confirming and for short tasks. Anything a person would want to link to, go back from or open on a
phone (a full chart, a settings section) is a page.

### Search palette (iteration 3)

- Opened by the Search tile, `Ctrl/⌘ K` and `/` (when focus isn't in a field).
- A dialog 640 px wide, placed 15 vh from the top, over the `scrim` with an 8 px blur. A 48 px search field at the
  top (magnifier icon, `Esc` hint at its right), results below in groups (Artists, Albums, Tracks), each row like a
  ranked row without the rank: thumbnail, name, sub-line, plays.
- Keyboard: arrows move the highlighted row (`aria-activedescendant` on the field, a `listbox` of results), Enter
  opens it, Esc closes; the field keeps focus throughout. Results come from the search API debounced 150 ms; the
  states are idle (recent searches, admin only), loading (skeleton rows, three per group), results, no results, and
  an inline error.
- Admin only (ADR-0027): a guest has no Search tile and the shortcuts don't open the palette for a guest.
- On phones: a full-screen sheet with the field at the top.

### Edit pattern (M11)

The editable operations follow ADR-0011: rename, merge, hide, exclude, split off, set album artist, move track to
release. Edits are staged in the tray and applied together, so the pattern is "stage, review, apply", never
"save".

1. **Edit mode.** The admin turns it on with a switch in the admin panel's header (the navigation's five slots are
   taken, so it's not a tile of its own). While it's on, a slim sticky **edit bar** in `edit` tone runs along the
   top of the content on every page: "Edit mode · 3 staged · Review · Turn off" (Review opens the tray), and every
   entity row and lead tile gets an edit button at its right end: always visible in edit mode (not on hover only,
   for touch and keyboard), absent otherwise. Outside edit mode the pages look exactly like the guest's, which is
   also how the admin previews what guests see.
2. **Edit panel.** The edit button opens a side panel from the right (440 px, full-screen sheet on phones), a modal
   dialog, so the list stays visible beside it. Its URL carries `?edit=track:123`, so back closes it and a reload
   reopens it. The panel's header names the entity and its kind; below, one section per operation that applies to
   that kind:
   - *Rename* (a field and "Stage rename");
   - *Merge into…* (a search field for the target, the candidates as ranked rows, "Stage merge");
   - *Visibility*: Hide or Exclude as a two-option choice with a one-line explanation each (hidden: out of charts,
     still in totals; excluded: counted nowhere, ADR-0012);
   - *Split off* (tracks), *Set album artist* (releases), *Move to release* (tracks).
   Every action is "Stage …", in the secondary style tinted `edit`; a staged edit shows as a line in the panel's
   footer ("2 edits staged for this track"), and the Admin tile's badge counts up.
3. **Tray and apply.** The admin panel (`/admin`, M11) lists the staged edits in order, each removable, with the
   SAVEPOINT preview of what changes (counts before and after, ADR-0011) and one primary **Apply** with a confirming
   dialog that names the snapshot taken first. Hidden and merged items have their own tabs on the same page
   (`/admin/hidden`, `/admin/merged`); merge suggestions join them in iteration 3.

## "Show more" in the top lists

The owner's default, kept, with details:

- **On the overview,** each top list shows its first 10 (artists and albums: the lead tile plus 9 rows; tracks: 10
  rows). Under the list, a ghost button **Show more** fetches entries 11–50 (`limit=40&offset=10`) and appends them
  in place. While they load, 40 skeleton rows (or as many as `total` leaves) appear where they'll go, so nothing
  jumps. After it, focus moves to row 11 and a polite live region says "Showing 50 of 1,204 artists". The button
  then becomes **Show less** (collapses back to 10 and returns focus to it).
- **"View all"** sits in each card's header (a link, `muted` with an arrow): `/top/artists`, `/top/albums`,
  `/top/tracks`, carrying the same timeframe query (`?timeframe=month&anchor=2026-12`). It's shown whenever
  `total` > 10.
- **The full page** shows one chart with the timeframe picker at the top and tabs for artists / albums / tracks,
  50 rows a page (`?page=3`), a pager at the bottom: previous, a compact page list (1 … 4 5 6 … 25), next, and
  "1,204 artists". The page number is in the URL, so back, reload and shared links work. Rows are the same ranked
  rows, ranks continuing across pages.
- The expanded state on the overview isn't in the URL: it's a quick peek; the full page is the linkable view.
- Why not a modal: it breaks deep links, the back button and phones (the owner's reasons). Why not infinite scroll
  on the full page: it loses your place on back and makes "rank 300" unreachable without scrolling through 299.

## View states

The eight states (ADR-0005) keep their behaviour; the look:

- **Loading:** the real layout with `skeleton` blocks (radius `sm`, a slow pulse, none under reduced motion).
- **Empty:** inside the card or page it belongs to: a 1 px dashed `border` box, a muted icon, a 15 px 600 title, a
  line of text, the next actions as buttons (the import and sync links of today become a primary and a secondary
  button).
- **Error:** a `danger` left border on a `surface` box, the generic message, for the admin only the request id in a
  monospace chip (selectable, so it can be copied; a guest sees the generic message alone, ADR-0012 amendment
  2026-12-13), a Retry button.
- **Offline:** the same box in `warning` tone where the region would be, saying the server can't be reached, with
  Retry.
- **Not found / unauthorized:** a centred block in the content: a large `muted` glyph, the title, one action (home;
  sign in).
- **Busy (409):** the error box in `warning` tone, saying what's running.

## Pages (iteration 1)

- **Home (`/`, the page titled "Overview"):** the `h1` row; then the all-time stats block; then the activity
  heatmap card; then the timeframe picker, centred; then three columns: top artists, top albums, top tracks (one
  column on phones, two at 768–1279 px with tracks below). The picker drives the top lists only; the stats and the
  heatmap are always all time (M8b).
  - **Stats block** ("All time", only when the viewer may use all time): stat tiles, label over figure, in two
    rows: the totals (plays, listening time, artists, albums, tracks: five across, two on phones) and the days
    (days active, average daily plays, longest streak, current streak: four across, two on phones). A streak tile
    shows its dates under the figure ("Mar 3 – Mar 20, 2025") only when the API gives them (a guest without the
    heatmap gets lengths only, ADR-0014). Why not tiles left and heatmap right, as first drawn: 53 weeks at 11 px
    need about 800 px, so the two fit side by side only above ~1,400 px; stacked, both keep their size.
  - **Listening time** is a button (the tile's figure), cycling minutes → hours → days on each press and always
    starting in minutes (not remembered). Its name says what a press does ("Listening time: 1,234 hours. Show in
    days"), and the new value is announced (`aria-live="polite"`).
  - **Average daily plays** is plays ÷ calendar days (ADR-0014): for all time from the first listen's day to today.
- **A guest with no timeframes:** when the admin allows guests no timeframe kind (`GET /api/viewer` lists none), the
  overview is one empty state under the `h1`, in place of the stats, picker and lists (no empty grid, no skeleton
  of them): the bars icon, "Nothing to show yet", "The owner hasn't made any statistics public." Its skeleton is the
  same box, since the viewer answer decides which one shows.
- **Timeframe picker (M8b):** a segmented control grouped by kind with 8 px gaps between groups: *7d · 30d · 365d*
  | *Day · Week · Month · Year* | *All* | *Custom*. Anchored kinds show a stepper beside the control:
  `‹ December 2026 ›` (previous and next as icon buttons; the middle is the native date, week or month input, or a
  number for a year, to jump once Enter or leaving it commits the value, since typing a date's segments passes
  through other whole dates; next stops at the current period). Custom shows a row under the control with two date
  inputs and Apply (a guest's are month inputs, first and last month, since a guest's range is whole months); a row
  rather than a popover, because anchoring a popover needs CSS that not every browser has, and the phone layout is
  the same row. Kinds a guest may not use are absent, and the skeleton has as many segments as the viewer will get.
  The timeframe is in the URL (`?timeframe=month&anchor=2026-12`); without one, or with one the viewer may not
  use or that doesn't parse, it is the current month, else the current year, else all time, else the viewer's
  first kind. "Current" is the server's today in the configured zone (`GET /api/viewer`'s `today`), not the
  browser's.
- **Timeframe picker on phones (< 768 px):** a native `<select>` labelled "Timeframe", full width, 40 px, its
  options in `<optgroup>`s (Rolling, Calendar, Other), followed (for an anchored kind) by the stepper on its own full
  width row: `‹` 40 px · the period label, centred · `›` 40 px; for custom, the two date inputs side by side and
  Apply. Why a select and not a sideways-scrolling strip: up to nine segments plus a stepper don't fit 360 px, and a
  scrolled strip hides kinds off-screen with no hint that they exist; the native select lists them all, uses the
  phone's own picker, and is one row. The skeleton is exactly this: a 40 px full-width select block, then a 40 px
  stepper row when the URL's kind is anchored (the kind is known before any data loads), or the custom row.
- **Heatmap (M8b):** the last 53 weeks up to today, from the all-time heatmap (only when the viewer may see it and
  all time): 53 week columns (Monday first) × 7 rows of 11 px square cells (radius 2, 3 px gaps) in `heat-0…4`
  (no plays, then the quartiles of the shown days with plays), month labels above, Mon/Wed/Fri at the left, the
  legend ("Less", five cells, "More") below. One tab stop; arrow keys move a focused day (Home/End: the week's first and
  last), whose date and plays show in a tooltip and are announced. Cell colour is never the only cue: the tooltip
  and the announcement carry the number. On narrow screens the grid scrolls sideways in its own container, starting
  at the newest week.
- **Sign in (`/login`) and first-run setup (`/setup`):** a centred 400 px card on `bg` with the brand mark above it;
  the navigation still shows, so the way back is obvious.
- **Import:** the Data section of Settings (owner, PR #11: inside the settings layout like every other section, the
  section index showing with Data marked); `/import` redirects to `/settings#data`, and the import in progress and
  its report keep their job in the address (`/settings?job=N#data`). A dropzone
  card (dashed `control-border`, radius `lg`, the tray-in icon, "Drop the export
  zip here or choose a file", the limits in a caption); a chosen file becomes a row (name, size, Remove) and the
  primary "Upload"; the upload is a 6 px progress bar (radius 3, `accent` fill, percentage in tabular figures,
  `role=progressbar`); the running job and the report reuse stat tiles (inserted, duplicates, rejected) and a table
  of rejections per reason.
- **Settings (`/settings`), for everyone:** one page, two columns at ≥ 1024 px: a sticky section index on the left
  (anchor links, the section in view marked; only when there's more than one section, so not for a guest), the
  sections stacked on the right, max 48 rem. Each section is an
  `id`, so `/settings#sync` links to it. On phones the index is a horizontal row of links under the title.
  - **A guest** sees only *Appearance* (theme: System, Light or Dark as a segmented radio group, stored in this
    browser; theme presets join it in iteration 3) and, at the end, a discreet line "Are you the owner? Sign in" (a
    link to `/login?next=/settings`). No admin section, not even disabled, and no request for the admin settings.
  - **The admin** sees *Appearance*, *ListenBrainz account*, *Timezone*, *Guest access* (below), *Sync* (last of the
    loaded sections: its run history is as long as it is, so nothing loaded below it moves), *Data* (Import: a short
    the import itself, below; backup and restore join it in M9) and *Account* (Sign out; a failed
    sign-out says so in place).
  - **Guest access** has two groups and one Save (owner, 2026-12-13): **Periods**, the timeframes a guest may use,
    shared by the overview and Rewind (one checkbox per kind, one under the other: all time, any year, month, week
    and day, the last 7, 30 and 365 days, a custom range; week, day and the last 7 days say they reveal daily
    listening habits, custom range that a guest's covers whole calendar months); and **Revealing details**, each its
    own toggle, off by default: the activity heatmap now (it says it shows plays per day), and Rewind's revealing
    sections in M10.
  - Sync runs are a table (state, started, fetched, new, reconciliation) with the state as a coloured label (text
    plus icon, never colour alone).
- **Not found:** the centred block, with a link home.

## Responsive breakpoints

`< 768` phone (bottom bar, one column) · `768–1023` tablet (rail, one column, two for top lists) · `1024–1279`
small desktop (rail, two columns) · `≥ 1280` desktop (rail, three columns for top lists). Touch targets are at least
40 px on coarse pointers.

## Accessibility notes

- Landmarks: `banner` (the header with the brand mark); `navigation "Main"` (the rail, or the bottom bar on phones);
  `main` (the skip link's target); `contentinfo` (the footer).
- Every icon-only control has a text name; tooltips repeat it and never hold anything else.
- Focus is always visible (2 px `focus` ring, 2 px offset); modals and the palette trap focus and return it.
- Colour is never the only signal: status labels carry text and an icon; the heatmap carries numbers in its
  tooltip.
- Reduced motion turns off every transition and the skeleton pulse.
