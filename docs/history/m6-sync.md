# M6: sync

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M6 Sync (done, PR #7)

Slices re-checked against ADR-0003/0006/0012/0013/0016/0017/0020/0021/0023/0025/0028 and docs/schema.md at the start
(2026-12-08), and against ListenBrainz's API docs (core API, rate limiting): `max_ts` and `min_ts` are exclusive and
may not be sent together, at most 1,000 listens a request, newest first; at most one call per second; 429 with
`X-RateLimit-Reset-In` (seconds). Choices made inside the ADRs (the PR lists them):

- `internal/outbound` is the allowlisted HTTP client (ADR-0020), shared with cover art (M12): https to an allowlisted
  host on its default port only, the address checked after DNS resolution when it is dialled, no proxy from the
  environment, redirects through the same checks. `internal/lbclient` uses it with `api.listenbrainz.org`.
- Paging: `max_ts` = the page's oldest second + 1, so that second is fetched again and its listens deduplicated
  against the previous page's; when a page is all one second, the next request starts below it. A full page that is
  all one second (more than 1,000 listens in one second) can't be paged through: the rest of that second is skipped
  and logged, and the reconciliation would show it.
- Requests at least 1 s apart (LB's rule); `X-RateLimit-Remaining: 0` waits `X-RateLimit-Reset-In`; up to 5 attempts
  per request for a 429, a 5xx or a network error (a 429 waits `X-RateLimit-Reset-In`, at most 60 s; others back off
  2, 4, 8, 16 s); a 404 is the user not found. A response body is capped at 16 MiB.
- Error classes in `sync_runs.error`: `unreachable`, `rate_limited`, `upstream` (a status or body LB shouldn't send),
  `user_not_found`, `vanished_guard`, `interrupted`, `internal`.
- The manual trigger is `POST /api/syncs` (`mode`: `incremental`, `full`, or `range` with `from` and `to`), 202 and
  the run; `GET /api/syncs` lists the latest runs and `GET /api/syncs/{id}` reads one. Rate limit: 5, then one per
  10 minutes (as uploads); a 409 for the job lock gives the token back.
- The scheduler runs incremental syncs at local midnight + k × interval in the configured zone; a local time a DST
  change skips runs at the instant `time.Date` maps it to, one that repeats runs once. A schedule or zone change
  wakes it.
- No migration: `sync_runs` and `staging_listens` exist since M3. A mismatch is not stored as a flag but derived
  from the stored `lb_count`, `local_count` and `rejected`.

- [x] 1. `outbound.Public(addr)`: false for loopback, private (RFC 1918, ULA), link-local, unspecified, multicast,
      broadcast, CGNAT, "this network", IETF protocol assignments, benchmarking, reserved, and IPv4 inside IPv6
      (mapped, NAT64, 6to4) when the IPv4 is one of those. Test: a table per range, and public addresses allowed
- [x] 2. `outbound.NewClient(Policy)`: the dialler refuses a non-public address after DNS resolution; no proxy. Tests:
      an allowlisted name resolving to `127.0.0.1` (`localhost`) and an IP literal are refused before a connection;
      the transport has no proxy
- [x] 3. Host allowlist: only https, an allowlisted host and its default port. Test: another host, scheme or port
      refused before any dial (the test server sees nothing)
- [x] 4. Redirects re-checked against the allowlist, at most 5. Tests: a redirect off the allowlist is refused (the
      target sees nothing); one on it is followed
- [x] 5. `internal/lbfake`, the fake ListenBrainz server: listens newest first, `max_ts`/`min_ts` exclusive, both
      together → 400, `count` default 25 and capped at 1,000, `listen-count`, 404 for an unknown user, 429s with
      `X-RateLimit-Reset-In` and failures on demand, a request log. Tests per behaviour
- [x] 6. `lbclient` endpoint by build: the default build's base URL is the constant `https://api.listenbrainz.org`
      and loopback is refused; only `-tags e2e` reads `CASSETTA_E2E_LB_BASE_URL` and allows loopback. Test in the
      default build: with the variable set, the client still targets the real host and refuses loopback. Test with
      `-tags e2e` (`make go-test` runs the package with the tag too): the variable is used
- [x] 7. `lbclient.Listens`: one page by `max_ts` and `count` (never `min_ts`), the username escaped as a path
      segment, the User-Agent, the body capped and decoded strictly to raw listen objects; 404 → `ErrUserNotFound`,
      another status or a bad body → `ErrUpstream`. Tests per case, incl. a username with `/`, `?`, `#` and `%`
- [x] 8. Pacing: requests at least 1 s apart, and `X-RateLimit-Remaining: 0` waits `X-RateLimit-Reset-In`. Tests with
      a fake clock
- [x] 9. 429 and retries: a 429 waits `X-RateLimit-Reset-In` (capped) and retries; a 5xx or network error backs off;
      gives up after 5 attempts (`ErrRateLimited`, `ErrUpstream`, `ErrUnreachable`); a cancelled context ends a
      wait. Tests with a fake clock: the waits and the bound
- [x] 10. `lbclient.ListenCount`. Tests: the count; 404; a bad body
- [x] 11. `lbclient.Walk`: pages backward from a bound down to a stop second, decoding each listen (malformed ones
      reported as such), deduplicating the refetched boundary second; ends at an empty page. Tests: same-second
      listens across page boundaries with a small page size, none lost or duplicated; the stop second; a page all
      one second; a full page all one second skipped and logged; no request with `min_ts`
- [x] 12. Sync run store: create (running or skipped), progress, finish (ok or failed with a class, counts,
      `lb_count`/`local_count`), read, the latest runs of an account, the latest finished non-skipped run, fail the
      interrupted ones. Tests
- [x] 13. Listen queries for sync: the account's newest `listened_at` and listen count. Tests
- [x] 14. `ingest.IngestTx`: a batch inside the caller's transaction (`IngestBatch` wraps it). Test: two batches in
      one transaction that then fails leave nothing
- [x] 15. Incremental sync job: from now back to the newest stored listen − 7 days, each page through `IngestTx`
      (origin `api`), progress per page, `AfterBulkWrite(sync)` when something changed, the run ok with its counts
      and rejections per reason. Tests: a late listen caught; a re-mapped listen keeps its id, gets the new mapping
      and is re-resolved (`updated`); rejections stored per reason
- [x] 16. Staging store: stage a page (a listen staged twice keeps the newer copy), read staged listens in key order
      by chunks, clear a run's, clear those of finished runs. Tests
- [x] 17. `ingest.RemoveTx`: delete listens and clean up what they leave (orphans, MBIDs, compilation flags, display
      names). Test: an entity only the removed listen used is gone, a name recounts, `cassetta check` passes
- [x] 18. Vanished listens: the account's stored listens in a range that the run didn't stage, and the range's
      count. Test
- [x] 19. Full and range sync: staged, then swapped in one transaction (vanished removed, staged listens through
      `IngestTx`, staging cleared), then `AfterBulkWrite(swap)`. Tests: a sync failing in the fetch or in the swap
      leaves live data byte-identical (every table dumped); re-mapped listens keep their ids; a range sync touches
      nothing outside its range
- [x] 20. Vanished-listens guard: the swap is refused (`vanished_guard`, live data unchanged, the count stored) above
      max(10, 1 % of the range's stored listens). Tests on both sides of the threshold
- [x] 21. Reconciliation after a full sync: `lb_count` read after the swap, `local_count`, a mismatch when
      |`lb_count` − `local_count` − rejected| > max(5, 0.1 % of `lb_count`). Tests on both sides; a mismatch is
      stored and flagged (`Run.Mismatch`) and logged; LB failing here leaves the run ok, unreconciled
- [x] 22. Manual trigger: admin only, 503 after Close, 409 without an account, 429 + `Retry-After` past the rate
      limit, 409 while any job holds the lock (the token given back). Tests per case
- [x] 23. Job lock race (`-race`): an import and a sync started together, exactly one runs
- [x] 24. Scheduled run: incremental; the lock taken → a `skipped` run; before setup → nothing. Tests
- [x] 25. Failures: each error class stored, no upstream text in the run or the log; Close interrupts a running sync
      (`interrupted`); startup fails interrupted runs and clears stale staging. Tests per case
- [x] 26. Scheduler `NextRun`: local midnight + k × interval in the zone. Tests: each interval; a DST day each way
      (Europe/Ljubljana); a zone whose midnight a DST change skips
- [x] 27. Scheduler loop with a fake clock: fires at `NextRun`; off → no run; a schedule change and a zone change wake
      it without a restart; Close ends it. Tests
- [x] 28. Spec first: `POST /api/syncs`, `GET /api/syncs`, `GET /api/syncs/{id}` in `docs/api/openapi.yaml`;
      `make gen`
- [x] 29. Handlers. Tests through the handler with the real service and the fake LB: trigger → 202 + `Location` →
      GET until done; the list; 409, 429 with `Retry-After`, 404
- [x] 30. `/readyz` `lastSync {at, ok}` from the latest finished run that wasn't skipped (`null` before the first); a
      failed sync keeps 200. Tests
- [x] 31. `serve` wiring: the sync service and the scheduler, startup cleanup, shutdown (Close interrupts), the
      settings and timezone services wake the scheduler. Test through `serve` with an injected fake LB client
- [x] 32. e2e: `cassetta-e2e fake-lb` (e2e build only) serves `lbfake` with seeded listens; Playwright: setup →
      `POST /api/syncs` → the run is ok with the listens fetched
- [x] 33. Docs: ADR-0017 and ADR-0020 amendments, digest, README (syncing), architecture
- [x] Review: `/code-review`, `/security-review` (outbound HTTP) and a fresh `bug-reviewer` pass; a real full sync of
      the owner's account on top of the imported export (fetched, inserted, updated, reconciliation, duration,
      `cassetta check`)

### Review (2026-12-09)

Scope `0c9110a..HEAD`, the whole milestone, in five areas: A, `outbound` + `lbclient`; B, the `lbsync` service core
(and `ingest.RemoveTx`); C, the sync persistence (store, queries, the schema's sync tables); D, the scheduler and the
`serve` wiring (settings and timezone hooks, health); E, the sync API (handlers, spec, `lbfake`, e2e). Every
coverage manifest is complete: every file in its area read. Each fix had a failing test first.

- **`/security-review`:** no finding at its bar (confidence 0.8). Checked: the outbound guard and dialler (SSRF,
  DNS rebinding, redirects, IPv6 forms, no proxy, TLS), the username in the URL, admin-only sync routes (gate and
  service), parameterized SQL, logs and error bodies without LB text or the username, bounded LB bodies, the e2e-only
  fake.
- **`/code-review`** (8 findings) and **`bug-reviewer` pass 1** (A: 5, B: 6, C: 2, D: 1, E: 2; the code review and
  the reviewers overlapped). Fixed at ≥ 50, or important in the code review:
  - a failed incremental sync left a gap below the pages it stored (d188fb0);
  - a stored listen dated in the future stopped incremental syncs (60a7ee8, corrected in pass 2 by 48bf1c2);
  - a second with more listens than a page: its stored listens were removed as vanished (3e6dbeb);
  - a page of only malformed listens failed every full sync as `upstream` (23e3cff);
  - `from`/`to` at the zero instant read as absent (c1a4362);
  - the mismatch arithmetic overflowed on an absurd LB count (509d6e3);
  - the retry debug line logged transport error text, which can quote the server (32e7c14);
  - IPv6 reserved and special-purpose space passed `Public` (086346b);
  - the e2e sync test could meet a scheduled sync (c932932; a flake, fixed without a failing run).
- Not fixed (below 50, or a nit): `/readyz` unready on a corrupt `sync_runs.rejected` row (data corruption only); no
  rate-limit refund when recording a run fails (ADR-0017 refunds only a busy lock); `from`/`to` truncated to whole
  seconds (the spec says whole seconds); `GET /api/syncs/{id}` reads a dormant account's run (one admin, no user
  change yet); the account read before the job lock (no user change exists yet: M9 must re-read it under the lock, as the import does); `finishTimeout` shared by the
  bookkeeping after a slow `ANALYZE`; `interrupted` hiding a guard refusal on a racing Close; a clock stepped back
  stalls the scheduler until it catches up; `LastSync` ordered by `finished_at`; listens at or past `max_ts` beside an
  older oldest; `.` or `..` as a username (path only, on LB's host); LB's case-sensitive user lookup in the fake.
- **`bug-reviewer` pass 2** (fresh, on A, B + E's handlers, C): one major, fixed: capping a future-dated listen at
  now claimed coverage no sync gave, leaving a gap behind an export older than a week (48bf1c2: the bound's query
  ignores listens after now). One at 50, fixed: a request the outbound client refuses was retried 5 times as
  `unreachable` (4c6c465: upstream, final). Below 50: the bound's query scanning every api listen of an account
  without an ok sync and an export (35); a clock ahead at an ok sync (40, closed by pass 3's fix); a full page
  whose last listen has no readable time reported as skipped (25).
- **`bug-reviewer` pass 3** (fresh, on the incremental bound and `lbclient`'s request errors): no critical or major
  finding, so the review ends here. Two minor at ≥ 50, fixed in one slice: an exported listen dated after its own
  submission still lifted the bound once now passed it (65), and an ok sync that started after now counted (55)
  (both in the bound's query). Below 50: a DNS answer mixing a private and a public address that also fails on the
  network is `upstream`, not `unreachable` (35).

### Real sync (2026-12-09)

A full sync of the owner's account (release build, `cassetta/dev`, schedule off) on a scratch data directory, right
after importing the export of 2026-12-04 (50,000 listens, 7.8 s):

- fetched 50,240 in 79.8 s (pages of 1,000, at most one request a second), inserted 240, updated 245, vanished 0, rejected 0.
- Inserted: 225 listens newer than the export and 15 older ones submitted late (listened 2026-12-04 20:43–21:59
  UTC, submitted after the export). Updated: 245 listens without a recording MBID in the export, mapped since,
  spread from 2023-06 to 2026-11 (a second database with only the export, diffed by listen identity): LB re-maps old
  listens, and the sync picks it up. No difference was a formatting artifact.
- Reconciliation: `lbCount` 49,950, `localCount` 50,240, rejected 0: a **mismatch** (290, 0.58 %, over max(5,
  0.1 %)). Not a Cassetta error: the listens endpoint returned 50,240 distinct listens (staged once each; every
  exported listen among them), and LB's count is exactly the listens submitted up to 2026-12-03 ~21:14 UTC (the
  290 after it are the difference): LB's cached count was about five days old. Question 27; under its answer the
  same numbers read as `lbBehind` 290, no mismatch.
- `cassetta check`: every invariant holds (also on the export-only database). The server log never names the
  username.

### Owner's answers to questions 25 to 27 (2026-12-09)

The owner answered on PR #7 (2026-12-09). Slices, each test → implement → green:

- [x] 34. Question 25: a full sync stays manual only. ADR-0017 records it as decided, not open. Done when the
      amendment and the question's row say so (docs only: `TestScheduledRunIsIncremental` already pins that the
      scheduler runs only incremental syncs)
- [x] 35. Question 27, primary check: after a full sync's swap, inside its transaction, the account's listens must
      equal the distinct listens fetched − the rejected ones + the stored listens of a skipped second that the walk
      didn't fetch (`StageStoredSecond` returns how many it staged). A difference rolls the swap back: the run fails
      as `count_mismatch` (API `countMismatch`, in the OpenAPI enum first), logged at error with the counts. Tests:
      a store that drops a staged listen → failed `count_mismatch`, the live data unchanged, the log has the counts
      and not the username; a skipped second's kept listens and a rejected listen still pass (existing tests)
- [x] 36. Question 27, LB's listen-count is one-sided: a mismatch only when `local + rejected < lb − max(5, 0.1 %
      of lb)`; when `local + rejected > lb` the run reports `lbBehind` (N, derived from the stored numbers, in the
      OpenAPI spec first) and logs it at info ("LB's listen-count is behind"), not as a mismatch. No `sync_runs`
      column changes. Tests: the threshold table one-sided; a full sync against a low LB count → no mismatch,
      `lbBehind` N, the info line; the API body
- [x] 37. Docs for 35 and 36: ADR-0006 and ADR-0017 amendments, the digest, docs/schema.md's `sync_runs` comments,
      architecture
- [x] 38. Question 26: optional `CASSETTA_CONTACT` (an email address or an http(s) URL), validated at startup (the
      error never quotes it), never logged; the User-Agent is `cassetta/<version> (<contact>)` when set, else
      `cassetta/<version>`. Tests: config valid and invalid values (the error names the variable, not the value);
      the User-Agent with and without a contact; serve passes it to the LB client. README env table,
      `.env.example`, ADR-0017's amendment
- [x] 39. CLAUDE.md: never `git add -A` or `git add .`; explicit paths only, `git status` before every commit. The PR
      description and this handoff updated

### Handoff (M6, 2026-12-09)

- **Done:** every slice (1 to 33) and the review above.
  - The server syncs listens from the ListenBrainz API: incremental syncs on the schedule (every 6 hours from local
    midnight by default), and manual incremental, full or range syncs through `POST /api/syncs`, read back at
    `GET /api/syncs` and `GET /api/syncs/{id}`. `/readyz` reports the last sync.
  - Every outbound request goes through `internal/outbound`.
  - ADR-0017's and ADR-0020's amendments record the choices.
  - A personal Claude Code hook had been committed into `.claude/settings.json` by mistake. It moved to the
    gitignored `.claude/settings.local.json` (1294dd3); main's file is unchanged by the branch.
- **Real sync:** see the real sync above. A full sync of the owner's account on top of the export: 50,240 fetched,
  240 inserted, 245 updated, 0 vanished, 79.8 s, `cassetta check` clean; flagged as a reconciliation mismatch only
  because LB's listen-count was stale (question 27). It ran before the review's fixes; none of them changes what
  that run did (no skipped second, no malformed listen, no future-dated listen, no failed run).
- **Checks:** `make check` green. `make docker-test` not run: the image is unchanged (no Dockerfile change; the
  distroless base carries the CA certificates the HTTPS client needs).
- **PR:** https://github.com/tilnp/cassetta/pull/7 (open, waiting for the owner's review).
- **Next:** the owner reviews PR #7. M7 after the merge.
- **Open:** none. Questions 25 to 27 were answered on 2026-12-09 (see the handoff below).

### Handoff (M6, owner's answers, 2026-12-09)

- **Done:** slices 34 to 39, each pushed with `make check` green.
  - Question 25: a full sync stays manual only (ADR-0017 amendment; docs only).
  - Question 27: a full sync's swap now checks, inside its transaction, that the account's listens equal the
    distinct listens fetched − the rejected ones (+ a skipped second's kept listens); a difference rolls back and
    fails the run as `count_mismatch` (API `countMismatch`). LB's listen-count is then compared one way only: a
    mismatch when `local + rejected < lb − max(5, 0.1 %)`, else `lbBehind` (the difference, logged at info). Both
    are derived; `sync_runs` gains no column. ADR-0006 and ADR-0017 amendments, schema.md, architecture, README.
  - Question 26: optional `CASSETTA_CONTACT` (email address or http(s) URL), validated at startup, never logged;
    the User-Agent is `cassetta/<version> (<contact>)` when set, else `cassetta/<version>`. README table,
    `.env.example`, ADR-0017 amendment.
  - CLAUDE.md: never `git add -A` or `git add .`; explicit paths, `git status` before every commit.
- **Not run:** `/code-review` and `bug-reviewer` on these slices (the prompt asked for test, `make check`, push and
  docs only); `make docker-test` (the image is unchanged).
- **PR:** https://github.com/tilnp/cassetta/pull/7 (description updated; waiting for the owner's review).
- **Next:** the owner reviews PR #7. M7 after the merge.
- **Open:** none.

### Review of the owner's answers (2026-12-09)

Scope `e1a3bc4..1e18462` (slices 34 to 39): the swap's count check (`checkCount`), the one-sided LB count and
`lbBehind`, `StageStoredSecond`'s count, `CASSETTA_CONTACT`, the API mapping, and the docs. Focus: can the primary
check roll back a correct sync or accept a wrong one (rejected listens, seconds with more than 1,000 listens,
listens arriving during the sync)? `/code-review` (6 findings) and one fresh `bug-reviewer` pass (3 minor; no
critical or major). Its coverage manifest is complete: every file of the area was read in full (staged.go,
reconcile.go, job.go, view.go, start.go, walk.go, the staging store and queries, ingest.go, syncs.go, config.go,
main.go, lbfake.go and the new tests). Each fix had a failing test first, one commit each:

- **A listen LB sends twice inside one page** (not at its oldest second) counted twice in `Fetched`, but staging
  kept one row. Every full sync of the account then rolled back as `count_mismatch` (code review, important;
  reviewer 65). The walk now yields each key once per page (1ebff7e).
- **A listen at or after a page's `max_ts`, beside older ones,** passed (only the oldest was checked) and was
  yielded twice: the same false `count_mismatch` (reviewer, same pattern). It is now `upstream` (deb6e13).
- **A malformed listen LB re-maps between the two fetches of a boundary second** changed bytes and was counted and
  rejected twice, which inflates `local + rejected` against LB's count (reviewer, 55, minor). It is now keyed by its
  identity when its time and msid read (`listen.RecordingMSIDOfLB`), in a namespace of its own, so that a decodable
  copy is never dropped for it (86e43ae).
- **`CASSETTA_CONTACT=https://:443`** passed: the host was only a port (reviewer, 75, minor). It now needs a
  hostname (eb39c24).
- **ADR-0017** still said only `internal` and `interrupted` log their error chain; `count_mismatch` does too, at
  error (code review, nit; 932c013).

Answers to the focus questions (the reviewer's and mine):

- **Roll back a correct sync.** The swap leaves exactly the distinct staged identities plus the kept listens, so
  `want` is wrong only when the walk yields an identity twice; the fixes above close the two ways it could.
  These cases net to zero or are consistent:
  - rejected listens of every reason (each one in `Fetched` and in `rejected`), `N.0` times;
  - seconds with more than 1,000 listens (`StageStoredSecond` counts only the stored listens it adds; a second
    skipped twice adds 0);
  - listens arriving at LB or deleted from it during the walk (paging is by time; an arrival in the boundary second
    is a new key);
  - future-dated listens (the range is every `listened_at`);
  - a retried write (the closure resets its counts, and `sqlite.Store.write` doesn't retry).
- **Accept a wrong one.** A UNIQUE identity can't be stored twice, and any staging or swap loss changes `local`.
  Listens the walk never yields (the rest of a skipped second) are left to LB's count, as designed. No path makes
  two errors cancel out: `RangeCounts`, `VanishedListens` and `FindListen` match by the same key.

Not fixed:

- **Open question 28 (owner):** a skipped second's stored listen whose LB copy was fetched but rejected (malformed)
  is kept, and its rejection still counts. `local + rejected` is then one above LB's count (a false `lbBehind` of
  1, hiding a shortfall of 1; reviewer, 55). The primary check is unaffected. Whether that listen should be kept
  (and its rejection not count against LB) or removed like in any other second is a choice for ADR-0017.
  Answered 2026-12-10, done below.
- **Dropped:**
  - A kept listen of a skipped second that the swap's `IngestTx` rejects (code review, important) has no trigger.
    Every stored listen passed the same `Validate`, and a key-version change is refused (`ErrKeyVersion`); the
    reviewer puts it below 20.
  - `lbBehind` overflowing needs `local + rejected` near 2^63 (LB's count is never negative; both are row counts).
  - Two process nits (an ADR and its digest in one change, docs with the slice): the commits are pushed and `main`
    isn't touched, so history isn't rewritten for them. They are noted for later slices.

### Handoff (M6, review of the owner's answers, 2026-12-09)

- **Done:** the review above. Four fixes and an ADR wording fix, each pushed with `make check` green.
- **PR:** https://github.com/tilnp/cassetta/pull/7 (description updated; waiting for the owner's review).
- **Next:** the owner reviews PR #7 and answers question 28. M7 after the merge.
- **Open:** question 28.

### Question 28 (2026-12-10)

The owner's answer: in a second with more than 1,000 listens, a stored listen whose LB copy is malformed is kept,
and that copy isn't counted as rejected: it is the same listen, already counted as stored (ADR-0017 amendment).

- [x] `lbclient.Listen` carries a malformed listen's identity when its `listened_at` and `recording_msid` read
      (`Identified`, `ListenedAt`, `RecordingMSID`). Test: `TestWalkGivesAMalformedListensIdentity`. Done: green.
- [x] A full sync doesn't reject a kept listen's malformed copy: the walk's identified malformed listens of a
      skipped second (held for two pages only, `copies`) are matched in the swap by `StoredNotStaged` (stored, and
      no decodable copy staged); each one leaves `rejected` and `kept`, so the count check is unchanged. The
      adjustment counts only for a committed swap. Tests: `TestFullSyncDoesNotRejectAKeptListensMalformedCopy`
      (lbBehind 0, the count check passes, a malformed copy of an unstored listen still rejected),
      `TestStoredNotStaged`, `TestCopiesStayBounded`. Done: green; ADR-0017 and the digest amended.

Noticed, not changed (outside question 28): a listen LB re-maps between two requests at a refetched second can be
yielded malformed on one page and decodable on the next (`TestWalkKeepsADecodableCopyOfAMalformedListen`). It is
stored once and its malformed copy counted as rejected, so by reading the code `lbBehind` is 1 too high for that
run, in any second (no test written yet). The primary check is unaffected. Rare (a re-map within about a second);
left for the owner to judge.

### Handoff (M6, question 28, 2026-12-10)

- **Done:** question 28 as answered, in two slices, each with `make check` green; ADR-0017 and the CLAUDE.md digest
  amended; PR #7's description updated.
- **PR:** https://github.com/tilnp/cassetta/pull/7 (waiting for the owner's review).
- **Next:** the owner reviews PR #7. M7 after the merge.
- **Open:** none; the note above (a re-mapped listen's malformed copy at a refetched second) is the owner's call.
