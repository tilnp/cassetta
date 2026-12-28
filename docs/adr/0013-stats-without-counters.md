# 0013. Stats without counters

- **Status:** Accepted; amended 2026-12-04 after the M0 benchmark (see [Amendment](#amendment-2026-12-04)) and
  2026-12-23 (see [Amendment](#amendment-2026-12-23-limits-on-a-requests-statistics)) and 2026-12-25 (see
  [Amendment](#amendment-2026-12-25-rewind))
- **Date:** 2026-12-04

## Context

Every statistic is asked for over an arbitrary period (all time, a year, a month, a custom range) and must survive
merges and exclusions. Stored counters (plays per entity) only serve all time, drift whenever a merge or exclusion
is applied, and need their own repair code.

## Decision

- No counters. Stats are live `GROUP BY` queries over covering indexes on `listens`, plus a result cache keyed by a
  `db_generation` number. It is bumped only by writes that can change a statistic: listens (ingest, sync, deletes),
  entities, keys, credits, visibility, the timezone rebuild, Apply, restore and rebuild. Sessions and settings that
  don't affect stats (e.g. the theme) don't bump it. It is stored in the database (a `settings` row, bumped in the
  same transaction as the write), so a CLI `cassetta rebuild` invalidates the server's cache too.
- Top artists aggregates per `credit_id` first, then joins `credit_artists` (WITHOUT ROWID, clustered on
  `credit_id`).
- Budget: **p95 ≤ 250 ms at 1M listens** for all-time and per-year top artists, releases and tracks and the
  heatmap, measured on the pure-Go driver. Totals have a separate **cold-path budget of p95 ≤ 1 s** and are served
  warm from the cache (see the amendment).
- A rollup table (e.g. `daily_counts`) is added only if the budget fails and no index fixes it.

## M0 benchmark (2026-12-04)

Synthetic data on the development machine: 1M listens over 2016–2026 (more recent years denser), 8,000 artists,
12,000 credits (30% with 2–3 artists), 12,000 releases, 40,000 tracks with Zipf-distributed popularity.
modernc.org/sqlite v1.64.0 (SQLite 3.54.1), WAL, `ANALYZE` run. The spike code is throwaway and not committed; M3
adds a proper synthetic generator (`internal/synth`, a package the benchmarks import, for the ingest throughput
test) and M7 the stats benchmarks.

**1. Planned indexes** (`stats (account_id, local_ts, excluded, track_id, release_id, credit_id, duration_ms)` plus
narrow entity indexes `(account_id, <entity>_id, local_ts)`): **the budget fails** for all-time.

| Query | p50 | p95 |
|---|---|---|
| top artists, all time | 1243 ms | 1323 ms |
| top tracks, all time | 1287 ms | 1751 ms |
| top releases, all time | 1273 ms | 1344 ms |
| top artists / tracks / releases, one year | 63 / 549 / 60 ms | 71 / 1163 / 64 ms |
| heatmap (days), all time / one year | 239 / 37 ms | 239 / 37 ms |
| totals incl. 3× `COUNT(DISTINCT)`, all time / one year | 550 / 92 ms | 585 / 92 ms |
| one artist's latest listens | 0.1 ms | 0.4 ms |

The query plans show why: the stats index is read in `local_ts` order and every `GROUP BY` sorts in a temp B-tree.

**2. Driver comparison** on the same database (same queries, all time):

| | modernc (pure Go) | mattn (cgo) |
|---|---|---|
| top tracks, stats index only | 1640 ms | 892 ms |
| top artists, stats index only | 1633 ms | 874 ms |
| top tracks, + covering `(account_id, track_id, excluded, duration_ms)` | 127 ms | 65 ms |
| top artists, + covering `(account_id, credit_id, excluded, duration_ms)` | 99 ms | 50 ms |

The cgo driver is about 2× faster, but the index matters far more than the driver.

**3. Entity indexes made covering and ranged**, `(account_id, <entity>_id, local_ts, excluded, duration_ms)` for
track, release and credit, replacing the narrow ones; modernc; the planner chooses (p50 / max of 9 runs):

| Query | all time | one year (2025) | one month | an early year (2017) |
|---|---|---|---|---|
| top artists | 119 / 119 ms | 61 / 62 ms | 9 / 10 ms | 20 / 25 ms |
| top tracks | 150 / 180 ms | 77 / 78 ms | 7 / 8 ms | 13 / 13 ms |
| top releases | 117 / 118 ms | 60 / 60 ms | 7 / 7 ms | 12 / 12 ms |

With statistics present, SQLite picks the entity index for all time (no temp B-tree for tracks) and the stats
index for short ranges. Building the three indexes took 3.6 s; the database grew from 303 MB to 320 MB. Ingest
throughput with the wider indexes was not re-measured (32.7k listens/s with the narrow ones, batches of 1,000).

Other measurements: rebuilding `local_ts` for 1M rows after a timezone change takes 13.3 s in one transaction
(ADR-0014); FTS5 trigram is available (ADR-0027).

## Amendment (2026-12-04)

Accepted by the owner after the benchmark above:

1. **Covering per-entity indexes** replace the narrow ones: `(account_id, track_id, local_ts, excluded, duration_ms)`,
   and the same for `release_id` and `credit_id`. The `stats` index stays, for short ranges and the heatmap. M7
   (migration 00003) puts `credit_id` right after `track_id` in the track index, for each top track's credit (see
   the M7 measurements).
2. **Stay on modernc.org/sqlite** (static build, no cgo). The covering indexes meet the budget without the cgo driver.
3. `ANALYZE` after an import and `PRAGMA optimize` after a sync or Apply, so the planner keeps choosing the right
   index per range (ADR-0003). Extended in the PR #1 review: `ANALYZE` after every bulk operation (import,
   full/range-sync swap, restore, rebuild, timezone rebuild), `PRAGMA optimize` after an incremental sync or Apply.
4. **Totals:** the all-time totals of the current account are **warmed into the result cache after every ingest
   (import), sync and Apply**, so the dashboard normally reads them from the cache. Computing them cold has its own
   budget: **p95 ≤ 1 s at 1M listens** (measured 585 ms in M0).
5. No rollup table.
6. Ingest throughput is re-measured with the wider indexes in M3; the whole set, including the cold totals, in M7.

Not chosen: the mattn/go-sqlite3 driver (about 2× faster, but loses the static build and adds cgo to the image), and
a daily rollup (fast at any range, but a second source of truth to keep in sync under merges).

## M3 measurements (2026-12-06)

`make bench` (`internal/bench`, build tag `bench`) on the development machine, with the covering indexes of the
amendment: 1M `internal/synth` listens of the M0 shape (`synth.M0(1)`) through `IngestBatch` (resolution, display
names, MBIDs, excluded bits) in batches of 1,000.

| Operation at 1M listens | Time |
|---|---|
| ingest (export batches of 1,000) | 64.6 s: **15,481 listens/s** (floor 10,000: met; M0's 32.7k/s had narrow indexes and no resolution) |
| `ANALYZE` after the import | 1.1 s |
| a sync batch re-mapping 1,000 listens (re-resolve, orphan cleanup, MBID refresh, compilation recompute) | 1.8 s |
| deleting an orphaned credit and track | < 1 ms: with planner statistics, SQLite's foreign key lookup on `listens` skip-scans the covering indexes (few `account_id` values), so `listens` needs no per-entity index for it |
| timezone rebuild (ADR-0014), incl. `ANALYZE` | 12.3 s |
| `cassetta check` | 2.3 s |
| database file | 505 MB |

Since 2026-12-22 the names are recounted once at the end of a job (ADR-0018), the bench spells 30 % of the listens a second
way and its rate includes that recount: 80.3 s, **12,453 listens/s**, 4.7 s of it the recount. The re-mapped batch with its
recount takes 4.1 s.

`make bench` fails below the floor; it isn't part of `make check` (minutes, machine-dependent). M7 adds the stats
benchmarks to it (below).

## M7 measurements (2026-12-10)

`make bench` (`TestBenchStats`) on the development machine: 1M `synth.M0(1)` listens ingested as an import leaves
them (ingest 67.9 s, `ANALYZE` 1.1 s), then each query 20 times after one warm-up run; p95 by nearest rank. The
charts and the heatmap are timed on the store (the queries themselves), the cold totals too; the warm totals through
the service, a cache hit. Per year is the worst of every year in the data. Re-run after top tracks moved to two
steps (2026-12-10, below); ingest 15,002 listens/s.

| p95 at 1M listens | All time | Per year (worst) | Budget |
|---|---|---|---|
| top artists | 115.9 ms | 49.9 ms | 250 ms |
| top releases | 113.3 ms | 54.6 ms | 250 ms |
| top tracks (with each entry's credit) | 186.2 ms | 102.5 ms | 250 ms |
| heatmap | 180.7 ms | 24.9 ms | 250 ms |
| totals, cold | 332.4 ms | 145.8 ms | 1 s |
| totals, warm (admin and guest) | < 0.1 ms | | |

All budgets met. The heatmap first missed its budget (255.6 ms all time): its `GROUP BY` on the computed day sorts
every listen of the range in a temporary B-tree (the range scan alone takes 77 ms). The query now walks the days
that have listens instead: each step seeks the first listen of a later day in `listens_stats`, so a gap of years
costs one seek and the walk is bounded by the listens, not the calendar, and each day's slice is counted in index
order. No index or schema change, no rollup (point 5 stands).

Each top track's credit is the one with the most plays of it in the range (ties: heard first, then the credit's
identity). The synthetic data is skewed (the top 50 tracks hold half of all listens), so voting the credit for a page
of 50 reads about 500,000 index entries at all time. Over the old track index it read each one's row: 717.2 ms. With
`credit_id` appended to the index, 264.6 ms (the grouping per credit sorted every play). With `credit_id` right after
`track_id` (migration 00003), the grouping runs in index order: 240.0 ms in one statement (179.4 ms without a
credit), a margin of 10 ms. One scan packing the vote into one `MAX` (plays × 2³² − credit id) measured 212.3 ms,
but broke ties by credit id, which a rebuild doesn't keep (ADR-0028).

The owner asked for a comfortable margin (PR #8 review, 2026-12-10): rank first, then vote the credit for the
returned page only. Top tracks now run two queries in one read snapshot. `TopTracks` ranks the page without a window
over every track: `RANK()` and `COUNT(*) OVER ()` over all 37,175 charted tracks, then the page's `ORDER BY`, sorted
the whole chart twice. The page is now the top rows by plays, title and id, and each row's rank is derived: a row
with the page's top plays shares the rank 1 + the tracks with more, any other row's rank is the offset + its rank
within the page (the first track with its plays is on the page). `TopTrackCredits` then votes the credit for the
page's track ids. Measured on one 1M database (all time, page of 50): the grouping alone 111 ms, the old ranking
177 ms, the new one 145 ms; the vote 49 ms (its floor, a filtered count of the page tracks' listens, 36 ms); together
186.2 ms in the bench above, 64 ms under the budget (per year 102.5 ms, was 123.9 ms). Migration 00003 stays: with
the old column order the vote reads each listen's row, 686 ms. Two sqlc limits shaped the SQL: its parser refuses
`AS MATERIALIZED`, and without it SQLite flattened a CTE into each of its three uses (178 ms); a `LIMIT -1` (no limit)
keeps it materialized. It doesn't rewrite a named parameter inside a subquery of an `ORDER BY`, so the vote uses
numbered ones (binding them in a CTE cost 9 ms). Measured and not taken: one scan grouped per track and credit
feeding both steps (185 ms with `MATERIALIZED`, 250 ms in a form sqlc accepts: the planner scanned `credits` per page
row); the listening time summed in the vote instead of the 1M-listen scan (8 to 13 ms less, but a packed result);
titles joined only for the rows that can reach the page (no gain). What is left is the design's floor: the grouping
over every listen of the range and the page tracks' listens for the vote. Going below it needs counters, which point
5 rules out. A later change to these queries re-runs the bench.

`TestBenchStatsExport` runs the same on a real ListenBrainz export (`CASSETTA_BENCH_EXPORT`, kept in `local/`) of
50,000 listens (a demo count: ADR-0006), imported through the import service; reported, not enforced:

| p95, real export | All time | Per year (worst) |
|---|---|---|
| top artists | 27.0 ms | 18.1 ms |
| top releases | 30.9 ms | 20.2 ms |
| top tracks (with each entry's credit) | 22.3 ms | 15.2 ms |
| heatmap | 13.8 ms | 7.1 ms |
| totals, cold | 44.8 ms | 32.1 ms |
| totals, warm (admin and guest) | < 0.1 ms | |

## M12 measurements (2026-12-25)

`make bench` on the development machine, with covers (ADR-0022): the 1M listens name a cover on 60 % of them, as a real export
does, and the ingest rate includes computing which cover belongs to what, as a job does.

| At 1M listens | Measured | Bound |
|---|---|---|
| ingest, names recounted and covers computed | 80.4 s: 12,433 listens/s | 10,000/s |
| of it, computing every cover | 1.9 s | 10 s |
| computing the covers again after a sync | 2.1 s | 10 s |
| top artists / releases / tracks, each entry with its cover, p95 all time | 121.2 / 118.3 / 195.7 ms | 250 ms |
| peak Go heap, an import of 1M listens / the largest crafted export | 6 / 21 MiB | 64 MiB |
| `cassetta check` | 7.6 s, 0.04 s of it the covers | |

The crafted export now names another cover in each of its 413,505 listens. The query for the tracks' covers names its index
(`INDEXED BY listens_stats`): with the statistics of `ANALYZE`, SQLite chose one without the release, and the whole
computation took 3.5 s instead of 2.1 s.

## M9 measurements (2026-12-25)

`make bench` on the development machine: the same 1M listens, a database of 542 MB, backed up and restored over itself (ADR-0019).

| At 1M listens | Measured | Bound |
|---|---|---|
| a backup, 89 MB as a zip | 8 to 14 s | 1 h |
| a restore, the upload included | 1 min 52 s to 2 min 9 s | |
| of it, the swap: how long the writer is held | 1.9 s | 30 s |
| peak Go heap, a backup / a restore | 4 / 6 MiB | 64 MiB |
| disk a restore uses besides the live database | 1.64 GB, 3.0 times its size | what it makes sure is free |
| free disk it asks for before it starts | 2.07 GB, 3.8 times its size | |

30 s is how long a sign-out or a saved setting waits for the writer (ADR-0015).

## Before M11a (2026-12-28)

Measured with throwaway code before building, on the development machine at 1M listens, to see whether the plan holds. The edits are in
[ADR-0011](0011-staged-edits.md#amendment-2026-12-28-the-owners-decisions-for-m11a).

| At 1M listens | Measured | Limit |
|---|---|---|
| a backup, 90 MB as a zip | 13.3 s | |
| reading it back, counts and checksums | 3.2 s | 30 s, the backup included |
| a rebuild; a restore stands in for it, which does the same and reads the zip besides | 2 min 10 s | 5 min |
| of it, the swap: how long the writer is held | 1.4 s | 30 s |
| peak Go heap, a backup / a restore / the edits | 4 / 6 / 2 MiB | 64 MiB |

`make bench` measures them again once they are built.

## Consequences

- Stats are always consistent with edits; the cache is invalidated by every stats-changing write (generation bump),
  and the writes that end an ingest, sync or Apply re-warm the all-time totals.
- Index design is part of the stats contract: M7 adds the benchmarks with these budgets (`make bench`), run before
  every PR that touches stats queries or listen indexes.

## Amendment (2026-12-23): limits on a request's statistics

- **Time.** A request's statistic gets at most 55 s, the wait for one of the 8 read connections included, then it is refused with
  a 503: the server has 60 s to answer. Once the server is told to stop, one that waits or runs is refused at once (owner
  decision; ADR-0020). When the client hangs up, its query ends too.
- **Equal requests share one read.** Requests for the same statistic, range, page and `db_generation` that arrive while it is
  read wait for that read. A caller who leaves doesn't end it for the others; the last one does. An error reaches every
  caller and isn't kept. The last 24 hours are shared too, but still never kept.
- **The cache is bounded in bytes** (owner decision): 32 MiB, estimated from the results' slices and strings, next to the 1,024
  entries. The least recently used entry goes first; a result larger than the bound isn't kept.
- **Accepted limit: different pages of one top list don't share a read** (owner decision, 2026-12-24). A guest can ask for the
  same list and timeframe in many pages (limit and offset within the cap), and each page is a read and a cache entry of its
  own. The number is bounded per list, timeframe and `db_generation`: 55 pages with the cap of 10, 325 with 25. Measured with
  the cap of 10: 144 requests at once started 55 reads, and the server stayed ready (`/readyz`). Not done: reading a guest's
  whole capped list once and cutting the pages from it.

## Amendment (2026-12-25): Rewind

For M10 ([ADR-0033](0033-rewind-computation.md)). Rewind needs what happened before a period, which no `GROUP BY` over the period can answer. It still adds no counter
and no table: one pass over all counted listens per `db_generation` gives its history, one pass over a period's listens the rest. Both are entries of
the same bounded cache, and requests for the same one share its computation.

Budgets at 1M listens (p95): a warm answer ≤ 50 ms; a week, a month or a year ≤ 1 s with the history warm; all time ≤ 2.5 s; the history alone ≤ 2.5 s. The
250 ms for the overview's top lists stay. The history and the newest available periods are warmed with the all-time totals.

Measured on the development machine at 1M made-up listens (10 years, 4,669 artists), "cold" with the history warm, "warm" from the cache:

| At 1M listens | p50 | p95 | Budget (p95) |
|---|---|---|---|
| the history | 822 ms | 858 ms | 2.5 s |
| all time, cold | 1,447 ms | 1,477 ms | 2.5 s |
| the busiest year, cold | 551 ms | 568 ms | 1 s |
| a month of it, cold | 98 ms | 105 ms | 1 s |
| a week of it, cold | 60 ms | 67 ms | 1 s |
| a warm answer | 0.2 ms | 0.2 ms | 50 ms |

Warming the history and the four newest periods takes 2.4 s. The history keeps 0.9 MiB of the cache's 32. The warm-up holds no lock, gets at most 2 minutes
after a job, and ends at a shutdown. Nothing warms at midnight, when a new week, month or year becomes available and a year's preview and all time get a day longer: the first request then waits the cold times (#140).
