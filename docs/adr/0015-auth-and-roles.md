# 0015. Authentication and roles

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

Cassetta has one owner (admin) and any number of anonymous guests who may view what the admin allows. It is
reachable from the internet behind a reverse proxy, so every request must be assumed hostile.

## Decision

- **Roles:** admin and guest. No accounts for guests, no web signup.
- **Admin credential:** an argon2id hash in `CASSETTA_ADMIN_PASSWORD_HASH` (or `_FILE`), generated with
  `cassetta hash-password`. The password can't be set through the web UI, so there is no "first visitor becomes
  admin" race.
- **Sessions:** random 256-bit tokens; the database stores only their SHA-256 (`sessions.token_hash`), with
  created / expires / last-seen times. The cookie is `HttpOnly`, `Secure` (unless explicitly disabled for plain HTTP
  on a trusted network), `SameSite=Strict`, `Path=/`. Logout deletes the row. Idle and absolute expiry.
- **CSRF:** every state-changing request needs a custom header (e.g. `X-Cassetta-CSRF: 1`) that a cross-site form
  can't send, on top of `SameSite=Strict`, and the server checks `Origin`/`Sec-Fetch-Site` when present.
- **Login rate limit** per client IP with exponential backoff; the same 401 for every failure (ADR-0025). Client IPs
  come from `X-Forwarded-For` only for proxies in `CASSETTA_TRUSTED_PROXIES`.
- **Authorization is enforced in services**, not only in handlers or the UI: guest-visible timeframes, hidden
  entities and admin-only operations are checked where the data is read. A spec-generated test asserts that every
  admin operation refuses a guest (M4).

## Consequences

- Changing the admin password means changing an env value and restarting; existing sessions end when they
  expire or when their rows are deleted (a revoke command can follow later).
- No user table, no password reset flow, no email.
