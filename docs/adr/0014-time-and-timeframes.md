# 0014. Time and timeframes

- **Status:** Accepted; amended 2026-12-07 after the M3 review (see
  [Amendment](#amendment-2026-12-07-zone-rules)), for M4 (see
  [Amendment](#amendment-2026-12-07-timeframe-kinds-for-guests)) and on 2026-12-13 (see
  [Amendment](#amendment-2026-12-13-guest-access-custom-ranges-and-the-heatmap)) and 2026-12-14 (see
  [Amendment](#amendment-2026-12-14-the-last-24-hours-and-overview-and-rewind-periods)) and 2026-12-15 (see
  [Amendment](#amendment-2026-12-15-rolling-windows-average-and-the-last-24-hours-on-a-dst-night)) and 2026-12-23 (see
  [Amendment](#amendment-2026-12-23-the-lint-and-the-hosts-zone)) and 2026-12-25 (see
  [Amendment](#amendment-2026-12-25-rewinds-periods)) and 2026-12-29 (see
  [Amendment](#amendment-2026-12-29-no-calendar-periods-for-guests) and
  [Amendment](#amendment-2026-12-29-the-same-timezone-again))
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

## Amendment (2026-12-07): zone rules

`local_ts` depends on the zone's rules as much as on its name, and the rules change: tzdata releases moved
Paraguay (2025), Egypt (2023) and Kazakhstan (2024). The M3 review found two gaps. The rules came from the
environment: `time.LoadLocation` looks in `$ZONEINFO`, then the system's zoneinfo (`/usr/share/zoneinfo/`, which the
distroless image ships), then `$GOROOT/lib/time/zoneinfo.zip`, and only then the copy `time/tzdata` embeds
(`go doc time.LoadLocation`, go1.27.4). And nothing recorded which rules computed the stored values. So a tzdata
update of the host silently left listens at the old offset, while new listens, `cassetta check` and a rebuild used
the new one. The owner decided (open question 18):

- **One source of rules: the Go toolchain's tzdata.** `domain/time` embeds a byte-identical copy of the toolchain's
  `lib/time/zoneinfo.zip` (`make tzdata`, part of `make gen`; release in `TZDataVersion`, from its `update.bash`)
  and `LoadZone` loads every zone from it with `time.LoadLocationFromTZData`. `$ZONEINFO` and the system zoneinfo
  are never read. `time/tzdata` can't serve here: it hands its data only to `LoadLocation`, after the other sources.
  A test keeps the copy equal to the toolchain's, so a toolchain update brings its tzdata. A lint test
  (`zones-only-in-domain-time`) allows `time.LoadLocation` and `time/tzdata` only in `domain/time`, tests included.
- **A fingerprint of the rules is stored** in the setting `timezone_rules`: the zone, a SHA-256 digest, and the tzdata
  and Go releases. The digest is over the offset the binary gives every instant in [0, 9999-12-31) (the
  `listened_at` range, ADR-0006), found by walking Go's own zone bounds, so it covers the TZif table and the footer
  rule that extends it. Equal digests therefore mean equal `local_ts` for every listen. The releases are stored
  for the log only: a Go or tzdata update that changes no offset of the zone changes no `local_ts` and needs no
  rebuild, and one that does (new rules, or Go reading them differently) changes the digest. A timezone change
  stores the new fingerprint in its transaction.
- **A different fingerprint rebuilds at startup.** After migrating, `serve` compares the stored fingerprint with its
  own for the stored zone. When it is absent or differs, every `local_ts` is rebuilt with the new fingerprint in one
  transaction under the job lock (ADR-0017) with a `db_generation` bump (ADR-0013), then `ANALYZE` (ADR-0003).
  `/readyz` answers 503 until that is done (ADR-0021). The check runs in the background: while another job holds
  the lock it retries (1 s, doubling, at most a minute), and shutdown ends the wait. A fresh database stores its
  fingerprint this way at the first start. A stored zone that isn't one can't heal by waiting: each attempt logs an
  error naming the repair, and the retries go on, so setting a valid zone makes the server ready without a restart
  (the timezone setting must therefore be writable while the server isn't ready).
- `cassetta check` reports `timezone_rules` when the stored fingerprint isn't the binary's for the stored zone (a
  start of `serve` repairs it), besides `local_ts`.

Consequences: upgrading the binary is how the rules change. An upgrade that brings new rules for the configured zone
costs one rebuild at startup (12.3 s with `ANALYZE` at 1M listens, ADR-0013), during which the server is not ready.

## Amendment (2026-12-07): timeframe kinds for guests

M4 names the kinds and stores which of them guests may use:

- **Kinds:** `last-7-days`, `last-30-days`, `last-365-days` (presets), `day`, `week`, `month`, `year` (calendar
  anchors), `custom`, `all-time`. The setting `guest_timeframes` is the JSON list of the kinds guests may use; the
  admin may always use every kind.
- **Default** for a new installation: `all-time`, `year` and `month`. Finer kinds show when and how often the owner
  listened, so a guest gets them only after the admin turns them on (privacy by default).
- **Enforcement:** `services/period.Authorize(ctx, kind)` refuses a guest a kind that isn't in the setting with 403
  (`errs.ErrForbidden`); every stats operation (M7) calls it before it reads anything.

## Amendment (2026-12-13): guest access, custom ranges and the heatmap

Owner decisions on PR #11 (M8a review). Day, week and the last 7 days show the owner's daily habits; so does the
heatmap, which shows plays per day whatever the timeframe.

- **Custom range for guests:** off by default (it isn't in the default `guest_timeframes`). When the admin turns it
  on, a guest's range must start on the first day of a month and end on the last day of a month (whole calendar
  months: 2025-03-01 to 2025-05-31, or one month, 2025-02-01 to 2025-02-28); anything else is 403 for a guest, before
  anything is read (`services/period.Authorize`, which takes the parsed timeframe). A guest's custom range is then
  never finer than the month kind: two ranges differ by whole months, so differencing them shows no single day.
  Like the month kind, a range that includes the current month covers it up to today, and a month in which only one
  day has plays shows that day; the owner accepts both. The admin may use any range. (This replaces a one-month
  minimum span, built first, which a guest could still difference to a day; open question 34.)
- **Heatmap for guests:** a setting of its own, `guest_heatmap` (a JSON boolean), off by default (privacy by
  default, as for the finer kinds). Without it a guest's `GET /api/stats/heatmap` is 403 for every kind; with it, the
  kinds in `guest_timeframes` apply as for every statistic. Unset or malformed, it fails closed (a 500), like
  `guest_timeframes`.
- **One write:** the admin sets both with `PUT /api/settings/guest-access` (`{timeframes, heatmap}`), stored in one
  transaction; it replaces `PUT /api/settings/guest-timeframes`.
- **What a viewer may use:** `GET /api/viewer` (public, served to guests and the admin alike) answers the current
  viewer's timeframe kinds, whether it may see the heatmap, and whether its custom ranges must be whole calendar
  months (true for a guest, false for the admin). It holds no admin setting beyond what the viewer may already use,
  so the frontend never asks a guest to try a statistic it will be refused. From M8b it also answers today's date
  in the configured zone (`today`), so the frontend names the current day, week, month and year as the server
  resolves them, whatever the browser's zone (the date reveals nothing: the zone itself isn't sent).
- **Streaks for guests:** a guest always sees the counts: the longest and the current streak's length in days, and
  (M8b) the days active. The streaks' first and last days are dates of single days, so a guest gets them only with
  `guest_heatmap` on; without it they are null (`GET /api/stats/streaks`), decided by the same check as the heatmap
  (`services/period.AuthorizeHeatmap`), which fails closed (open question 35).
- **Average daily plays (M8b):** the timeframe's plays divided by its calendar days, days without plays included.
  A past timeframe counts all its days; the current one (it includes today) its days up to and including today, none
  after; all time the days from the first listen's local day to today, both included (open question 36; the owner
  confirmed the current-period rule on 2026-12-13). A rolling window divides by its length instead (amendment
  2026-12-15).

## Amendment (2026-12-14): the last 24 hours, and overview and Rewind periods

Owner decisions in the review of PR #12 (the overview redesign). They replace "Periods shared by the overview and
Rewind" (2026-12-13).

- **A fourth rolling preset, `last-24-hours`:** the overview's Day is the last 24 hours, its Week, Month and Year the
  last 7, 30 and 365 days. It resolves, like every period, to a `local_ts` range: `[local_ts(now) − 86,400,
  local_ts(now) + 1)`, the last 24 hours of local wall-clock time, so the night of a DST change it spans 23 or 25
  real hours, as a DST day does, and no query reads `listened_at`. Its first local day is that of its start, its
  last today; the other presets keep whole local days ending with today.
- **Overview periods and Rewind periods.** The overview uses the rolling presets, all time and custom ranges; Rewind
  (M10) the calendar anchors (year, month, week, day). The two sets don't overlap, so `guest_timeframes` stays one
  list of kinds and `services/period.Authorize` stays one check; the settings page shows them as two groups
  ("Overview periods", "Rewind periods"), and `GET /api/viewer` lists both (the overview offers the kinds of its own
  set). A calendar kind is therefore never on the overview, for the admin either; the API keeps it for Rewind.
- **New defaults** for a new installation (privacy by default for the finer kinds, as before): the overview's all
  time, last 365 days and last 30 days; Rewind's year and month. The last 24 hours, the last 7 days, the custom
  range, and Rewind's week and day are off. An existing installation keeps its stored list (nothing is released;
  its calendar kinds now apply to Rewind only).
- **The heatmap for guests is on by default** (`guest_heatmap` seeded `true`): the overview shows it beside the
  all-time stats (owner). The setting, its enforcement and the streak dates it governs are unchanged.
- **Top lists for guests** are capped at 10 entries each, or 25 with the new `guest_show_more` setting (a JSON
  boolean, off by default; ADR-0012 and ADR-0015 amendments of the same day).

## Amendment (2026-12-15): rolling windows' average, and the last 24 hours on a DST night

Owner decisions on the two questions of M8b's final review (PR #12).

- **A rolling window's average daily plays divide by its length in days:** the last 24 hours by 1, the last 7, 30
  and 365 days by 7, 30 and 365. The last 24 hours span two local days (their start's and today), which the
  "days so far" rule counted as 2; a window has a fixed length, so it is the divisor. "Days so far" (amendment
  2026-12-13) applies only to a timeframe of calendar days that includes today: a calendar anchor (day, week,
  month, year) or a custom range (owner, confirmed the same day: a custom range that includes today divides by its
  days up to today). A past one counts all its days, all time from the first listen's day to today, as before.
- **Accepted limit: the last 24 hours on a DST fall-back night.** They are a `local_ts` range ending at
  `local_ts(now)`. While the clock repeats an hour (its second pass, e.g. 02:30 CET after 03:00 CEST became 02:00),
  listens from the first pass's later minutes (02:30–03:00 CEST) have a `local_ts` after now's, so the range leaves
  them out until the repeated hour is over (at most an hour, once a year). Accepted, no code change: reading `listened_at` for this
  kind would make it the one timeframe not resolved to a `local_ts` range (amendment 2026-12-14), for an hour a year.

## Amendment (2026-12-23): the lint and the host's zone

`zones-only-in-domain-time` matched only names of the package `time`, so `t.Local()` and `time.Now().Location()` passed
outside `domain/time`, though both use the host's zone. It now reports every call without arguments to a method named
`Local` or `Location` there, tests included.

Known limits (owner, 2026-12-23): the lint has no type information, which would need a new dependency. So it also reports
such a method of another type (`http.Response.Location()`), and doesn't see a time that is in the host's zone implicitly
(`time.Now().Hour()`, `time.Unix(…).Format(…)` without `UTC()` or `In(…)`).

## Amendment (2026-12-25): Rewind's periods

Owner decisions for M10 (ADR-0033, ADR-0034). They replace what the amendments of 2026-12-13 and 2026-12-14 say about Rewind's periods for guests.

- **Rewind has years, months, ISO weeks and all time, and no day.** The kind `day` stays in `/api/stats/*` and in `guest_timeframes`.
- **What a guest may open in Rewind** is a setting of its own, `guest_rewind`, with a limit on how far back. `guest_timeframes` doesn't change: it is what the
  statistics API answers a guest, its calendar kinds included.
- **The settings page** calls the calendar kinds of `guest_timeframes` "Overview: calendar periods" (they were "Rewind periods").
- **Only periods that are over** can be opened in Rewind, a year from 25 December on as a preview (owner, 2026-12-26; ADR-0033). The preview ends with today and is compared with
  the same dates of the year before, today included.

## Amendment (2026-12-29): no calendar periods for guests

Owner decision on [#146](https://github.com/tilnp/cassetta/issues/146). It replaces what the amendments of 2026-12-07, 2026-12-14 and 2026-12-25 say about the calendar kinds in
`guest_timeframes`.

No page showed what the setting "Overview: calendar periods" did: the overview has no control for a calendar period, and Rewind has a setting of its own. But the statistics API answered
a guest any year or month, however far back, also where Rewind was limited to a few months.

- **Guests get the overview's kinds at most:** the rolling presets, all time and `custom`. `day`, `week`, `month` and `year` in `/api/stats/*` are 403 for a guest. The admin keeps every
  kind.
- **The setting is gone** from the settings page, and `PUT /api/settings/guest-access` answers a calendar kind with 400 (`enum`), so nobody believes that one is open.
- **Defaults** of a new installation: the last 30 and 365 days and all time.
- **What is stored stays.** An older version left calendar kinds in `guest_timeframes`, and a backup of one has them. They are only read differently: `services/period` and the settings
  leave them out, in one place each (`timeframe.ForGuests`), and the next save drops them. Nothing rewrites them before, because `guest_rewind` is filled from them (ADR-0034). So the check of
  a backup's settings (`settings.Check`) takes them too.
- **The custom range stays as it is,** off by default: a guest's range is whole calendar months, however far back. So where it is on, a guest can still ask for any past month or year.
  Rewind's limits don't apply to it; its hint and `SECURITY.md` say so.
- **Covers** follow (ADR-0022): where only calendar periods were open to guests, they get none any more. No page showed them any.

## Amendment (2026-12-29): the same timezone again

[#42](https://github.com/tilnp/cassetta/issues/42). Setting the zone that is already set rebuilt every `local_ts` and raised `db_generation`, so every cached statistic was computed
again although nothing had changed.

- **Setting the same zone changes nothing** while the stored `timezone_rules` are the `Same` as the binary's: no rebuild, no `db_generation`, and nothing that follows a change (`ANALYZE`,
  covers, the plan of the scheduled syncs, the warm-up). It is the same check as at a start, made in the write transaction under the job lock.
- **It still rebuilds** while the stored rules are missing or others. So setting the zone again stays a way to repair it.
- **The API answers as before:** 202, then `ok`. The settings page says "Timezone set to …", which is true either way.
