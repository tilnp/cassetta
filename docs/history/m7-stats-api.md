# M7: stats API

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M7 Stats API (done, PR #8)

Slices re-checked against ADR-0002/0003/0004/0012/0013/0014/0015/0020/0023/0025 and docs/schema.md at the start
(2026-12-10). Choices made inside the ADRs (the PR lists them):

- **API:** six read operations, each for guests and the admin (`security: [{}, {session: []}]`):
  `GET /api/stats/top-artists`, `/top-tracks`, `/top-releases` (`limit` 1–500, default 50; `offset` ≥ 0),
  `/heatmap`, `/totals`, `/streaks`. The timeframe is the query: `timeframe` (a kind, required), `anchor` for
  `day` (`2025-03-14`), `week` (`2025-W09`), `month` (`2025-03`) and `year` (`2025`), `from` and `to` (days,
  both included) for `custom`. Each answer echoes the resolved timeframe (`kind`, first and last local day; null
  for all time). New 400 rules: `anchorOnly` (an anchor for a kind without one), `customOnly` (from or to for a kind
  that isn't custom), `notBeforeFrom` (a custom range's to before its from), `utf8` (a string parameter that isn't
  UTF-8 after percent-decoding); a missing anchor or day is `required`, a malformed one `format`.
- **Ranges:** a local day is `[d × 86400, (d + 1) × 86400)` of `local_ts` (ADR-0014: 23 or 25 real hours on a DST
  day, one entry). Rolling presets end with today (the local day of now in the configured zone), today included:
  last 7 days is today and the 6 days before. All time is the whole `int64` range. Years 0001–9999.
- **Charts and hidden entities** (ADR-0012, open question 29, confirmed): a hidden artist is left out of top artists; a track
  or release is left out of its chart when it is hidden **or the artist it is filed under** (the track's primary
  artist, the release's album artist) is; a hidden entity's listens still count for the others (a hidden track's
  plays count for its artist). A guest's distinct counts leave out exactly what the charts leave out. Ranks are
  `RANK() OVER (ORDER BY plays DESC)`; ties share a rank and are ordered by name, then id.
- **Before setup** (no current account) every stats operation answers its empty result: there are no listens.
- **Cache:** results in memory per (operation, account, range, page), cleared when `db_generation` (read from the
  database on every request) changes; at most 1,024 entries, least recently used dropped first. One totals query
  counts the distinct entities both ways (every one, and those the charts show), so one cached entry serves the
  admin and guests. The import and sync services warm the all-time totals when a job that changed listens ends.

- [x] 1. `timeframe.Parse(kind, anchor, from, to)`: a `Spec`, or a `*errs.ValidationError` naming the parameter and
      the rule (`required`, `format`, `anchorOnly`, `customOnly`, `notBeforeFrom`; an unknown kind is `timeframe`
      `enum`). Test: a table per kind, valid and invalid, incl. `2026-W53` valid and `2025-W53` not, `2024-02-29`
      valid and `2025-02-29` not. Done: green
- [x] 2. `Spec.Range(now, loc)`: the `local_ts` range `[Start, End)` and the first and last local day; `timeframe.DayOf`
      floors (`local_ts` < 0 west of UTC in 1970's first hours). Tests: each kind; a DST day each way in
      Europe/Ljubljana is one 86,400 range holding its 23 or 25 hours of listens; ISO week 53 (2026-W53 is
      2026-12-28 to 2027-01-03); week 1 starting in the previous year (2025-W01 starts 2024-12-30); a +5:45 zone just
      after local midnight; New Year; `DayOf(-1)` = −1. Done: green
- [x] 3. Fuzz `FuzzTimeframe` (ADR-0023): any kind, anchor, from, to and now: no panic; every accepted input gives
      Start < End and first day ≤ last day. Done: `go test -fuzz` runs a minute clean; seeds in the normal run
- [x] 4. A string query or path parameter that isn't valid UTF-8 after percent-decoding is a 400 naming it (rule
      `utf8`), before kin-openapi, whose pattern and enum checks see replacement characters: the generated binder
      would pass it on altered or as is. Tests per kind on a spec with a string query and a string path parameter:
      `%FF` → 400 `{path: name, rule: utf8}`; valid UTF-8 passes; the log line doesn't quote it. Done: green
- [x] 5. `services/stats` skeleton: `Service.TopArtists(ctx, Query)`: `period.Authorize` before any read, the
      current account (none → empty), the zone, the range; persistence `StatsReader.TopArtists` (per `credit_id`
      first, then `credit_artists`, `RANK() OVER`, total, `limit`, `offset`). Tests (real SQLite, ingested
      fixture): a two-artist credit counts for both; a hidden artist left out, its listens still count for its
      co-artist; ties share a rank; excluded listens count nowhere; limit/offset pages and total; offset past the
      end keeps the total; before setup empty. Done: green
- [x] 6. Guest timeframe enforcement, per kind and per operation: a guest's hidden kind is `ErrForbidden` before
      anything is read (a store that fails every read proves it); the admin's every kind passes. Done: green (grows
      with each operation below; the test iterates over all of them)
- [x] 7. Top tracks, same contract. Tests: a song's single and album versions count as one track; a track of a hidden
      artist and a hidden track left out; ties. Done: green
- [x] 8. Top releases, same contract. Tests: listens without a release left out; a compilation (Various Artists)
      counts as one release; a release of a hidden album artist left out. Done: green
- [x] 9. Heatmap: one entry per local day with plays (count, duration). Tests: a DST day counts once (its 25 hours);
      excluded listens left out, hidden ones counted; a listen before 1970-01-01 local (negative `local_ts`) floors to
      1969-12-31; a range keeps only its days. Done: green
- [x] 10. Totals: plays, listening time (sum of `duration_ms`, unknown as 0), distinct artists, releases and
      tracks. Done when they match a hand-computed fixture: an artist in several credits counts once; hidden
      entities' listens count in plays and time; excluded listens don't; a guest's distinct counts leave hidden
      entities (and tracks and releases filed under a hidden artist) out, the admin's include them (ADR-0012)
- [x] 11. Streaks: the longest run of consecutive local days with a counted listen inside the timeframe (first, last,
      length; the earliest on a tie; cut at the timeframe's edges) and, when the timeframe includes today, the
      current one (ending today, or yesterday when today has none yet; else 0). Done when a fixture covers: a gap day
      breaks a run, a DST day counts once, a run cut at the edge, a day with only excluded listens breaks a run,
      today without listens keeps yesterday's run, a timeframe without today has no current streak
- [x] 12. Result cache keyed by `db_generation`, read from the database per request. Tests: a second read is a hit (a
      counting store); a bump from another connection (as a CLI rebuild would) invalidates it; the bound drops the
      least recently used entry; one cached totals entry answers the admin and a guest each with their counts. Done: green
- [x] 13. Warm the all-time totals after an import and a sync that changed listens. Tests: a read right
      after an import, and after a sync, is a cache hit; a warm failure is logged at warn and the job stays ok.
      Done: green
- [x] 14. Spec first: the six operations, shared parameters and schemas in `docs/api/openapi.yaml`; the rule list;
      `make gen`; the handlers answer 503 until slice 15. Done: the spec lint tests green
- [x] 15. Handlers. Tests through the handler with the real service: each operation as a guest and as the admin;
      a guest's hidden kind → 403; 400 per rule (`anchorOnly`, `customOnly`, `notBeforeFrom`, `required`,
      `format`, `utf8`, `limit` over 500); the bodies match the schemas. Done: green
- [x] 16. `serve` wiring: the stats service in the handler; the import and sync services warm through it. Test
      through `serve`: `GET /api/stats/totals?timeframe=all-time` as a guest answers 200. Done: green
- [x] 17. Stats benchmarks (`make bench`, `internal/bench`): 1M `synth.M0(1)` listens, `ANALYZE`, then p95 over 20
      runs of all-time and per-year (every year) top artists, releases and tracks and the heatmap against 250 ms, cold
      totals against 1 s, warm totals; `CASSETTA_BENCH_EXPORT` (a path to a real export, never committed) runs the
      same on it, reported without budgets. Done: the budgets met (after 17a); numbers recorded in ADR-0013 (M7
      measurements)
- [x] 17a. Found by 17: the all-time heatmap's `GROUP BY` on the day sorted every listen (p95 255.6 ms at 1M, over
      250 ms). The query now walks the days that have listens (each step one index seek, so a gap of years costs
      nothing) and counts each day's slice of `listens_stats` in index order; no schema change. Tests: years apart and
      an all-excluded day between; a dormant account's listens count nowhere; random listens around 1970 west of UTC
      match a reference grouping. Done: green, p95 191.9 ms
