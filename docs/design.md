# Design

How Cassetta looks and behaves: layout, navigation, components, tokens. It describes what is built. Where something planned
is mentioned, the version it is planned for is named. "M8a", "M10" and the like name the part of the project a rule came with.

ADR-0005 still rules: every view handles its eight states, skeletons are the real layout in a loading mode, WCAG AA
contrast, full keyboard use, reduced motion. The CSP (`style-src 'self'`) means every style comes from the bundled
CSS; no inline `<style>` or `style="…"` markup (React's `style` prop sets CSSOM properties, which is allowed).

## Principles

1. **Data first.** The numbers are the content: tabular figures everywhere, quiet chrome, no decoration that
   competes with a chart.
2. **Square-rounded, not pill.** Small radii (4–14 px) on every shape; nothing is fully round except avatars and the
   heatmap legend dots. It reads as a tool, and it matches the cassette's rectangular shapes.
3. **Borders over shadows.** Surfaces separate by one step of tone plus a 1 px border. Shadows only on what floats
   (modals, popovers).
4. **One accent, used sparingly.** The accent marks the current place (active nav, active timeframe, rank 1) and the
   primary action.
5. **Nothing dead.** A feature that isn't built has no link, no disabled icon, no "coming soon".

## Layout

### Desktop and tablet (≥ 768 px)

```
┌──────┬────────────────────────────────────────────────────────────┐
│  ▣   │ ← header (banner): the brand mark                          │
├──────┤          ┌─────── content, max 87.5 rem, centred ───────┐  │
│      │          │ h1 · page actions                            │  │
│      │          │                                              │  │
│      │          │ page body                                    │  │
│      │          │                                              │  │
│  ▥   │          │                                              │  │
│  ⏪  │          │                                              │  │
│      │          │                                              │  │
│      │          │                                              │  │
│      │          └──────────────────────────────────────────────┘  │
│      │                                                            │
│  ⚙   │                                                            │
└──────┴────────────────────────────────────────────────────────────┘
 64 px: header above, navigation "Main" below
```

- **Rail:** a fixed vertical column, 64 px wide, full height, `surface` tone with a 1 px `border` on its right edge.
  Its top 64 px are the page's `header` (`banner` landmark), which holds only the brand mark (a link home); the rest
  is the `nav` landmark named "Main".
- **Two zones in the navigation:** the **primary group** centred vertically, the **utility group** (Settings, then About)
  pinned to the bottom. Items are 40 × 40 px tiles, 8 px apart.
- **Content:** to the right of the rail, centred, `max-width: 87.5rem` (1,400 px with its padding, as in the
  reference layout) up to a 1920 px window, then growing by an eighth of the extra width to 92.5 rem (1,480 px) at
  2560 px (Scale on large screens), padding 32 px (24 px at 768–1023 px). The overview uses the whole width; every other page keeps
  its body within 75 rem, centred in it. Each page starts with its `h1` row: the title left, page actions right
  (the overview's `h1` is visually hidden, see Pages).
- **No footer** (owner, 2026-12-15, review 7: it cost the overview 40 px): the version and the rest about the app are
  on the About page.

### Scale on large screens

Every size in the code is in rem (Tailwind's spacing and type scale, the radii, the heatmap's cells, the content's
87.5 rem), never in px, except 1 px borders, outlines and the focus ring: the px sizes in this document are at the
default root size (16 px). The root font size is the browser's default at every width, so a viewer who sets a larger
default font size gets it everywhere.

A large screen gets more room, not bigger type (owner, 2026-12-15, replacing the root that grew to 4/3 at 2560 px,
which looked forced big): as in the reference at 1440p, the content stays a column in the middle with wide margins.

- **The content** grows by an eighth of the window's width past 1920 px: `clamp(87.5rem, 87.5rem + (100vw − 120rem)
  / 8, 92.5rem)`, 1,400 px at 1920 px (73 % of the window) and 1,480 px from 2560 px (58 %; the reference: 1,345 px,
  52 %), so at 2560 px about 500 px of margin either side.
- **The overview's parts follow the content's width**, not the window's: the top row's 2 : 3, the heatmap's weeks
  (as many as fit), and the top lists' 1 : 1 : 1.3, container units of the lists' width, which also set the top
  tracks' row height (Home, Top lists). Type and the rest stay at the default size.
- **The rail** is 64 px at every width (85 px at 2560 px before).

### Phone (< 768 px)

- The `header` becomes a 48 px top bar with the brand mark and the word "Cassetta".
- The navigation becomes a **bottom bar**: 56 px plus the safe-area inset, `surface` with a top border, the same
  items in the same order (Home, Rewind, Settings, About) as icon-over-label tiles, labels 11 px (touch has
  no hover tooltips). The items share the width equally, so hidden items leave no gaps.
- Content padding is 16 px, plus the bar's height at the bottom so nothing hides behind it.

Why a bottom bar and not a drawer: the items are one tap away on desktop and should stay one tap away on a phone,
within thumb reach.

## Navigation

### Items

| Zone | Item | Admin | Guest | Icon (see Icons) | Route | When |
|---|---|---|---|---|---|---|
| primary | Home | always | always | bars | `/` | M8a |
| primary | Rewind | always | only if guests may open a period of Rewind | rewind | `/rewind` | M10 |
| utility | Settings | always | always (display preferences and sign-in only) | sliders | `/settings` | M8a |
| utility | About | always | always | info | `/about` | 0.7.0 |

A guest's navigation is never more than Home,
Rewind (when allowed), Settings and About: a guest sees statistics only on the overview and Rewind, and any other page
with statistics (such as artist or album pages) would be admin-only (ADR-0012 amendment 2026-12-13).

### Rules

- **Five items at most;** there are four. The bottom bar has room for five, and the rail shows the same list, so the navigation never
  holds more than five items. A future feature gets a place inside an existing page (as Import lives in Settings →
  Data); taking a sixth slot needs an owner decision that drops or merges another
  one. There is no "More" menu.
- **Not-yet-built items are not rendered.** No disabled tile, no placeholder: an item appears in the change that
  ships its route.
- **Hidden items leave no gaps.** An item the viewer may not use isn't in the DOM; the primary group stays centred
  around what's left, and the bottom bar shares its width among what's left.
- **Visibility comes from the server.** Whether a guest sees Rewind comes from `GET /api/viewer` (what the current
  viewer may use: timeframe kinds, the heatmap, and from M10 Rewind), never from guessing on the client. An
  admin-only item would depend on the session's role. Items that depend on the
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
- **Tab order:** skip link, brand mark, the navigation top to bottom, then the content.

## Icons

Drawn for Cassetta as inline SVG components (no icon library): 24 × 24 grid, rendered at 20 px, 1.5 px stroke,
**square line caps and mitred joins** (deliberately crisper than the common round-cap sets), `currentColor`, always
`aria-hidden` next to a text label.

| Name | Drawing |
|---|---|
| cassette (brand) | a rounded rectangle (r 3) with two hollow reels and a trapezoid window between them |
| bars (home) | three vertical bars of rising height on a baseline |
| rewind (Rewind) | two left-pointing triangles touching, the tape transport's ⏪ |
| tray-in (import, in Settings → Data) | an open tray with an arrow dropping into it |
| sliders (settings) | two horizontal tracks with square knobs at different positions |
| info (About, the info button) | an "i" in a circle |
| sun / moon / half-disc (appearance) | the light, dark and system choices |
| close, chevrons, check, alert, external | utility glyphs in the same style |

## Theme tokens

Colours are CSS variables (Tailwind's own palette is off, ADR-0005). Every token is a `light-dark(light, dark)`
pair, so one declaration serves both schemes, and the root's `color-scheme` picks one: `light dark` (follow the
system) by default, or `light` or `dark` with a theme (`data-scheme`, from the theme's background). The table has the default colours: *Automatic*, *Default light* and *Default dark* are these and nothing
else. Every other theme sets the same variables on the root, all calculated from six colours ([Themes](#themes)). The token test checks every pair below for each built-in theme.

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
| `danger`, `success`, `warning` | status text and borders | `#b42318`, `#17723a`, `#8a5300` | `#ff7f73`, `#5fd394`, `#f2c14e` |
| `skeleton` | loading blocks | `#e7e2db` | `#2a2724` |
| `on-art` / `art-shade` | text over cover art / the gradient under it (lead tiles; the same in both schemes, as the art is) | `#ffffff` / `#000000` | `#ffffff` / `#000000` |
| `scrim` | behind modals (no token of its own: in a light theme `fg` at 50 %, in a dark one black at 60 %) | `#1b1916` at 50 % | `#000000` at 60 % |
| `heat-0` … `heat-4` | heatmap ramp, empty to most (M8b) | `#e9e4dc` → `#a8400c` | `#26231f` → `#ff8f57` |

Measured contrast: text pairs (`fg`, `muted`, `accent`, status colours on `bg`/`surface`/`surface-2`/`accent-soft`)
are all ≥ 4.7:1 in both schemes; `control-border` on `surface` ≥ 3.4:1; `heat-4` on `heat-0` ≥ 4.8:1. The warm
neutrals and orange accent are Cassetta's own (a cassette label's orange on brown tape).

