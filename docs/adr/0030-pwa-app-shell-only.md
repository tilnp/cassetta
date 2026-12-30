# 0030. The service worker caches the app shell only

- **Status:** Accepted; not implemented (planned for v0.7.0)
- **Date:** 2026-12-23; amended 2026-12-30 (see [Amendment](#amendment-2026-12-30-themes))

## Context

v0.7.0 is to make Cassetta installable and let it open without a network. The second part needs a service worker, and
a service worker's cache works differently from everything the app stores today:

- The Cache API ignores `Cache-Control: no-store`. Every `/api` answer is `no-store`, but whatever a service worker is
  told to store stays on the disk.
- The cache belongs to the browser, not to a session. It outlives a sign-out, and the admin and a guest in the same
  browser share it. Stored statistics could show a guest hidden artists (ADR-0012, ADR-0015).

Today no statistics are on the device once the page is closed.

## Decision

- **The service worker caches the app shell only:** `index.html`, the hashed files it names, the web app manifest and
  the icons.
- **No `/api` answer is ever stored** by it, for the admin or for guests: no statistics, no viewer or session data, no
  settings. `/api` requests always go to the network. Cover art, once it exists (ADR-0022), isn't part of the shell.
- **Offline, the app opens and says that the server can't be reached.** It shows no statistics.
- The shell and its hashed files are stored and replaced together, so a cached `index.html` never names a file that is
  missing.

## Consequences

- No statistics can be viewed offline. Changing that needs a new decision, which has to solve the shared cache first.
- Signing in or out has nothing to clear in the service worker's cache.
- The CSP (ADR-0020) needs no change: the manifest and the service worker come from the same origin.
- Tests, when it is built: after using the app as the admin, the Cache API holds only shell files and no `/api` address;
  opened offline, the app shows the "server unreachable" state; after an upgrade, the new shell loads with its own files.

## Amendment (2026-12-30): themes

The script that sets the theme before the first paint (ADR-0035) is one of the shell's hashed files. It reads the browser's storage and nothing from the server, and the page holds no user data, so the cached shell stays the
same for the admin and guests.
