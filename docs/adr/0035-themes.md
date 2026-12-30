# 0035. Themes

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

Until 0.6 Cassetta has one look in two versions, light and dark, and a switch for System, Light or Dark that is kept in the browser. #38 asks for built-in
themes, themes of one's own and a contrast check.

What a theme may do is bounded by earlier decisions. The CSP allows no inline style or script (ADR-0020). Every page meets WCAG AA (ADR-0005). A guest has no
account, only a browser. The page itself is to be cached by a service worker later, for the admin and guests alike (ADR-0030). And a theme file that somebody
passes around is untrusted input.

## Decision

**A theme is one palette, light or dark.** There is no separate switch for the mode. The list is:

1. Automatic, the default ("Automatic (system)" on the page): today's colours, light or dark as the system is.
2. Default light and Default dark: today's colours, whatever the system is.
3. Nine more: Midnight, Violet, Moss, Rose, Graphite, Sand, Mint, High contrast light and High contrast dark. So with Automatic they are twelve, and in two columns none is left alone.
4. Themes of one's own, at most 20.

Built-in themes can't be changed or removed. Whether a theme counts as light or dark, which scrollbars and form fields follow, comes from its background: dark if white has
more contrast on it than black.

**A theme has six colours:** background, surface, border, text, muted text and accent, each `#rrggbb`. Every other colour is calculated from them, in one place
(`web/src/theme/`): hover areas, input edges, the text on the accent, the focus ring, the heatmap's steps, loading blocks and the colours of status texts. The two defaults are the
exception: their 18 colours are written down in the stylesheet, as they were. Text and shade over cover art stay white and black in every theme, as the art is the same.

**Contrast.**

- Every built-in theme meets each pair listed in `docs/design.md`, the calculated colours included; a test checks it. The two high contrast themes reach 7 : 1 for text.
- For a theme of one's own, a pair of its text colours (text, muted text, accent) below 4.5 : 1 is a warning that names the pair and its ratio. It can be saved.
- A text colour below 3 : 1 on the background or on the surface is refused, by the browser and by the server. So no theme, imported or not, makes the page unusable.
- The calculated colours meet their minimum for every theme that isn't refused. One exception: where a theme's background and surface are too far apart for one colour to read well on both, its
  status texts read on each at least as well as the theme's text.

**Where it is kept.**

- **The admin's** own themes and choice are the setting `themes` in the database: `{"active", "own": [{"id", "name", "colors"}]}`. They follow the admin to every device
  and are in the backup (ADR-0019). It is a setting, not a table, so there is no migration (ADR-0029). It never bumps `db_generation` (ADR-0013).
- **A guest's** are in the browser's `localStorage`, and nowhere else.
- **A guest starts with Automatic,** whatever the admin has chosen, and nothing about the admin's themes is ever sent to a guest: the operations are the admin's, and neither the
  viewer (`GET /api/viewer`), the session nor the page says anything about them.
- **The choice made before 0.7** carries over: Light and Dark become the two defaults, System is Automatic. Until the admin chooses a theme for the first time, `active` is empty and each
  browser keeps its own choice. Nothing is written to the database unasked.

**No flash of other colours.** A small classic script in the page's head sets the colours before the browser paints anything. It comes from Cassetta's own origin, as a hashed file of the
bundle, so the CSP stays as it is, and it sets custom properties through the CSSOM, never as CSS text. It reads only the browser's storage: for the admin, the app keeps a copy of the colours in use there, without
the theme's name, and removes it when the browser is a guest's again. The page is the same for everyone, as ADR-0030 needs.

**Theme files.** `{"format": "cassetta-theme", "version": 1, "name", "colors"}`, at most 8 KiB. A file is read in the browser: exactly these members, exactly the six colours, only
`#rrggbb`, a name of 1 to 40 characters without control or invisible ones; anything else is refused, in words that never quote the file. A file of a later version is refused as such. An import only fills the editor, so what it
brings is checked again when it is saved. Themes read from `localStorage` go through the same check.

**A change of theme computes and loads nothing:** no statistic is asked for again.

## Consequences

- One thing to choose instead of two. Who wants other colours by day and by night has only Automatic for it.
- What the token test checks is what the page shows, because built-in themes and one's own go through the same calculation. A theme that starts as a copy of a default differs slightly from it in
  the calculated colours.
- **Accepted limit:** when the theme was changed on another device, or the session ended while the page was closed, the next load shows the previous colours, once, until the server has answered. Avoiding it
  would put the admin's theme into the page.
- The backup's format changes (ADR-0019, version 4), so 0.6 can't restore a backup made by 0.7. 0.6 still starts on the database and ignores the setting.
- The service worker (ADR-0030) has one more file in the shell.