- [x] 18. Docs: README (stats), architecture, ADR-0013 M7 measurements, docs/api/openapi.yaml descriptions, this file.
      Done: written; `make check` green
- [x] Review: `/code-review`, a fresh `bug-reviewer` pass per area (domain/timeframe + validator; services/stats +
      its persistence; API + wiring + warm hooks); `/security-review` (guest visibility)

### Benchmarks (2026-12-10)

`make bench` on 1M `synth.M0(1)` listens and on the owner's real export (`CASSETTA_BENCH_EXPORT`, 50,000 listens);
p95 over 20 runs, per year the worst year. Every budget met (ADR-0013 M7 measurements):

| p95 | 1M all time | 1M per year | export all time | export per year | budget |
|---|---|---|---|---|---|
| top artists | 115.9 ms | 49.9 ms | 27.0 ms | 18.1 ms | 250 ms |
| top releases | 113.3 ms | 54.6 ms | 30.9 ms | 20.2 ms | 250 ms |
| top tracks (with each entry's credit) | 186.2 ms | 102.5 ms | 22.3 ms | 15.2 ms | 250 ms |
| heatmap | 180.7 ms | 24.9 ms | 13.8 ms | 7.1 ms | 250 ms |
| totals, cold | 332.4 ms | 145.8 ms | 44.8 ms | 32.1 ms | 1 s |
| totals, warm (admin, guest) | < 0.1 ms | | < 0.1 ms | | |

Re-run after slice 31 (top tracks ranked first, the credit voted for the page only). Before it, with the credit voted
in one statement (slice 27), top tracks measured 240.0 ms all time and 123.9 ms per year; before the credit, 179.4 ms
and 88.3 ms.
The all-time heatmap first measured 255.6 ms (over); slice 17a fixed it without a schema change.

### Review (2026-12-10)

Scope `origin/main..HEAD`, the whole milestone, in three areas: A, `domain/timeframe` + the UTF-8 parameter check; B,
`services/stats` + its persistence (queries, store, cache, streaks); C, the stats API, the `serve` wiring and the
warm hooks in the import and sync jobs. Every coverage manifest is complete. Each fix had a failing test first.

- **`/security-review`:** no finding at its bar (confidence 0.8). Checked: parameterized SQL (integers only),
  `period.Authorize` before any read in every operation, hidden and excluded entities in charts, counts and ranks,
  guests' distinct counts, the role-free cache key (the role applied after the read, cached values never modified),
  400 bodies and log lines without values, overflow at the range bounds.
- **`/code-review`** (5 findings) and **`bug-reviewer` pass 1** (A: 1, B: 2, C: 1; they overlapped). Fixed:
  - a request that read an older `db_generation` cleared the cache's newer entries, the warmed totals among them
    (da99716; B at 60, and the code review). `db_generation` only grows; M9's restore must keep it so (noted there);
  - the warm-up's cold totals query ran inside the job, before its outcome was stored and the job lock released,
    on the bookkeeping deadline, and after a shutdown too (9757c33; the code review, C at 45);
  - an undeclared `to[x]` key that isn't UTF-8 was refused as `to` (2aff8e1; A at 50).
- Not fixed (below 50, or a nit): the cache bounded by entries, not bytes, and no singleflight (B at 30, a code
  review nit: one admin's server, 1,024 pages at most); `9999-W52`, which ends in year 10000, is refused as `format`
  (deliberate and tested); a timezone rebuild or a restart leaves the all-time totals cold until the next import or
  sync (ADR-0013 warms after ingest, sync and Apply only).
- **`bug-reviewer` pass 2** (fresh, on the fixed areas and the heatmap's day walk): one minor at 60, fixed: the
  import's warm-up still held the upload guard, so a second upload got a 409 until it ended (b408e93: the guard is
  freed first; the warm-up runs on a context Close cancels, counted by Wait; a warm-up Close interrupts is not logged
  as a failure, in the sync too).
- **`bug-reviewer` pass 3** (fresh, on the import and sync warm-up): no critical or major finding, so the review
  ends here. Below 50: test hooks that call `t.Fatal` on the job's goroutine (30, test-only).

### Questions 29 and 30 (owner, 2026-12-10, PR #8)

Q29 confirmed the default (a track or release filed under a hidden artist is hidden from charts and guests' distinct
counts). New with it: a guest never sees a hidden artist in a credit. A track entry gains its credit; the owner chose
which one (Q30a) and that a guest's track titles drop their feat. parts (Q30b). The cache stays role-free: the store
returns every credited artist with its hidden flag, the service filters a copy for guests.

- [x] 19. Persistence `TopTracks`: each entry's `Credit`, the track's credit with the most counted plays in the
      range (a tie: the lowest credit id), its artists in position order (id, display name, hidden). Tests (real
      SQLite, admin): a track played twice as "Visible, Hidden" and once as "Visible" has [Visible, Hidden]; a tie
      takes the earlier credit; the range decides (a month whose plays are all "Visible" has [Visible]); excluded
      listens don't vote; a page and offset keep each entry's credit. Done: green
- [x] 20. Service: for a guest, a track entry's credit leaves hidden artists out; the admin sees every one; the
      cached entry is never changed (guest, then admin, then guest). Test: the chart with "Visible, Hidden" shows a
      guest [Visible], the admin [Visible, Hidden]. Done: green
- [x] 21. `keys.TrackDisplay(title)`: the title without its feat. parts, the submitted spelling kept where it can be
      (the cleaned form only when the raw title hides a part the key finds); no feat. part → the title as is; a
      title that is only a feat. part stays whole (the key falls back the same way). Tests: a table (bracketed,
      inline, several parts, kept tags, curly quotes kept, a part behind a format character, only a feat.). Done:
      green
- [x] 21a. Found re-reading 21: `TrackDisplay` followed `Track`, whose key falls back to the whole title when nothing
      is left once its tags go too, so "(feat. Hidden) (Remastered)" showed a guest the whole title. The parts now
      come from `stripFeats` itself; only a title that would be left blank stays whole. Test: that title shows
      "(Remastered)". Done: green
- [x] 22. Service: a guest's track titles without feat. parts (`keys.TrackDisplay`), the admin's as stored. Test:
      "Song (feat. Hidden)" shows a guest "Song", the admin the whole title; the cache unchanged. Done: green
- [x] 23. Spec first: `TrackEntry.credit` (an `EntityRef` list, credit order) and the descriptions; `make gen`; the
      handler maps it. Test through the handler with the real service: a guest's top tracks with "Visible, Hidden"
      answer the credit [Visible], the admin's [Visible, Hidden]; the bodies match the schema. Done: green
- [x] 24. `make bench`: top tracks still within 250 ms p95 at 1M with the credit; ADR-0013's M7 measurements
      updated. Done: the budget met
- [x] 24a. Found by 24 (the query revised again in 27): the credit vote read the table row of every play of each page track (`listens_track` doesn't
      cover `credit_id`): all-time top tracks p95 717.2 ms at 1M (was 179.4 ms), per year 152.6 ms. Appending
      `credit_id` to the index: 264.6 ms, still over. Migration 00003 rebuilds `listens_track` as `(account_id,
      track_id, credit_id, local_ts, excluded, duration_ms)`, and top tracks group per track and credit in one scan,
      in index order, then vote each track's credit with one `MAX` over the groups (more plays, then the lower credit
      id). Tests: 00003's index columns; 00002's rows survive 00003; slice 19's tests unchanged (the plan depends on
      ANALYZE's statistics, so `make bench` checks it at 1M). Done: green, 212.3 ms (ADR-0013 M7 measurements)
- [x] 25. Docs: ADR-0012 amendment, the CLAUDE.md digest, README, questions 29 and 30 settled, the handoff, the PR
      description. Done: `make check` green
- [x] Review of slices 19 to 25 (`/code-review`, 2026-12-10): 6 findings. Fixed below, each with a failing test
      first: release titles (26), a tie decided by credit ids, which a rebuild doesn't keep (27, ADR-0028), dash
      variants (28), the migrations README's wording (29). Not fixed: a title that is only a feat. part stays whole
      for guests (question 31, the owner's call); ties among entries a guest sees with shortened titles are ordered by
      the stored title (shows that a suffix went, never a name: accepted). `/security-review` of slices 19 to 29: no
      finding at its bar; checked parameterized SQL, the fail-closed role check (any role but admin is filtered), the
      role-free cache (the guest copy never writes the cached slices), excluded artists filtered with hidden ones.
- [x] 26. A guest's release titles without feat. parts too ("Song (feat. Hidden) - Single" names the artist: a credit
      string of a release, ADR-0012 amendment); `keys.TrackDisplay` becomes `keys.WithoutFeats`, for any title.
      Test: a guest's top releases show "Song - Single", the admin's the whole title, the cache unchanged. Done: green
- [x] 27. A credit tie is decided without ids (ADR-0028: nothing depends on ids surviving a rebuild): the credit
      heard first in the timeframe (its earliest `local_ts`), then the credit's identity (raw name, artist names, MB
      artists, title feats) in byte order. Tests: a tie goes to the credit heard first whatever the ids; a tie on the
      same local second goes to the identity order; `make bench` within budget. Done: green; the vote runs for the
      page's tracks only, over `listens_track` (grouped per credit in index order): 240.0 ms at 1M. 24a's single
      pass (212.3 ms) packed the tie into `MAX(plays × 2^32 − credit_id)`, which needs ids; ADR-0013 records the
      variants measured