### Themes

A theme is one palette, light or dark by its background (ADR-0035). Its six colours, in the order of the list:

| Theme | Background | Surface | Border | Text | Muted text | Accent |
|---|---|---|---|---|---|---|
| Default light | `#f6f4f0` | `#ffffff` | `#e1dcd4` | `#1b1916` | `#5b554e` | `#b3410e` |
| Default dark | `#121110` | `#1a1917` | `#2f2c28` | `#f3efe9` | `#a39c93` | `#ff8f57` |
| Midnight | `#0a0f1a` | `#111a2b` | `#22304a` | `#e9effb` | `#94a2bd` | `#5fa8ff` |
| Violet | `#14101f` | `#1d1730` | `#352b52` | `#f1ecfb` | `#a99fc4` | `#c08cff` |
| Moss | `#0e140c` | `#161f13` | `#2a3824` | `#edf4e8` | `#9bab90` | `#9ccc5a` |
| Rose | `#1b0f14` | `#27151d` | `#432633` | `#f9eaf0` | `#b894a2` | `#ff7fa8` |
| Graphite | `#101214` | `#181b1e` | `#2c3135` | `#eef1f3` | `#99a1a8` | `#2fd0b0` |
| Sand | `#fbf8e6` | `#fffef6` | `#e6dfb8` | `#232010` | `#5f5a3c` | `#7a6200` |
| Mint | `#edf7f2` | `#ffffff` | `#c9e2d6` | `#10231b` | `#4a6358` | `#0f6e50` |
| High contrast light | `#ffffff` | `#ffffff` | `#767676` | `#000000` | `#333333` | `#0036b3` |
| High contrast dark | `#000000` | `#0b0b0b` | `#6e6e6e` | `#ffffff` | `#d6d6d6` | `#ffd84a` |

The other tokens are calculated in `web/src/theme/colors.ts`, for every theme but the two defaults, so what the test checks is what the page shows:

- `surface-2`, `skeleton`, `heat-0`: the surface with 5 to 10 % of the text colour. `control-border`: the border, moved towards the text until 3.2 : 1 on the surface.
- `accent-fg`: black or white, whichever reads better. `accent-soft`: the surface with up to 16 % of the accent, less if the text or the accent on it would fall below 4.5 : 1.
- `focus`: the accent, or the text where the accent has less than 3 : 1. `heat-4`: the accent, moved until 4.55 : 1 from `heat-0`; the steps between grow evenly in contrast.
- `danger`, `success`, `warning`: the defaults' red, green and yellow, moved towards black, white or the text until 4.5 : 1 on the background, the surface and `surface-2`. In the two high contrast themes texts reach 7 : 1, these too.
  Where an own theme's surfaces are too far apart for that, they read on each of them at least as well as its text does.

A colour stands nowhere but in `web/src/styles/index.css` and `web/src/theme/`; a test refuses a literal elsewhere. The browser's own bars take the surface (`theme-color`).

Other tokens:

- **Radius:** `sm` 4 px (badges, cover thumbnails, heat cells 2 px), `md` 6 px (buttons, inputs, segments, nav
  tiles 8 px), `lg` 10 px (cards, dropzone), `xl` 14 px (modals, sheets).
- **Spacing:** a 4 px base; the scale is 4, 8, 12, 16, 20, 24, 32, 48, 64. Cards pad 20 px (16 px on phones); grid
  gaps are 24 px (16 px on phones); stacked form fields are 16 px apart.
