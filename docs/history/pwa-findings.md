# PWA: install criteria and today's caching (2026-12-23)

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

  - **Install criteria** (read 2026-12-23: [web.dev](https://web.dev/articles/install-criteria),
    [MDN](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Guides/Making_PWAs_installable), last modified
    2026-12-10, [Chrome](https://developer.chrome.com/blog/update-install-criteria),
    [WebKit](https://webkit.org/blog/16993/news-from-wwdc25-web-technology-coming-this-fall-in-safari-26-beta/), 2025-06-09;
    Edge's own page wasn't read):
    - HTTPS, or `localhost` or `127.0.0.1` (MDN). A plain-http LAN address can't be installed from Chromium's criteria.
    - Chromium: a manifest with `name` or `short_name`, a 192 px and a 512 px icon, `start_url`, a `display` such as
      `standalone`, and no `prefer_related_applications: true`. A maskable icon is recommended.
    - A service worker isn't required to install from the browser's menu (Chrome 108 on mobile, 112 on desktop). For Chrome's
      automatic prompt the pages disagree: Chrome's post says it still needs a `fetch()` handler, web.dev's list for the prompt
      names none. The prompt also needs a click and 30 seconds on the page.
    - Safari needs neither a manifest nor a service worker (Home Screen on iOS, Add to Dock on macOS). Firefox on the desktop
      doesn't install from a manifest (MDN).
    - Without a service worker, an installed app opened offline shows Chrome's own "You are offline" page with the app's icon.
  - **How the app caches today** (checked in the code and against a running server, 2026-12-23):
    - **TanStack Query:** in the page's memory only, no persister (`web/src/api/query.ts`): fresh for 30 s, kept 5 minutes after the
      last use. A reload or a closed tab loses it. A change of role drops every other cached answer (`session.ts`), a change of what
      the viewer may use drops the statistics (`viewer.ts`).
    - **HTTP:** every `/api` answer is `no-store` (`internal/api/router.go`). The shell (`index.html`, any page's address) is
      `no-cache` without an `ETag` or `Last-Modified`, so it is downloaded again each time. Files under `assets/` have hashed names and
      are `public, max-age=31536000, immutable`; any other bundle file is `no-cache` (`internal/api/spa.go`).
    - **Browser storage:** only `localStorage` `cassetta.scheme`, the display preference (`web/src/theme.ts`), and the session's
      HttpOnly cookie. No `sessionStorage`, IndexedDB, Cache API or service worker.
    - **So today** no statistics are on the device once the page is closed. Offline, a page already open keeps what it shows and says
      "Can't reach Cassetta" for anything new; opening or reloading the app gives the browser's error page.