- [x] 28. `WithoutFeats` takes the raw spelling only when it cleans to the cleaned result (a dash variant such as
      U+2010 before a part is left dangling in the raw title). Test: "Song \u2010 (feat. X)" is "Song". Done: green
- [x] 29. The migrations README: 00003 puts `credit_id` right after `track_id`. Done: written

### The owner's review of slices 19 to 29 (2026-12-10, PR #8)

The tie rule (heard first in the timeframe, then the credit's identity in byte order) is confirmed and recorded in
ADR-0012. Question 31 is answered: "Untitled track" for guests. Top tracks at 240.0 ms against 250 ms is too close:
rank the tracks first, then vote the credit only for the returned page; keep migration 00003 only if it still helps.

- [x] 30. Question 31: `keys.WithoutFeats` is "" for a title that is nothing but feat. parts; a guest's top tracks
      show it as "Untitled track", top releases (the same function) as "Untitled release"; the admin's as stored.
      Tests: the `WithoutFeats` table ("(feat. Hidden)", "(feat. A) [ft. B]", one behind a format character → "";
      a bare "feat. Hidden" is no feat. part, ADR-0010); the service: guest, admin, guest with the cache unchanged.
      Docs: ADR-0012 (with the tie rule confirmed), the digest, README, OpenAPI descriptions. Done: green
- [x] 31. Top tracks in two steps, in one read snapshot: `TopTracks` ranks the page without the credit and without a
      window over every track (the page is the top rows by plays, title, id; the rank of a row with the page's top
      plays is 1 + the tracks with more, any other's the offset + its rank within the page), then `TopTrackCredits`
      votes the credit for the page's track ids only (≤ 500, `sqlc.slice`). Tests: slice 19's and 27's credit tests
      unchanged; `TestTopTracksPagesMatchReference`: a random chart with ties of up to 7 tracks, two credits, a hidden
      track, a hidden artist and excluded listens; every page (limit 1 to n + 1, offset 0 to n + 1) equals its slice
      of a chart computed by hand, ranks, credits and total included (a naive offset + 1 rank for a tie across the
      page edge fails it). Done: green
- [x] 32. Migration 00003 kept or dropped by measurement at 1M with the new queries. Done: kept. With 00002's column
      order the vote reads each listen's row: all-time top tracks 686 ms, with 00003 192 ms on the same database
      (ADR-0013)
- [x] 33. `make bench`: all-time top tracks p95 at 1M with a comfortable margin under 250 ms; ADR-0013's M7
      measurements, the table above, the handoff and PR #8's description updated. Done: 186.2 ms (64 ms under the
      budget; was 240.0 ms), per year 102.5 ms; every budget met; `make check` green
- [x] Review of slices 30 to 33 (`/code-review`, 2026-12-10), focused on ranks of ties across a page edge, an offset
      past the end, empty timeframes and the guest/admin cache split: those four hold (the page-local rank equals a
      global `RANK()`, a page past the end counts with `CountTopTracks`, an empty range is total 0, the guest copy is
      new entries and credit slices). 5 findings. Fixed below, each test first: a credit row of a track off the page
      went to the first entry (34), the store's error paths and the one snapshot untested (35). Asked: a bare
      "feat. Hidden" title is shown to guests as is (question 32); "heard first" compares `local_ts`, which a DST
      fall-back hour runs backwards (question 33, from slice 27). Dropped: ". (feat. Hidden)" shows a guest "." (the
      submitted title's remainder names nobody, and a title such as "..." is real; "Untitled" is for nothing left).
- [x] 34. `attachCredits`: a credit row for a track that isn't on the page is an error, not attached to the first
      entry (a missing map key is 0). Test: `TestAttachCredits` (rows go to their own entries; an off-page row is an
      error and attaches nowhere). Done: green
- [x] 35. The store's top tracks error paths and its one snapshot, through a test hook after the rank query: a
      canceled context fails `BeginTx`, the credit vote and the past-the-end count, each wrapped with its step; a
      write between the two steps changes neither the page nor its credit, and the next call sees it. Done: green

### The owner's answers to questions 32 and 33 (2026-12-10, PR #8)

Q32: for guests' display only, a title that starts with an unbracketed "feat." or "featuring" (any case) part loses
it; "ft." does not ("Ft. Lauderdale"); keys and ADR-0010 unchanged. Q33: "heard first" is local time; no code change.

- [x] 36. `keys.WithoutFeats` drops a leading unbracketed "feat."/"featuring" part (a display-only flag of
      `blankFeats`; `stripFeats` and every key unchanged). Tests: the `WithoutFeats` table ("feat. Hidden",
      "FEATURING Hidden", one behind a format character → ""; "feat. Hidden - Song" → "Song"; "ft. Hidden",
      "Ft. Lauderdale", "Featuring", "Feature Presentation", "feat Hidden" unchanged); the track key of "feat. X" and
      "Feat. X - Song" unchanged; the service: a guest sees "feat. Hidden" as "Untitled track", a release
      "Featuring Hidden" as "Untitled release", "Ft. Lauderdale" as is; the admin as stored; the cache unchanged.
      Done: green
- [x] 37. Docs: ADR-0012 (both answers), the digest, README, OpenAPI descriptions, questions 32 and 33 settled, the
      handoff, PR #8's description. Done: `make check` green, pushed

### Handoff (M7, 2026-12-10)

- **Done:** every slice (1 to 18, 17a) and the review above. The server answers `GET /api/stats/top-artists`,
  `/top-tracks`, `/top-releases`, `/heatmap`, `/totals` and `/streaks` for any timeframe, for guests (their allowed
  kinds) and the admin, cached by `db_generation`; an import or sync that changed listens warms the all-time totals.
- **Checks:** `make check` green; `make bench` green (the table above). `make docker-test` not run: the image is
  unchanged.
- **PR:** https://github.com/tilnp/cassetta/pull/8 (open, waiting for the owner's review).
- **Next:** the owner reviews PR #8. M8 (frontend) after the merge.
- **Questions 29 and 30** (owner, 2026-12-10): slices 19 to 25 above. Each top track carries its most-played credit
  in the timeframe; a guest's leaves hidden artists out and a guest's track titles drop their feat. parts; migration
  00003 reorders `listens_track` for it (top tracks 212.3 ms at 1M, budget 250 ms). `make check` and `make bench`
  green; PR #8's description updated. A credit tie goes to the credit heard first, not the lowest id (ADR-0028).
- **Review:** `/code-review` of slices 19 to 25 (6 findings: 4 fixed in slices 26 to 29, 2 accepted or asked, see
  above); `/security-review`: no finding. `make bench` after slice 27: every budget met, top tracks 240.0 ms all time
  at 1M (10 ms under the budget).
- **The owner's review (2026-12-10), slices 30 to 33:** the tie rule confirmed (ADR-0012). Question 31 answered: a
  guest sees a title that is nothing but feat. parts as "Untitled track", and as "Untitled release" for a release
  title, which passes through the same function. The owner confirmed the release wording on 2026-12-10 (closed,
  recorded in ADR-0012). Top tracks rank first, then vote the credit for the page only, in one read snapshot: 186.2 ms
  all time at 1M (was 240.0 ms); migration 00003 kept (686 ms without it). `make check` and `make bench` green; PR #8's
  description updated. No `/code-review` run on slices 30 to 33 (the owner's instructions end at the push).
- **Review of slices 30 to 33 (2026-12-10):** "Untitled release" confirmed by the owner and recorded in ADR-0012.
  `/code-review` on the commits since the last review (5 findings): the four focus points hold (ranks of ties across
  a page edge, an offset past the end, empty timeframes, the guest/admin cache split); fixed in slices 34 and 35; two
  owner questions (32, 33); one dropped (see the review above). `make check` green.
- **Questions 32 and 33 (owner, 2026-12-10):** a guest's titles also drop a leading unbracketed "feat."/"featuring"
  part, not "ft." (slice 36, display only, keys unchanged); "heard first" is local time, no code change. Both in
  ADR-0012 (slice 37). `make check` green; `make bench` not re-run (the stats queries are unchanged).
- **Open:** none for M7. For M11: Apply's warm-up, like the import's and the sync's, runs after the job lock is
  released. For M8: a guest's track titles come without feat. parts; the frontend shows the credit list.
