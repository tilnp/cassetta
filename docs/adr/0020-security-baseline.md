# 0020. Security baseline

- **Status:** Accepted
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
- **Rate limits** on login, import, sync triggers and search.
- **Outbound HTTP** only to an allowlist (ListenBrainz API, Cover Art Archive, archive.org): no user-supplied URLs,
  redirects re-checked against the allowlist, private and loopback addresses refused after DNS resolution.
- **End-to-end builds:** only a binary built with the build tag `e2e` reads `CASSETTA_E2E_LB_BASE_URL` (and, from
  M12, `CASSETTA_E2E_CAA_BASE_URL`) and allows loopback addresses, so Playwright can point it at the fake servers.
  The release binary has neither: its base URLs are constants and the variables don't exist there. A test in the
  default build sets them and asserts the client still targets the real host and refuses loopback.
- **Logs** never contain secrets, session tokens, passwords or hashes; usernames and listen data only where an
  operation needs them for diagnosis, never in error responses (ADR-0025).
- **Dependencies:** `govulncheck` and `npm audit --omit=dev` in `make check`; versions pinned (Go modules, exact npm
  versions with a lockfile).
- **Secrets** only through env or `_FILE` (ADR-0024); `.env` is gitignored and `.env.example` has placeholders.

## Consequences

- A CSP violation in development is a bug to fix, not a header to relax.
- A header test runs on every route (M1).