- **Elevation:** `shadow-float` (0 12 32 / 24 % black, 0 2 6 / 12 %) only on modals, popovers and tooltips.
- **Motion:** 120 ms ease-out for hover and toggles, 180 ms for modals and sheets (fade + 8 px rise). Four things move by themselves (owner, #40):

  | What | How | How long |
  |---|---|---|
  | The overview's all-time numbers | count up from 0 together, fast first | 900 ms |
  | Rewind's large figures (16 in a full year) | the same, each starting with its card | 900 ms |
  | The heatmap's squares | each fades in and grows from half its size around its centre, ease-out; a week starts 10 ms after the one before, at most 400 ms late, its seven days together | 200 ms a square |
  | The custom range, when it is chosen | slides 16 px out of the control, or 8 px down on a phone, and fades in | 180 ms |

  - **When:** each time the page or a period is opened, however fast one switches. Not when it is read again, with the window's focus, a new day or a new size, and not with another time frame.
  - **Never in the way:** nothing changes its place, and everything can be used at once. A press or the focus shows all squares; another unit of the listening time is there at once.
  - **The text is always the final one,** for screen readers, a copy and the browser's search. What is in between is only painted. Words, lists, changes, ranks and dates don't count.
  - **None of it** under reduced motion, with the system's forced colours or in a hidden tab: the final state is there at once.
  - **How long** each takes is a `--motion-*` token in `web/src/styles/index.css`, and nowhere else (a test checks that).

## Typography

- **Family:** the system UI stack (no web font: nothing to download, nothing to license, crisp at small sizes).
  `font-variant-numeric: tabular-nums` on every number, so ranks, counts and durations line up in columns. One system's font is up to a fifth wider
  than another's, so nothing may depend on a text's width: the layout's browser tests run in the machine's font and in a wide one (ADR-0023).
- **Scale** (size / line height, weight):

| Role | Size | Weight |
|---|---|---|
| Rewind title (M10) | 36 / 40 | 700 |
| Stat figure | 28 / 32 | 600 |
| Stat figure, inline (the overview's all-time stats) | 20 / 28 | 600 |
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

`surface`, 1 px `border`, radius `lg`, padding 20 px (16 px on phones, and on the overview's cards at every width,
8 px under the title there, so the overview aims to fit one screen). A header row: the `h2` left, a `muted` meta (a count,
a date) after it, actions right. Cards never nest; a sub-section inside a card is separated by a `border` line and 16 px.
Every card has its title inside it (the section's heading), never floating above it.

### Segmented control and tabs

- **Segmented** (the timeframe picker, small choices): a `surface-2` track with 3 px padding and radius 8 px;
  segments radius `md`, 32 px tall, 13 px 500; the active one is `accent-soft` with `accent` text. When a choice
  changes the URL (timeframes), segments are links with `aria-current`; otherwise a radio group.
- **Tabs** (sections of one page): text tabs with a 2 px `accent` underline on the active one, links with
  `aria-current` so each tab is a URL.

### Tables

Header row 12 px 500 `muted` on `surface-2`; rows 40 px with a `border` line between; numbers right-aligned in
tabular figures; the first column left. On phones a wide table scrolls sideways in its own container (focusable,
labelled), its first column sticky.

### Ranked list rows (top lists)

```
 01  ▢  Good Life                                     124 plays
        OneRepublic
```

- Rank (2 digits, 12 px tabular, `muted`; rank 1 in `accent`), a 40 px cover thumbnail (radius `sm`), the name
  (14 px 500) over the sub-line (13 px `muted`: the credit list or the artist), plays right-aligned (13 px tabular).
- **Ranks** (owner, 2026-12-15): on the overview only the top tracks show them; the top artists and top albums
  start with the thumbnail (the list's order is still announced: an ordered list). The "Show more" dialog shows
  them on all three lists.
- **Plays with their unit** on every entry, rows and lead tiles, on the overview and in the dialog (owner,
  2026-12-15): "1,234 plays", "1 play".
- Row height exactly 48 px, the `border` line between rows included (owner, 2026-12-14, for the overview's fit; a
  fixed height, so a column of rows has a known length: the columns end level); the 40 px cover centred in it. On
  the overview, side by side (from 1280 px), the top tracks' rows are taller, so their ten rows end level with the
  lead's art and four rows (Home, Top lists): 55.6 px at 1920 px, 58.1 px at 2560 px (the reference: 57 px). In
  the "Show more" dialog's three columns every row is a sixth of a column and the 8 px under the art (67.4 px at
  1920 × 930, 71.2 px at 2560 × 1300; "Show more"). Hover
  `surface-2`.
- **In the "Show more" dialog** (owner, 2026-12-15, review 12; replacing review 11's rows scaled with their
  height), from 1024 px, the rows keep the overview's track-row text, gap and padding exactly (rank 12 px, name
  14 px, sub-line and plays 13 px, gap 12 px, padding 4 px); only the thumbnail is larger, a 46 px square
  (`--row-art`, index.css), vertically centred: a bit bigger than the overview's 40 px, a smaller share of the row
  (0.68 of a 67.4 px row at 1920 × 930; the overview's: 0.72 of its top tracks' rows, 0.83 of its artists' and
  albums'). Where the window narrows the columns (from 1024 px to about 1,340 px), their rows shrink, and the
  thumbnail is 0.72 of the row (the overview's top-track share), at most 46 px and never less than the overview's
  40 px (40 px in a 49.8 px row at 1024 px; `/code-review`, 2026-12-15). The skeleton's rows take the same sizes.
  The #1 tile's overlaid text is the overview's #1 tile's (one component). On the overview and below 1024 px (one
  column: tablets and phones) the thumbnail is 40 px.
- **Long names** (owner, 2026-12-15, review 9): a name or sub-line that doesn't fit keeps one line and ends in an
  ellipsis (CSS only: the text itself stays whole); its full text is in `title`, so a desktop shows it on hover, and
  screen readers read the whole text, once (the `title` adds no second announcement; e2e `home.spec.ts`). The lead
  tile's overlaid name and sub-line do the same.
- **Cover art** (M12, ADR-0022): every entry has a `surface-2` square with its initials (two letters, 13 px 600,
  `muted`). Its cover, if it has one, loads once it is near the window and fades in over them in 150 ms, in the same box,
  so nothing shifts; one that isn't square is cropped to the box. A cover that can't be shown leaves the initials, without
  a message, and is tried again when the list next refreshes. It has no text of its own: the name is beside it.
- **Lead entry** (the artists and albums cards; in the "Show more" dialog every list, the tracks too): rank 1 is a
  feature tile at the top of the card: a **square** cover as wide as its column (a big picture: the cover's 500 px size, a
  row's is the 250 px one) with the name
  (20 px 600, `on-art`), the sub-line and the plays (13 px, `on-art` at 85 %) over its bottom, on a dark gradient
  (owner, 2026-12-15, layout A): `art-shade` at 72 % under the text, fading to transparent over the 40 px above it, so the text
  keeps a contrast of at least 4.5 : 1 over any art, a white cover included (measured, e2e `home.spec.ts`). The
  placeholder's initials sit in the square's middle. The square is always as wide as its column, no empty space
  beside it (owner, 2026-12-15, replacing "the largest square that fits"). The lead's column ends level with the
  ten-row columns beside it, on the overview and in the dialog, with no empty space under any list: on the
  overview the columns keep the reference's 1 : 1 : 1.3 and the top tracks' rows take the height that levels them;
  in the dialog the three columns are equal and every row takes the height that levels them ("Show more").

### Modals

Native `<dialog>` opened with `showModal()` (focus trap and inert background for free). Radius `xl`,
`shadow-float`, the `scrim` with a 4 px backdrop blur behind. Widths: 480 px (confirm), 640 px (forms), the top
lists' "Show more" columns of 0.2832 × the overview's content (396.5 px at 1920 px, the dialog 1,277.4 px; less
where the window's height asks, keeping 32 px above and below, at least 68.5 rem where the window allows it, at most
the window less 64 px; 75 rem with one column at 768–1023 px). A header (title, close icon button), a scrolling body, a footer with the
actions right-aligned, primary last. Esc and the close button close it; a click on the scrim (pressed there too, not a
drag that ends there, nor a double click's second click) closes it only when nothing is unsaved; with unsaved changes the theme editor [asks](#unsaved-changes) on Esc, the close button and Cancel. Focus returns to
the control that opened it, without scrolling to it. On phones a modal is a bottom sheet, full width, up to 90 % of the height, with a grab
handle; the large one is full screen.

**Only the modal scrolls** ([#153](https://github.com/tilnp/cassetta/issues/153)). While one is open the page behind keeps its position, and has it again when the modal closes. One exception: when a
restore has started, the page scrolls to its progress if that is out of view.

- **The lock** is one CSS rule that holds while a modal is open (`html:has(dialog:modal)`), so nothing can stay locked. Scrolling on past the end of the modal's body doesn't
  reach the page (`overscroll-behavior`).
- **No shift sideways.** The page's scrollbar goes meanwhile. Where it takes up space, the page gets padding on the right, exactly as wide; what is fixed to the right edge keeps clear
  of it too (`--page-gap`). With scrollbars that lie over the page, as on phones and most Macs, that is 0. Not a `scrollbar-gutter`: the scrim doesn't cover it, so it shows as a
  bright strip (owner, 2026-12-27).
- **Limits:** if the window or the page changes size while a modal is open, the padding follows a moment later, so the page can move behind the scrim. The scrollbar's width is measured before the modal opens, so after zooming in between
  it is right again only once the modal closes. After closing nothing is left of it. Safari leaves the scrollbar out of media queries: where it is always shown, in a window less than its width (about 15 px) above a breakpoint, the page's layout changes
  while a modal is open (accepted by the owner).
- **One over another:** only the question about unsaved changes opens over a modal. Each has its scrim, and the space for the scrollbar stays until both are closed.
- **The keyboard:** focus starts on the close button, in the question on "Stay". While the body is taller than its place it is a Tab stop, named "Content of" and the title, with the
  focus ring inside its edge, over what scrolls past: one Tab, and Space, Page Down, the arrows and End scroll it. That is checked again when its content or the window changes size. If it stops scrolling
  while it has the focus, it keeps it, so the focus stays in the modal. A short body is no Tab stop.

Modals are for confirming, for short tasks, for help with a setting, and for a closer look at something on the page (the top 25). One a
person may want to link to or go back from keeps its state in the URL (`?top=artists`): back closes it, a reload
reopens it. A settings section stays a page.

### Unsaved changes

When it asks and why: ADR-0005. One 640 px modal, on phones the sheet, for every form of Settings and the theme editor. A sentence, then "Stay" (secondary, has the focus) and the other button (danger):

| What is unsaved | Title | Text | Button |
|---|---|---|---|
| Something changed, or again after a save that is done | Discard unsaved changes? | What you changed here isn't saved. | Discard changes |
| A save has failed meanwhile | Discard unsaved changes? | Saving didn't work. Your changes aren't saved. | Discard changes |
| Something changed since a save that runs | Discard unsaved changes? | Your save is on its way. What you changed since then isn't saved. | Discard changes |
| Only a save that runs, after 300 ms | Leave before it is saved? | Your changes are still being saved. If you leave now, you won't see whether that worked. | Leave anyway |

- **Esc, the close button and a click beside it** are "Stay". The focus goes back to where it was before the click or the key, such as the field, not to the link.
- **While it is open** the words change with the save, and a screen reader hears them. Once everything is saved it closes and goes on.

### Keyboard shortcuts

What they are and when they work: ADR-0036. The keys are in `web/src/shortcuts/registry.ts` and in the [guide](usage.md#keyboard-shortcuts).

- **The list** is the 640 px modal, on phones the sheet: one group per page, then "Always, also when they are off", only with what the viewer has. A row has the text at the left and the keys at the right, 33 px high, so
  the whole list fits a window of 940 px. At its end, after a line, "Turn keyboard shortcuts on or off" leads to the switch, which gets the focus.
- **A key** is a `kbd` of 24 px with a `control-border` edge on `surface-2`, 12 px medium; an arrow is 16 px. Letters are capitals, as on a keyboard. Arrows, "?" and "Esc" have a name for screen readers.
- **Above the groups** a box says when the shortcuts are off, or don't work because the setting isn't known yet. On a touch screen a `muted` line says that they need a keyboard.
- **Focus:** a page's or a tab's shortcut moves it to that link, as a click does. A time frame, a period and its kind leave it where it is, and a line that is only read out says the choice.
- Nothing on a page itself names a key. Only the list does, and the hint at the switch names "?".

## "Show more" in the top lists

Owner, review of PR #12 (2026-12-14); replaces the in-place "Show more" and the "View all" pages:

- **On the overview** the top artists and top albums show their top 5 (the lead tile and four rows), the top tracks
  their top 10 (ten equal rows, no lead tile), so the three columns end at the same line. Side by side (from
  1280 px) the three cards are as tall as the tallest, the artists' or albums' (their square art is as wide as the
  column). Only the top tracks show rank numbers here (owner, 2026-12-15).
- **Show more** is a ghost button in each card's header, right (`muted`, 13 px 500), shown when the list has more
  entries than it shows and the viewer may load the top 25 (`GET /api/viewer`'s `topListLimit` ≥ 25: always for the
  admin; for a guest only with the guest access toggle "Show more (top 25)", off by default). Its name says which list
  ("Show more top artists").
- **It opens the large modal** titled like the card ("Top artists", the timeframe's label after it in `muted`) with
  the top 25 of that kind for the same timeframe, in three columns that end level: ranks 1–5 in the first (the lead
  tile with its big picture, as wide as the column, and four rows, for every list: the tracks' #1 gets the big
  picture here too, while on the overview it stays a row the size of the others), 6–15 in the second, 16–25 in the
  third, every row with its rank. Three equal columns (owner, 2026-12-15, review 7; replacing 1 : 1.3 : 1.3), and
  every row a sixth of a column and the 8 px under the art, so the square (as wide as its column) and four rows are
  as tall as ten rows (Lead entry): a column c wide is (5 / 3)(c + 8 px) tall. Fewer than 25 fill the columns in the
  same order.
- **Its size** (owner, 2026-12-15, review 12, the final sizing; replacing review 11's 0.3 × content, review 10's
  dialog a tenth wider than the content, review 9's sized to the window, and before them the fixed 68.5 rem): from
  1024 px a column is 1.18 × the original 336 px, scaled with the overview's content (`max-w-content`): 0.2832 ×
  content (0.24 × 1,400 px is 336 px), 396.5 px up to a 1920 px window (rows of 67.4 px; the overview's top tracks'
  rows are 55.6 px), 419.1 px from 2560 px (rows of 71.2 px). The dialog is three columns, two 24 px gaps and the
  body's 2 × 20 px padding wide: 1,277.4 px and 1,345.4 px, never wider than review 11's. Where that dialog is too
  tall for the window with 32 px (2 rem) above and below, it shrinks to fit: the header is a fixed 57 px (3.5 rem +
  its 1 px border) and the body's padding 40 px, so a column is then 0.6 × (height − 64 − 57 − 40) − 8 px (396.5 px
  columns need a window 836 px tall, 419.1 px ones 873 px). It is at least 68.5 rem (21 rem columns: a window
  shorter than about 735 px scrolls the body, and a scrollbar that takes room narrows the columns by a third of its
  width) and at most the window less 64 px, which wins in a window under 1,342 px wide (1,216 px at 1280 px, columns
  376 px), and under 1,160 px even over 68.5 rem (960 px at 1,024 px, columns 290.7 px). Where it is narrower than
  its columns ask, they narrow, their rows with them, still level: they follow the dialog's body, a container. Below
  1024 px the header grows around the close button (40 px on a touch screen), as before; from 1024 px it is a fixed
  57 px, which the height fit counts on. Measured with full lists: at 1920 × 930 and 1920 × 1080, columns 396.5 px,
  the dialog 1,277.4 × 771.1 px; at 2560 × 1300, columns 419.1 px, the dialog 1,345.4 × 808.9 px; at 1920 × 800
  (the height bounds it), columns 375.4 px; at 1280 × 900 (the width bounds it), columns 376 px. No scrolling in
  any of these.
- **URL state:** opening adds `top=artists` (`albums`, `tracks`) to the address, keeping the timeframe; back closes
  it, a reload or a shared link opens it. Closing (Esc, the close button, a click on the scrim) goes back when the
  page opened it, else removes the parameter in place. A `top` the viewer may not use (a guest without show more, a
  kind that isn't one) is removed from the address.
- **Focus:** `showModal()` traps it; it starts on the close button and returns to the list's Show more button.
- **States:** while the 25 load, the columns hold skeleton rows (and the lead skeleton) in the same places; an error
  is the error box inside the body with Retry; no entries is the list's empty line.
- **Phones (< 768 px):** full screen, the entries in one scrollable column in rank order (the lead tile square, as
  wide as the column), the same separator between every pair of entries (ranks 5 | 6 and 15 | 16 too, where a
  column starts from 1024 px).
  At 768–1023 px it is the large modal with one scrollable column.
- Why a modal now: the overview fits one screen, and the top 25 is a closer look at the same lists, not a place of
  its own; its URL state keeps deep links and the back button working, the reasons a modal was ruled out before.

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
- **A failed refresh:** the error states show only while there is nothing to show. When asking again in the background
  fails, what is shown stays, unsaved input too (owner, 2026-12-23).
- **Busy (409):** the error box in `warning` tone, saying what's running.

## Pages (iteration 1)

- **Home (`/`, the page titled "Overview"):** laid out like the reference screenshots (owner, review of PR #12):
  a centred container 87.5 rem wide (1,400 px with its 32 px padding: 1,336 px of content), its `h1` visually hidden
  (the sections' headings carry the page). It aims to fit a maximized browser window without scrolling: a 1920 × 930
  viewport on a 1920 × 1080 screen (owner, 2026-12-14), and a 2560 × 1300 one on a 2560 × 1440 screen (Scale on
  large screens). The e2e fit tests check both (Fit, below).

  ```
  ┌──────── all-time stats (2) ────────┐ 32 ┌──────────────── Activity (3) ────────────────┐
  │ 144,000 Minutes    48,000 Plays    │    │ Mon ▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪ │
  │ 11,200 Tracks      60.0 Average …  │    │ Wed ▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪ │
  │ 10,100 Albums      800 Days active │    │ Fri ▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪ │
  │ 6,100 Artists      120 Longest …   │    │ Sun ▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪▪   │
  │                   2 Jul – 29 Oct … │    │ Current streak · 3 days      Less ▪▪▪▪▪ More │
  └────────────────────────────────────┘    └──────────────────────────────────────────────┘
                       [ Day | Week | Month | Year | All | Custom ]
  ┌─ Top artists ─┐ 24 ┌─ Top albums ──┐ 24 ┌──────────── Top tracks (the rest) ────────────┐
  │ ▢ square lead │    │ ▢ square lead │    │ 01 … 10, ten rows                              │
  │ ▢ #2 … #5     │    │ ▢ #2 … #5     │    │                                                │
  └───────────────┘    └───────────────┘    └────────────────────────────────────────────────┘
   1 : 1 : 1.3; the tracks' rows level the three columns
  ```

  - **Top row ratio 2 : 3.** The all-time stats take 2 parts of the width and the heatmap 3, with a 32 px gap: the
    reference's layout gives them `flex: 1` and `flex: 1.5` in a 1,336 px row, and its screenshot measures 523 px
    and 781 px (1 : 1.49). Side by side from 1280 px; below that, stacked (stats, then the heatmap at full width).
    When the viewer may not see the heatmap, the stats take the full width.
  - **Top lists 1 : 1 : 1.3, as in the reference** (owner, 2026-12-15, review 6: 1 : 1 : 2.1 made the tracks too
    wide; at most 1 : 1 : 1.5, never beyond 1 : 1 : 2), 24 px gaps: a lead column is `(100cqw − 3rem) / 3.3` of the
    lists' width, the tracks take the rest. All three end level with no empty space under any list: the artists'
    and albums' rows are 48 px, and the tracks' ten rows are as tall as the lead's square art (its column less the
    card's padding 2 × 16 and border 2 × 1), the 8 px under it and four rows: `(lead − 1.5rem − 2px + 4 × 3rem) /
    10`. At 1920 px 390.3 : 390.3 : 507.4 px with tracks' rows of 55.6 px, at 2560 px 414.5 : 414.5 : 538.9 px with
    58.1 px. The reference: `1fr 1fr 1.3fr` in a 1,336 px row (390 : 390 : 507 px at both 1920 and 2560 px), every
    row 57 px, its lead cards' titles above them and its tracks' card padded, which levels it within 6 px.
    At 768–1279 px artists and albums side by side and the tracks below at full width (48 px rows); one column on
    phones.
  - Vertical rhythm: 24 px from the top row to the picker, 16 px from the picker to the lists; the cards' padding
    16 px, 8 px under their titles (Cards); the ranked rows 48 px (the top tracks' taller from 1280 px). The lists
    keep 5 / 5 / 10.
  - **Fit:** with full lists, for the admin and a guest, the overview is 946.3 px tall with the heatmap and 874.3 px
    without at 1920 × 930, 970.5 px and 898.5 px at 2560 × 1300 (no footer). Everything fits without scrolling
    except 1920 × 930 with the heatmap, which scrolls 16 px (owner, 2026-12-15, review 7: accepted, option (e)). The
    e2e fit tests pin each height within 1 px, so it can't grow unnoticed.
  - **All-time stats** ("All time", only when the viewer may use all time): no card, the heading then the inline
    stats, rows 8 px apart, 32 px between the columns: the figure (20 / 28 600, tabular) and its label after it on
    the baseline (14 px `muted`), as in the reference. The order (owner, 2026-12-15, review 8, replacing the final
    review's, which had artists fifth and albums seventh): minutes listened, plays, tracks, average daily plays,
    albums, days active, artists, longest streak, so the longest streak, which has a date line under it, is always
    the bottom-right tile. The layout (owner, 2026-12-14):
    - **Beside the heatmap** (from 768 px, also stacked above it below 1280 px): 2 columns × 4 rows, filled row by
      row (minutes, plays | tracks, average daily plays | albums, days active | artists, longest streak).
    - **Without the heatmap** (from 768 px): the stats spread across the row, filled column by column (owner,
      2026-12-15, review 8), so each column holds the pair a row holds beside the heatmap: 4 columns × 2 rows when
      the block is 56 rem wide or more (from a 1024 px window: four 200 px columns hold the widest tile), minutes,
      plays | tracks, average daily plays | albums, days active | artists, longest streak; else 3 columns × 3 rows,
      minutes, plays, tracks | average daily plays, albums, days active | an empty cell, artists, longest streak, so
      the longest streak sits in the bottom-right cell. The block's width decides (a container query), not the
      screen's. Each row is as tall as its own tiles (the longest streak's row has its date line).
    - **Phones** (< 768 px), with or without the heatmap: the same 2 columns × 4 rows, row by row, the longest streak
      the bottom-right tile (owner, 2026-12-15, review 7, replacing 5 | 3). In a 163 px column the label goes under
      its figure (always, not only when a long figure would push it there), so a tile's height doesn't depend on the
      number and the skeleton keeps the loaded layout.

    The longest streak's dates ("2 Jul – 4 Dec 2026", 13 px `muted`) are a line under it only when the API gives
    them (a guest without the heatmap gets the length only, ADR-0014). Its skeleton is the same layout with a block
    for each figure; from 768 px the block gives way to the label (from 4 rem down to one digit), so a wide system
    font doesn't push a label onto its own line only while loading.
  - **Minutes listened** is a button (figure and label): each press shows the next unit, minutes → hours → days,
    always starting in minutes (not remembered). Its name says what a press does ("Listening time: 1,234 hours.
    Show in days"), and the new value is announced (`aria-live="polite"`).
    Its figure is `accent`, not underlined (owner, 2026-12-15, review 7), which says it can be pressed: 5.2 : 1 on
    `bg` in light, 8.4 : 1 in dark (4.8 and 7.0 on its hover's `surface-2`); the pointer cursor and the focus ring
    as every button.
  - **Average daily plays** is plays ÷ calendar days (ADR-0014): for all time from the first listen's day to today.
  - The picker drives the top lists only; the stats and the heatmap are always all time.
- **Refresh** (owner, question 47): an open overview keeps current. The stats, the heatmap and the top lists (the open
  "Show more" too) are fetched again every 15 minutes while the tab is visible and each time it becomes visible; never
  while it is hidden. What is shown stays until the new answer arrives, and when none does (View states).
- **A guest with no timeframes:** when the admin allows guests no overview period (`GET /api/viewer` lists none of
  the overview's kinds), the overview is one empty state, in place of the stats, picker and lists (no empty grid, no
  skeleton of them): the bars icon, "Nothing to show yet", "The owner hasn't made any statistics public." Its
  skeleton is the same box, since the viewer answer decides which one shows.
- **Timeframe picker:** one segmented control, centred: *Day · Week · Month · Year · All · Custom*. Day, Week, Month
  and Year are rolling windows (the last 24 hours, the last 7, 30 and 365 days, `last-24-hours` … `last-365-days`),
  labelled simply; each segment's `title` names its window ("Last 30 days"). The calendar kinds and the `‹ ›` stepper
  are not on the overview (they are Rewind's). Custom shows two date inputs and Apply to the right
  of the control, on the same row (owner, 2026-12-15: the lists keep their space), each label before its input
  ("From", "To"); the row stays centred (a guest's are month inputs, first and last month, since a guest's range is
  whole months). An entry error shows under the row. Kinds
  the viewer may not use are absent, and the skeleton has as many segments as the viewer will get. The timeframe is
  in the URL (`?timeframe=last-30-days`); without one, or with one the viewer may not use on the overview or that
  doesn't parse, it is Month, else Year, else All, else the viewer's first overview kind.
- **Timeframe picker on phones (< 768 px):** the same control at full width, the segments sharing it equally (six
  short names fit 288 px), so every kind stays visible; the custom range wraps to the next row, its inputs side by
  side with their labels above, Apply under them.
- **Heatmap:** the card titled "Activity", plays per day from the all-time heatmap (only when the viewer may see it
  and all time), up to today: week columns (Monday first) × 7 rows of 11 px square cells (radius 2, 3 px gaps) in
  `heat-0…4` (no plays, then the quartiles of the shown days with plays). The last column ends with today: no cell
  after it. As many weeks as fit the card's width (a wider screen shows more history, a phone less), never a
  sideways scroll; the block of weekday labels and grid is centred in the card, so the margins left and right of it
  are equal. Weekday labels on every second row: Mon, Wed, Fri, Sun. No month labels (the tooltip names the day).
  Under the grid, aligned with its edges: the current streak bottom left ("Current streak · 3 days"), the legend
  bottom right ("Less", five cells, "More"), or under the streak where the card has less than 20.25 rem for them (phones under 390 px). One tab stop; arrow keys move a focused day (Home/End: the week's first
  and last), whose date and plays show in a tooltip and are announced. Cell colour is never the only cue: the
  tooltip and the announcement carry the number. Its skeleton is the card with a block the grid's size.
  - **The tooltip** (owner, 2026-12-15, review 7; as in the reference): shown for the hovered square (a mouse), the
    tapped one (a phone: a tap picks the day) or the focused day (the keyboard); a tap elsewhere, the pointer
    leaving, the focus leaving or Esc closes it (Esc until the day moves again). Whichever moved last decides: an
    arrow key shows the focused day, also with the pointer resting on another. It floats above the page: in the
    page's body (in a modal: in the modal, which covers the body), fixed, so the card never clips it; over its square, 6 px above it (below only when there is no
    room above), centred on it but kept 8 px inside the window, placed again on scroll and resize. Two lines, 12 px,
    `fg` background and `bg` text, `shadow-float`: the date without its weekday ("4 Dec 2026", 600) and the plays
    ("1,234 plays", "1 play", "0 plays"). It ignores the pointer and has no transition (under reduced motion the
    global rule would slide it for an instant from where it mounts). The square's accessible name keeps the full
    information, the weekday included ("Fri, 4 Dec 2026: 1,234 plays").
  - **A day opens its week in Rewind** with a click or Enter (M10); on a touch screen the first tap shows its tooltip, a
    second on the same day opens it. Where a guest may not open the week, its month opens. One that isn't over yet
    opens too: its page says when it is available (owner, 2026-12-26). Where the viewer may open neither, the day only shows its tooltip. The square's description says what
    it opens ("Opens Week 49, 2026"). The tooltip doesn't: it keeps its two lines (owner, 2026-12-26).
  - **An info button** beside the card's title, "About the days", says that a click opens the day's week (or month) in
    Rewind. Only for a viewer who may open weeks or months; the admin always has it.
- **Rewind (`/rewind/2025`, `/rewind/2025-03`, `/rewind/2025-W14`, `/rewind/all`; M10, ADR-0033, ADR-0034):** a period as a collage of cards under
  a header. `/rewind` leads to the newest available period of the first kind the viewer may open, in the order year, month, week, all time.
  - **Header:** the title ("2025", "March 2025", "Week 14, 2025", "All time") is a button that opens the picker; under it a line that is always
    there, so the header is as tall for every period: a week's days ("31 Mar – 6 Apr"), "Preview up to 26 December", or "Upcoming". Then the
    stepper (`‹ ›`, none for all time) and the kinds as a segmented control, only those the viewer may open. On phones the header stays at the top while the page scrolls;
    there is no swipe. The [keyboard shortcuts](#keyboard-shortcuts) step and change the kind too.
  - **Picker:** a popover under the title (24 rem; on phones as wide as the page): years, a year's months, or a year's weeks under their months. A period without listens is dimmed
    but opens; what the viewer may not open is disabled. The upcoming one is last and marked. Esc, a press elsewhere, leaving it with the
    keyboard and another period close it; a press on anything in it doesn't. At the first and last year the buttons stay focusable.
  - **Collage:** 4 columns from 56 rem of content, 2 below, 1 on phones narrower than about 340 px; rows of 11 rem, 16 px gaps. Each card names the
    sizes it is made for, and `pack` chooses among them so that no row has a hole; the same cards always give the same layout. The main card comes
    first at 2 × 2; the others keep their order (`CARDS` in `pack.ts`) as far as the rows allow. A card never cuts a figure, a date or its title, in
    any system font: names are shortened (whole in their `title`), figures get smaller (`fit.ts`, by the widest font a system is likely to have), titles and dates wrap, and a comeback
    leaves out a date that has no room.
  - **Cards:** the usual frame and title; only the cover wall shows no title, just its covers edge to edge (their names on hover and for screen readers). Dates are as exact as the server
    sends them. Listening time is in `accent`, as on the overview.
  - **Bar charts** (days, months, years, hours, weekdays; our own, ADR-0005): the busiest bar in `accent`, the others in `control-border`. The line above
    names the busiest bar until another is pointed at, tapped or reached with the arrow keys ("March 2025 · 1,234 plays · Good Life · OneRepublic"). One tab stop. A bar
    whose month or year isn't over has "so far" under its label and in its name (owner, 2026-12-26).
  - **A track and its artist on one line** are separated by a dot, as are the plays: a comma reads like a second artist (owner, 2026-12-26).
  - **Entrance:** the cards rise in one after another, 30 ms apart, when a period opens, and the large figures count up (Motion, above); not when it is read again or a card changes its place, and not under reduced motion.
  - **States:** the skeleton is the header and the first cards' places. "No listens in March 2025" leads to the nearest periods with some. An upcoming period says when it opens
    ("December's Rewind is available on 1 January."). A guest gets one text for whatever they may not open ("This Rewind isn't available").
- **Info button** (`InfoButton`): a 16 px "i" in a circle, `muted`, 24 px to press. Its popover (`surface`, border,
  `shadow-float`, 13 px, at most 18 rem and never wider than the card) opens with a click, a tap or the keyboard, and
  while a mouse is on the button or on the text. Esc, a click elsewhere and leaving it with the keyboard close it. A
  screen reader reads the text out when it opens.
- **Help button** (`HelpButton`): for an explanation that needs more room than the info button's line. A 16 px "?" in a circle, `muted`, 24 px to
  press (40 px on coarse pointers), beside a setting's label or a group's legend, never in its name; its own name is "Help: Single days". A click, a tap or the
  keyboard opens a 640 px modal titled like the setting; nothing opens on hover.
- **Sign in (`/login`) and first-run setup (`/setup`):** a centred 400 px card on `bg` with the brand mark above it;
  the navigation still shows, so the way back is obvious.
  - *The first password,* for every visitor while none is set: one line that says where the code is, then the fields Setup code, New password and Repeat the password, and "Set the
    password". A wrong code or a refused password is said at its field, which gets the focus. Then the username's step follows in place, with the focus in its field.
  - *Over plain HTTP* a box in `warning` tone stands above the fields, before anything is typed: the page isn't encrypted. At `localhost` it is one `muted` line, about Safari. Neither
    shows over HTTPS, or when the server runs without secure cookies on purpose.
- **Import:** the Data page of Settings (owner, PR #11: inside the settings layout like every other section, the
  section index showing with Data marked); `/import` redirects to `/settings/data`, and the import in progress and
  its report keep their job in the address (`/settings/data?job=N`). A dropzone
  card (dashed `control-border`, radius `lg`, the tray-in icon, "Drop the export
  zip here or choose a file", the limits in a caption); a chosen file becomes a row (name, size, Remove) and the
  primary "Upload"; the upload is a 6 px progress bar (radius 3, `accent` fill, percentage in tabular figures,
  `role=progressbar`); the running job and the report reuse stat tiles (inserted, duplicates, rejected) and a table
  of rejections per reason.
- **Backup and Restore** (M9): two more parts of the Data page's card, each a title, one or two lines of `muted` text and one button.
  - *Backup:* "Download a backup" starts the browser's own download; a line says that it started, or why not.
  - *Restore:* "Restore a backup…" opens a 640 px modal: what is lost, "Download a backup" once more, the file, and a field in which "replace" is typed.
    Only then is the danger button "Replace everything" enabled. Another user's backup asks once more in place ("Replace the account too"). A click on the
    scrim doesn't close the modal once a file is chosen.
  - The running restore is a progress bar under the button, in listens, then without a number while everything is checked. The outcome stays there: when, how many
    listens and from which backup, or what failed and "Nothing was changed."
  - *On the setup page* a second card, "Restore a backup", has the file and "Restore", without a typed word: there is nothing to lose. Success leads to the
    overview.
- **Settings, for everyone:** one tabbed layout for the admin and a guest (owner, 2026-12-15, review 7), each tab a
  page with its own address. The admin's tabs, in this order: Appearance, Account, Sync, Schedule, Timezone, Guest
  access, Rewind, Cover art, Data (`/settings/appearance`, `/settings/account`, `/settings/sync`, `/settings/schedule`,
  `/settings/timezone`, `/settings/guest-access`, `/settings/rewind`, `/settings/cover-art`, `/settings/data`); a guest's: Appearance, Sign in
  (`/settings/sign-in`); `/settings` opens the viewer's first. Two columns at ≥ 1024 px: the section index on the
  left (links to the tabs, the current one marked `aria-current="page"`), the tab's page on the right, max 48 rem; on
  phones the index is a horizontal row of links under the title that scrolls sideways, and the current tab is
  scrolled fully into it whenever it changes (a tap, a key, the page's load; `scrollIntoView` with `nearest`,
  smooth unless reduced motion). The `h1` is "Settings"; the document title names
  the tab ("Sync · Settings · Cassetta"). A page is as tall as its own content: it scrolls only when
  that is taller than the window. Old links land on their page: `/settings#sync` → `/settings/sync` (each old
  section id; `#listenbrainz` → `/settings/account`), `/settings?job=N#data` → `/settings/data?job=N`, `/import` →
  `/settings/data`, `/settings/info` → `/about`. An unknown section is not found.
  - **A guest's tabs:** *Appearance* (below) and *Sign in* (the sign-in form, the same as `/login`'s). No admin
    tab, not even disabled, and no request for the admin settings. A guest at an admin-only address (a bookmark, an
    ended session, the admin's sign-out) is sent to `/settings/sign-in?next=` that address, its search kept (an
    import's `?job=`), and signing in goes back to it; the admin at `/settings/sign-in` goes to its `next`, else to
    the first tab.
  - **Appearance** (both viewers, first; ADR-0035): one group of radios, "Automatic (system)", the eleven built-in themes in the order above and one's own, in two columns from 640 px, read row by row, else in one. So the first twelve are six pairs (owner, 2026-12-30). Each has a swatch: a small card on the theme's
    background with a line of its text and one of its accent; Automatic shows both defaults. A choice counts at once, without a Save; the admin's is stored first, and if that fails the choice goes back and says so.
    Before the admin's first choice, the page may have a theme that a guest made in this browser: it isn't on the admin's list, so a line names it.
    - **One's own** come last, each on a line of its own with Edit, Export and Delete (which asks first). Below: "New theme", from the current theme's colours, and "Import theme". A line says where they are
      kept: for a guest "in this browser only", or not at all where the browser refuses.
    - **The editor** is a 640 px modal. At its top a sample of the page in the new colours, which stays there while the rest scrolls, so on a phone too it is in view whatever is changed (owner, 2026-12-30). Then the name, the
      six colours as a group of radios, and the chosen one's hue, saturation, lightness and hex code. Not the browser's colour field: on a phone it opens over the sample. A strip under each slider shows
      where it leads. The page behind keeps its colours until the theme is saved.
    - **Contrast:** one line per text colour that is hard to read, at its worst place, with the ratio. An unreadable one is an error at its hex code; saving leads to it.
    - Reset goes back to what the editor opened with. A click beside it doesn't close it once something is changed; Esc, the close button and Cancel [ask](#unsaved-changes).
      While it saves, its fields can't be changed, because it closes after that.
    - **Keyboard shortcuts** (ADR-0036) are a card of their own under the themes: one checkbox, which counts at once like a theme, with the same line on where the choice is kept.
  - **The admin's pages:** *Appearance*; *Timezone*; *Guest access* and *Rewind* (both below); *Sync* (start a sync, the latest runs);
    *Schedule* (scheduled syncs and their interval); *Cover art* (whether covers are fetched and shown, and what is sent
    to the Cover Art Archive for it, ADR-0022); *Data* (the import, above; Backup; Restore);
    *Account* (the ListenBrainz account, read-only, Change the password, and Sign out; a failed sign-out says so in place, a signed-out
    admin lands on Sign in, which would bring them back to Account).
  - **Change the password** (ADR-0015): Current password, New password, Repeat the password, the last two and their messages the same as on the setup page. A wrong current password or a refused
    new one is said at its field, which gets the focus, and what was typed stays. After a success the fields are empty and a line says that all other devices are signed out; it goes away with the next
    letter typed. The box about plain HTTP stands above the fields as on the setup page, without the line for `localhost`: who is signed in has a browser that works there.
  - **A form follows what is stored:** it shows a change from another tab or device as soon as the page has read the settings again, and keeps only the choices not saved yet, each
    on its own (`useChoices.ts`). "… saved." goes away with the next choice. A timezone stays chosen while its rebuild runs and after one that failed.
  - **Guest access** has three groups and one Save (owner, review of PR #12; Rewind's from M10, ADR-0034):
    - **Overview periods**, one checkbox each: Day, Week, Month, Year (the rolling last 24 hours, 7, 30 and 365 days, so named), All time, Custom range
      (its hint: a guest's covers whole calendar months, however far back, and Rewind's limits don't apply to it). Day and Week say "Reveals daily listening habits." Below, one line
      says that turning off Day removes that period, but a single day's activity can still be worked out by comparing other periods (ADR-0012, accepted).
    - **Rewind**: Year, Month and Week, each with a number of periods back (0 to 999, counted from the newest one that is over, a year from 25 December; 0 is only that one) or "Every year / month / week"; both are disabled
      while the kind is off, the number also while every period is open. The browser refuses a number out of range on Save. A warning, never a block, when a
      shorter period reaches further back than a longer one, or is on while the longer one is off. Then All time, "Single days" (its hint says that turning it off hides the views by day, not every way to work out a day) and "Listening habits".
      While the clock and the weekdays are both switched off in Settings › Rewind, a note under "Listening habits" says that guests see neither, with a link there.
    - **Revealing details**, each its own toggle: the activity heatmap (it shows plays per day; on by default) and "Show more (top 25)" (off by default:
      without it a guest sees at most 10 entries per top list).
    - **Help** (owner, 2026-12-26): a help button beside a setting whose name doesn't say what guests see. The modal says what they see with it and what without,
      then "Example with made-up numbers": the real cards, not pictures of them. "Single days": plays by day and top days of one March; "Listening habits": the clock and
      the weekdays; "Activity heatmap": the heatmap, whose days open nothing here. "Show more (top 25)" is text only.

    Defaults: overview All time, Year and Month; Rewind the years 5 back and the months 12 back, nothing else.
  - **Rewind** (ADR-0033): "Cards on Rewind", which cards there are, for everyone. One checkbox per card but "In numbers", in the groups Most played, Over time, What
    changed, Milestones and Records, and one Save. The text above says that a card's information may still be in other cards and pages, and leads to Guest access.
    - **Its periods** beside the name, on phones under it: small `muted` tags on `surface-2`, without a border or a tick, as there is nothing to choose. "Plays by day, month or
      year" says how each period is divided ("Week: by day").
    - **What guests get of it** on a line below, by the saved guest access: "Guests: Year. Not in Month, Single days is off". Periods closed to guests aren't listed. It never says
      less than guests see: "On repeat" has "the week only if it is open to guests or still running" where weeks are open and single days aren't. The link
      "Guest access" is there only where one of its switches takes the card, or a part of it, from guests. A card switched off says "Off for you and guests", the cover wall
      without cover art "Not shown, Cover art is off".
    - **Help:** a help button beside each name: a sentence on what the card shows, and the card itself with made-up numbers, plays by… in its three versions. The covers are
      initials, and nothing is asked of the server.
    - Rewind itself never says that a card is switched off, not to the admin either (owner, 2026-12-27).
  - Sync runs are a table (state, started, fetched, new, reconciliation) with the state as a coloured label (text
    plus icon, never colour alone).
- **About (`/about`)** (owner, 2026-12-29; until 0.6 Settings › Info), the same for the admin and guests: one column, at most 48 rem. Everything on it came with the page, so it has no loading, empty or error state, and it opens
  while the server fails and before the setup is done.
  - **Info:** a line on what Cassetta is, then Name (Cassetta), Version (the server's, from the bootstrap element; "dev" in a development build), Source code (the GitHub repository) and License (MIT, the `LICENSE` file there), both links
    opening a new tab, `rel="noopener noreferrer"`.
    Under them the button "Keyboard shortcuts" opens the [list](#keyboard-shortcuts), on every device: a phone can have a keyboard too, and the page can't know.
  - **New in 0.7.0** (the running version): that version's section of the CHANGELOG, built into the page, so nothing is fetched for it; for a release candidate without a section of its own, "Unreleased", as in the release's notes. "Before you upgrade" is left
    out: it is for whoever runs the server. Headings, paragraphs, lists, bold, code and links are drawn by our own components from data, never as HTML; a link opens a new tab, one to a file of the repository that file at this version. Without a section, as in a
    development build, the card isn't there.
  - The ListenBrainz username is never on it: it is in Settings › Account, for the admin only.
- **Not found:** the centred block, with a link home.

## Responsive breakpoints

`< 768` phone (bottom bar, one column) · `768–1023` tablet (rail, one column, two for top lists) · `1024–1279`
small desktop (rail, two columns for top lists) · `≥ 1280` desktop (rail, the overview's stats beside the heatmap,
three columns for top lists). Touch targets are at least 40 px on coarse pointers.

## Accessibility notes

- Landmarks: `banner` (the header with the brand mark); `navigation "Main"` (the rail, or the bottom bar on phones);
  `main` (the skip link's target). No `contentinfo`: there is no footer.
- Every icon-only control has a text name; tooltips repeat it and never hold anything else.
- Every single-character shortcut can be turned off (WCAG 2.1.4, ADR-0036), and none works while text is typed.
- Focus is always visible (2 px `focus` ring, 2 px offset); modals trap focus and return it.
- Colour is never the only signal: status labels carry text and an icon; the heatmap carries numbers in its
  tooltip.
- Reduced motion turns off every transition, the skeleton pulse and all that moves by itself (Motion, above).
