# 0021. Health checks

- **Status:** Accepted; amended 2026-12-07 (see [Amendment](#amendment-2026-12-07-startup-jobs)) and
  2026-12-23 (see [Amendment](#amendment-2026-12-23-no-lastsync))
- **Date:** 2026-12-04

## Context

The container needs a Docker HEALTHCHECK, and the owner monitors the app with Uptime Kuma. A ListenBrainz outage
is not an outage of Cassetta: the stats still work from the local database.

## Decision

- `GET /livez`: 200 while the process serves HTTP. No dependencies checked.
- `GET /readyz`: 200 when the database answers a trivial query and the migration version matches the binary's;
  otherwise 503. ListenBrainz is **never** checked.
- Both are unauthenticated and return a small JSON body: `status`, `version`, and `lastSync {at, ok}` on `/readyz` (from
  the latest finished run that wasn't `skipped`; `null` before the first). No usernames, paths or error messages. The
  same body is returned with 503, not a problem+json: the health endpoints are the documented exception to ADR-0004.
- `cassetta healthcheck` calls `/readyz` on the local listener and exits 0 or 1, so the distroless image needs no
  shell or curl for its HEALTHCHECK.

## Consequences

- Uptime Kuma monitors `/readyz` (HTTP keyword or JSON query on `status`).
- A failed sync is visible in the admin UI and in `lastSync.ok`, not as downtime.

## Amendment (2026-12-07): startup jobs

A startup job that the stats depend on holds readiness: `/readyz` answers 503 until it is done. The first is the
rebuild of `local_ts` when the binary's rules for the configured zone differ from the stored ones (ADR-0014). The
reason goes to the log ("a startup job is running"), never to the response.

## Amendment (2026-12-23): no `lastSync`

Owner decision (R1): both endpoints return exactly `status` and `version`. Anyone can read them, and when the owner's syncs run
and whether they succeed is no one else's concern. A failed sync shows only in the admin UI. A monitor that read `lastSync`
has to drop it.
