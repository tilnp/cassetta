# 0014. Time and timeframes

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

"Monday", "March" and "2025" depend on a timezone. SQLite's `'localtime'` modifier uses the server process's zone
(a container is usually UTC) and is evaluated per row. Ranges computed by adding 86,400 s break across DST changes.

## Decision

- Store the raw UTC `listened_at` (never rewritten) and a derived **`local_ts`**: the wall-clock time in the
  configured IANA zone, written as seconds as if that wall clock were UTC.
- One writer: `domain/time.LocalTS(listened_at, zone)`. A timezone change rebuilds the column in one transaction
  under the global job lock (ADR-0017), then runs `ANALYZE` (ADR-0003) and bumps the cache generation (M0: 13.3 s
  for 1M listens).
- Calendar periods are half-open integer ranges on `local_ts` (`[start, end)`), so no DST arithmetic happens at query
  time. Day = `local_ts / 86400`; hour and weekday by integer math; month and year from
  `date(local_ts, 'unixepoch')`. SQLite's `'localtime'` is never used.
- Weeks are ISO weeks (Monday first, week 1 contains the first Thursday).
- A **timeframe** is a preset (last 7 / 30 / 365 days), a calendar anchor (a day, ISO week, month or year), a custom
  range, or all time. The server resolves it to a `local_ts` range; clients never send raw timestamps for stats.
- Which timeframe kinds guests may use is an admin setting, enforced in the services (ADR-0015).
- Tests cover DST spring and fall days, New Year, ISO week 53, and a +5:45 zone.

## Consequences

- One zone for everyone (an admin setting, initialised from `CASSETTA_TIMEZONE`).
- Rolling presets ("last 7 days") are computed from the current wall clock in the configured zone.
