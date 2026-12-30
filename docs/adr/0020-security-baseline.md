# 0020. Security baseline

- **Status:** Accepted; amended 2026-12-08 for M6 (see
  [Amendment](#amendment-2026-12-08-outbound-http-and-the-e2e-fake)) and 2026-12-22 (see
  [Amendment](#amendment-2026-12-22-request-bodies-request-targets-and-the-logged-method)) and 2026-12-23 (see
  [Amendment](#amendment-2026-12-23-statistics-at-a-shutdown)) and 2026-12-25 (see
  [Amendment](#amendment-2026-12-25-cover-art)) and 2026-12-29 (see
  [Amendment](#amendment-2026-12-29-the-setup-code-in-the-log)) and 2026-12-30 (see
  [Amendment](#amendment-2026-12-30-themes))
- **Date:** 2026-12-04

## Context

The app is internet-facing behind a TLS reverse proxy and should be treated as a target. Guests are anonymous.

## Decision

- **Headers on every response:** a strict CSP (`default-src 'self'; script-src 'self'; style-src 'self';
  img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`),
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`, `Cross-Origin-Opener-Policy: same-origin`,
  and HSTS when secure cookies are on. Bootstrap data is embedded as `<script type="application/json">`, not inline
  script, so the CSP needs no `unsafe-inline`.
- **Input:** validated against the OpenAPI spec before handlers (ADR-0004); services validate again what the spec
  can't express. Strict JSON decoding (unknown fields rejected, size-capped bodies).
- **SQL:** parameterized only (sqlc).
- **Output:** React escapes by default; no `dangerouslySetInnerHTML`. Server-rendered HTML (the SPA shell) uses
  `html/template`.
- **Rate limits** on login, import and sync triggers.
- **Outbound HTTP** only to an allowlist (ListenBrainz API, Cover Art Archive, archive.org): no user-supplied URLs,
  redirects re-checked against the allowlist, private and loopback addresses refused after DNS resolution.
- **End-to-end builds:** only a binary built with the build tag `e2e` reads `CASSETTA_E2E_LB_BASE_URL` (and, from
  M12, `CASSETTA_E2E_CAA_BASE_URL`) and allows loopback addresses, so Playwright can point it at the fake servers.
  The release binary has neither: its base URLs are constants and the variables don't exist there. A test in the
  default build sets them and asserts the client still targets the real host and refuses loopback. Since 2026-12-25 an e2e build
  can also leave out `Cross-Origin-Opener-Policy`, for the tests in WebKit
  ([ADR-0023](0023-testing-and-definition-of-done.md#amendment-2026-12-25-no-opener-policy-in-the-webkit-tests)); a release build always sends it.
- **Logs** never contain secrets, session tokens, passwords or hashes; usernames and listen data only where an
  operation needs them for diagnosis, never in error responses (ADR-0025).
- **Dependencies:** `govulncheck` and `npm audit --omit=dev` in `make check`; versions pinned (Go modules, exact npm
  versions with a lockfile).
- **Secrets** only through env or `_FILE` (ADR-0024), except the admin's password hash, which is in the database (ADR-0015); `.env` is gitignored and `.env.example` has placeholders.

## Consequences

- A CSP violation in development is a bug to fix, not a header to relax.
- A header test runs on every route (M1).

## Amendment (2026-12-08): outbound HTTP and the e2e fake

M6 implements outbound HTTP in `internal/outbound`, the one client for every request to another server (the
ListenBrainz API now, cover art from M12):

- **URL.** Only `https`, to a host on the caller's allowlist (`internal/lbclient`: `api.listenbrainz.org`), on the
  default port, without user info; anything else fails before a connection is made. Every redirect's request
  passes the same check, at most 5 redirects.
- **Address.** The dialler checks the address it is about to connect to, after DNS resolution, so a name can't
  resolve to one address when checked and another when used. Refused: loopback, private (RFC 1918, unique local),
  link-local, unspecified, multicast, broadcast, carrier-grade NAT, "this network", IETF protocol assignments,
  documentation, benchmarking and reserved ranges; for IPv6, everything outside `2000::/3`, the global unicast
  space (discard-only, site-local, IPv4-compatible and IPv4-translated addresses, SRv6 SIDs, the unassigned space),
  and inside it the IETF protocol assignments (Teredo among them) and documentation (`2001:db8::/32`,
  `3fff::/20`); and IPv4 inside IPv6 (mapped, NAT64, 6to4) when the IPv4 address is one of those.
- **No proxy** from the environment (`HTTP_PROXY` and friends are ignored): a proxy would see the requests and
  would bypass the address check.
- **Timeouts.** Dial 10 s, TLS handshake 10 s, response headers 30 s, the whole request with its body 60 s; the
  response headers are capped. Callers cap the body (`lbclient`: 16 MiB).
- **The e2e build** (tag `e2e`) adds plain `http`, any port and loopback addresses, for the fake servers only, and
  the command `cassetta-e2e fake-lb`, which serves the fake ListenBrainz (`internal/lbfake`) with seeded listens
  for Playwright; M12 adds `cassetta-e2e fake-caa`, the fake Cover Art Archive (`internal/caafake`). None of it exists
  in the release binary, and both packages are linked only into tests and the e2e build. A default-build test sets `CASSETTA_E2E_LB_BASE_URL` and asserts the client still targets the real host
  and refuses loopback; another asserts `fake-lb` and `fake-caa` are unknown commands.

## Amendment (2026-12-22): request bodies, request targets and the logged method

Owner decisions from the iteration 1 fix phase (`fix/http-core`).

- **A JSON body still being received when the server is told to stop** gets an immediate 503, whether its client has
  stalled or keeps sending, and `serve` exits 0: the rule ADR-0018 sets for an upload. Before, any guest could hold the
  shutdown up for its whole 8 s with a stalled `POST /api/session`, and `serve` exited 1.
- **An answer never waits for a body the server doesn't want.** To keep a connection, net/http reads the rest of the
  request's body before it sends the answer, up to the read deadline if the client stalls. So every answer to a request
  whose body wasn't read to its end carries `Connection: close`, and the server reads on for at most 0.5 s after it, as
  ADR-0018 set for uploads. That holds for a client that asked for the close itself too: hanging up at once would reset
  the connection and could take the answer with it (every refusal; a success without a length isn't held up for it). A
  request whose body was read keeps its connection, whatever its status.
- **A client that never reads its answers** doesn't use up the shutdown's 8 s: after 6 s every open connection's writes
  fail, so `serve` still exits 0. An answer that isn't sent by then is lost.
- **`OPTIONS *` is a 200 with an empty body; any other method with `*` is a 400 problem.** The asterisk-form of a request
  target "is only used for a server-wide OPTIONS request"
  ([RFC 9112, section 3.2.4](https://www.rfc-editor.org/rfc/rfc9112#section-3.2.4)), so `GET *` is a malformed request.
  Both pass through the middleware: security headers, request id, access log line. So does a `CONNECT` to an authority
  (`host:port`), which is a 404 problem: Cassetta is no proxy.
- **The request method in a log line** is one of the nine standard methods, else `other`: a method is any token up to the
  header limit (about 1 MiB), so as sent it would put a client's text into the log.

## Amendment (2026-12-23): statistics at a shutdown

Owner decision (R1): a statistic that waits for a database connection or still runs when the server is told to stop gets a 503 at
once, as a sign-in, a sign-out and a body still being received do. Its query is ended, so it doesn't use up the shutdown's 8 s.

## Amendment (2026-12-25): cover art

Owner decisions at the start of M12 (ADR-0022).

- **Hosts.** The archive answers with redirects to hosts that change (`coverartarchive.org` → `archive.org` →
  `dn710609.ca.archive.org`). So a client's allowlist can also name a domain whose subdomains are all allowed, compared by whole
  labels: `*.archive.org` is allowed, `evilarchive.org` isn't. Only the cover client uses it. Everything else stays as in the
  amendment of 2026-12-08: https, at most 5 redirects, and the address checked in the dialler's `Control` hook for every
  connection, after DNS resolution, not by a separate lookup before it.
- **Only JPEG.** What the archive sends is untrusted. Cassetta accepts at most 2 MiB, reads the picture's size first
  (`DecodeConfig`) and refuses more than 1,024 pixels per side or more than 100 scans, and only then decodes it whole. (A
  progressive JPEG can hold thousands of scans of 12 bytes, and each walks the whole picture: 10,000 of them, 120 KB, took
  1.7 s to decode.) Anything that isn't a complete JPEG is dropped. A file from the cache is
  checked again the first time it is served after a start, one file at a time, and trusted from then on as long as its content (by its SHA-256) stays
  the same.
- **Headers under `/api/art/`.** Every answer there, whatever its status, has `X-Content-Type-Options: nosniff`,
  `Content-Security-Policy: default-src 'none'; sandbox` (instead of the app's) and `Content-Disposition: inline`, so stored bytes
  can't act as anything but a picture. An image is always sent as `image/jpeg`, never as the type the archive named. A problem
  stays `application/problem+json`, and a 304 has no `Content-Type` (net/http removes it).
- **Framing.** That CSP has no `frame-ancestors`, so another site could frame a single cover. It can't read it, and a cover has
  nothing to click.
- **The e2e build** reads `CASSETTA_E2E_CAA_BASE_URL` and adds the command `cassetta-e2e fake-caa` (`internal/caafake`). Neither
  exists in the release binary.

## Amendment (2026-12-29): the setup code in the log

One line is an exception to "logs never contain secrets": a new installation logs its setup code (ADR-0015). It is the only way to show it to whoever runs the server and to nobody else.

- It is written once per start, only while the installation has no password, and past the level filter, since `CASSETTA_LOG_LEVEL=error` would otherwise hide the only way in.
- It is in no other line, not even at debug, and in no answer. Its type never formats or logs itself, like the password hash's.
- Whoever can read the log before the setup is done can claim the installation. After it, the code in an old log is worthless.

The database's files hold the password hash, so they are made with mode 0600 (ADR-0015).

## Amendment (2026-12-30): themes

A theme changes colours only, and the CSP stays as it is (ADR-0035). An imported theme file, a theme in the browser's storage and one sent to the API are untrusted: a size limit, exactly the known
members, and colours only as `#rrggbb`. A colour reaches the page through `style.setProperty` on a known custom property, never as CSS text. The script that sets the colours before the first paint is a file of the bundle,
under `script-src 'self'`.
