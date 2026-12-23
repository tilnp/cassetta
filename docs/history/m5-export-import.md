# M5: export import

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M5 Export import (done, PR #6 merged 2026-12-08)

Slices re-checked against ADR-0003/0006/0017/0018/0020/0023/0025 and docs/schema.md at the start (2026-12-08).
Choices made inside the ADRs (the PR lists them):

- The upload is `POST /api/imports` with the zip itself as the body (`application/zip`), not multipart: nothing is
  parsed before the bytes reach the temp file.
- kin-openapi's request validation reads every body whole (`io.ReadAll`) and `StrictJSON` buffers it: the upload
  operation skips both. The validator still checks its content type (415).
- `archive/zip` allocates a record for every central-directory entry it finds before the count can be checked: the
  walker scans the central directory itself first (bounded, constant memory), so the entry cap holds before
  `archive/zip` parses anything.
- A username mismatch without confirmation is a 400 naming `confirmUsernameMismatch` (rule `usernameMismatch`), not
  a 409: the frontend shows a 409 as "busy" (M8), and the confirmation is a parameter the request lacks.
- In the request: job lock, account, rate limit, upload, magic bytes, archive structure and `user.json`. Then the job
  (202) runs a verify pass over every listen line (every limit, the malformed-line cap) before it writes anything,
  and only then ingests in batches. A malicious archive fails before any listen is written; a database failure after
  some batches leaves them, and re-importing completes the import (ADR-0006).
- Default limits (ADR-0018, open question 8): upload 1 GiB, 10,000 entries, uncompressed 1 GiB per entry and 4 GiB in
  total, line 1 MiB, `user.json` 64 KiB, 1,000 malformed lines. Rate limit: 5 uploads, then 1 per 10 minutes.

- [x] 1. `listen.ReasonMalformed` and `listen.DecodeLB`: one ListenBrainz listen object (an export line; a sync item
      in M6) → `listen.Raw`, strict through `encoding/json/v2` (exact member names; duplicate members, invalid UTF-8,
      lone surrogates and anything after the value refused; unknown members ignored). Test: a line shaped like the
      real export decodes to the expected Raw, `listened_at` kept as its literal (`1678376068.0`); each strictness
      rule → an error
- [x] 2. `DecodeLB`, `additional_info` and `mbid_mapping`: `release_artist_names` joined with ", " when
      `release_artist_name` is absent; `duration_ms`, else `duration` × 1000; a null mapping; a read member of the
      wrong type → an error. Test per field
- [x] 3. `internal/lbexport` central-directory scan: the end record (no archive comment; zip64), the directory right
      before it and tiled exactly by its records, at most 10,000 counted before `archive/zip` parses anything. Tests:
      a Go-written zip passes with `archive/zip`'s count; truncated, commented, prepended data, extra records past the
      declared directory, 10,001 entries → refused
- [x] 4. Entry names and selection: absolute, `..`, `.`, empty segments, backslash, NUL, invalid UTF-8 and duplicate
      names refused; an encrypted expected entry or one with a method other than store or deflate refused; only
      `user.json` and `listens/**.jsonl` are read. Test per rule
- [x] 5. Bounded reader: uncompressed bytes counted while reading, per entry and in total. Test: a header that lies
      (claims 4 GiB, or less than the data) is caught
- [x] 6. `user.json`: bounded, strict, `username` required. Tests: missing, wrong type, oversize
- [x] 7. JSONL line reader: maximum line length (exact boundary), CRLF, blank lines skipped, a last line without a
      newline; a longer line → an error. Tests
- [x] 8. Walk: every line of the listen entries in archive order, through the bounded reader; an entry whose data
      starts with a zip signature → a nested-archive error. Tests
- [x] 9. Fuzz tests: the walker (any bytes: no panic, the limits hold), the line reader, `DecodeLB`
- [x] 10. Migration 00002: `import_jobs.total` (the listens the verify pass counted, for progress). Test: migrate up
      from 00001; docs/schema.md
- [x] 11. Import job store: create, progress, finish, read, fail the interrupted ones. Tests
- [x] 12. Service upload: admin only, streamed to `<data dir>/tmp/import-*.zip` under the cap; magic bytes checked
      before anything is written. Tests: oversize → `ErrTooLarge` and nothing left in tmp; a renamed non-zip → 400
      `zip`, no file
- [x] 13. Job lock: an upload while any job runs → `ErrBusy` (409) before the body is read. Test
- [x] 14. Rate limit (ADR-0020): 429 + `Retry-After` past the limit. Test with a fake clock
- [x] 15. Structure and `user.json` checked in the request: an invalid archive → 400 `archive`, a zip that isn't an
      export → 400 `export`, no current account → 409; the temp file removed. Tests
- [x] 16. Username: a mismatch without confirmation → 400, nothing written, temp removed; with it the job starts; case
      is ignored. Tests
- [x] 17. Job: verify pass, then `export` batches through `IngestBatch`, progress per batch, final report (read,
      inserted, rejected per reason, duplicates = read − inserted − rejected), then `AfterBulkWrite(import)`. Test:
      re-importing the same export inserts 0 and changes no row
- [x] 18. Temp upload deleted when the job ends (success and failure) and at startup; `Close` cancels a running job
      (failed, `interrupted`); interrupted jobs are failed at startup. Test per case
- [x] 19. Malicious archives: zip bomb, overlapping-entry bomb, nested zip, `../` and absolute names, truncated
      archive. Test per fixture: the import fails cleanly, no listen is written, the temp file is gone, the lock free
- [x] 20. Malicious input: huge line, wrong magic, oversize upload, too many malformed lines. Test per fixture as above
- [x] 21. Spec first: `POST /api/imports` and `GET /api/imports/{id}` in `docs/api/openapi.yaml`; `make gen`
- [x] 22. Streamed upload in the api: skips `StrictJSON` and body validation (test: the validator reads no byte),
      content type checked (415), `MaxBytesReader` and a Content-Length precheck (413), read deadline extended per
      read, write deadline after the body. Tests
- [x] 23. Handlers and `serve` wiring (tmp dir, startup cleanup, `Close` on shutdown). Test: through the handler with
      the real service, upload → 202 → GET until `ok`
- [x] 24. `synth` export writer; bounded memory: peak Go heap ≤ 64 MiB while importing a 1M-listen synthetic export
      (`make bench`)
- [x] 25. Docs: README, architecture, ADR-0018 amendment (defaults, verify pass, central-directory scan), digest
- [x] Review: `/code-review`, `/security-review` and a fresh `bug-reviewer` pass focused on the import; a real import
      of the local export (duration, peak heap, counts, `cassetta check`)

### Review (2026-12-08)

Scope `9a723d1..e62cb58`, the whole milestone, in three areas: A, the archive reader (`lbexport`, the listen
decoder); B, the import service and the rate limit; C, the upload's HTTP side, the `serve` wiring, the job store,
`synth` and the bench. Every coverage manifest is complete: every file read, none skipped. Each fix below had a
failing test first.

- **`/security-review`:** no finding at its bar (confidence 0.8). Its notes were both denial of service by the admin:
  - a panic in the import goroutine took the server down (fixed, below);
  - the upload rate limit is global, not per client: kept, as there is one admin.
- **`/code-review`:** 6 findings.
  - Fixed: Close racing Start (40f5a11), phantom duplicates (b2a06ce) and no panic recovery (a53426c); details
    below.
  - The request-check order in this file was wrong: corrected (bd996cc).
  - Dropped: CleanUp leaves stale `running` rows while another process holds the job lock. Only `serve` takes the
    lock, so that means a second server on the same data directory, and the next start fails them.
  - The handoff was missing: written below.
- **`bug-reviewer` pass 1** (A: 4 findings, B: 4, C: 5):
  - Fixed at ≥ 50:
    - B 80: Close racing Start between counting the job and recording it, so the job was never interrupted.
      `setRunning` now cancels at once once Close has begun (40f5a11).
    - A 85: a blank line holding a CR (`" \r "`) counted as malformed. The fuzz oracles used `TrimSpace`, which also
      takes `\v` and `\f` (62c378f).
    - B 65 (major): a batch was bounded only by its count. 1,000 lines near the 1 MiB limit kept about 1 GiB live.
      Batches now also end at 8 MiB of lines (1943ff4).
    - B 65 (C 45 too): a failed import counted a batch that was never stored as duplicates (b2a06ce).
    - A 65: Walk checked its context only every 256 non-blank lines, so an entry of blank lines ran to its end
      after a cancel. A cancel during the last lines also returned success (a58328e).
    - C 60: an upload past its idle or absolute deadline was dropped without an answer. net/http cancels the
      request's context then, so it looked like a hang-up. It is now the 400 `read` (33043c5).
    - C 60: a 413 waited for net/http to drain up to 256 KiB more of the body, until the read deadline (60 s).
      MaxBytesReader reaches only net/http's own writer, not a wrapped one. Every 413 now closes the connection.
      Same pattern: the JSON bodies' cap, fixed by the same change (51c7d59).
    - A 55: overlapping entries (shared data) were accepted, and only the 4 GiB total stopped the bomb. Open now
      refuses data that overlap or run into the central directory (2949b6a).
    - A 50: a disk error reading the upload back was blamed on the archive (400, `invalid_archive`). It is now the
      server's (500, `internal`) (a59a258).
  - Fixed below 50:
    - A panic in a background job took the server down (a53426c). Same pattern: the timezone change job (e007303).
      The startup rules check is left to crash, since a bug there leaves a server that can never become ready.
    - B 35: an import a shutdown stopped, whose write failed with its own error, was recorded as `internal`, not
      `interrupted` (fd34a2a).
    - A, doc: ADR-0018 said a wrong-typed member makes a line malformed. `listened_at` is
      `invalid_listened_at` (ADR-0006) (bd996cc).
  - Dropped, below 50:
    - C 35: on SIGTERM during an import that inserted batches, the `ANALYZE` after it can outlast Docker's 10 s stop
      grace. The row then stays `running` and the upload stays until the next start's cleanup repairs both.
    - C 30: the same Close/Start window as B 80, already fixed.
  - Notes kept:
    - Lines of `{}` decode, so they are rejected as `invalid_listened_at`, not counted as malformed. About 1.4
      billion of them fit the 4 GiB per pass and would hold the job lock for hours.
    - An upload holds the lock for at most 1 hour.
- **`bug-reviewer` pass 2** (fresh, on the changes since e62cb58: A, the archive reader; B, the import service, the
  upload path and the timezone job): no critical or major finding, so the loop ends after this pass. Both manifests
  are complete. Every pass 1 fix was confirmed correct.
  - Fixed, with a failing test first:
    - A 90: a zip64 extra field in a central-directory record can give a local-header offset that archive/zip reads
      as negative (or near the int64 maximum). The system's read error for it was kept as a disk error, so a crafted
      file got a 500, not the 400 `archive`. A read outside the upload now ends as at the end of the data (50f61e1).
    - B 60: the batch bound counted line bytes, but an empty list element (`{},`) decodes to a 48-byte value. 9 lines
      of 1 MiB held 151 MiB. A listen now weighs its line plus a value per list element (7543d2c).
    - B 35: my `interrupted` fix dropped the cut-off write's error from the log. It is logged again, at info
      (c0fa85e).
  - Dropped, below 50:
    - B 30: a refusal before the body is read (409, 429, 415, 401) on a chunked upload that stalls waits for
      net/http to drain the body, until the server's read timeout (60 s). That is no worse than any slow client, and
      the read timeout bounds it.
    - B 25: a client that hangs up within the first 4 bytes gets a 400 `zip`, not an aborted request. Harmless:
      no 500, no error line.
- **Real import** of the local export (never committed), through `serve` with the admin's upload, at the final
  commit: see the handoff.

### Handoff (M5, 2026-12-08)

- **Done:** every slice (1 to 25) and the review above.
  - The server takes a ListenBrainz export as `POST /api/imports` (the zip as the body, streamed to `/data/tmp`).
    It checks the archive in the request, then imports it as a background job with progress at
    `GET /api/imports/{id}`. ADR-0018's amendment records every limit and check.
  - The commit `f020424` failed `make check`: it added the `zip` rule to the spec without regenerating
    `internal/api/gen`. On the owner's instruction it is squashed into the next commit, the same slice redone (see
    the owner's decisions below).
- **Real import** of the local export (`local/listenbrainz_*.zip`, never committed), through `serve` and the API
  at c0fa85e:
  - 50,000 listens read, 50,000 inserted, 0 rejected (every reason 0), 0 duplicates. The upload was 10.8 MB.
  - 7.7 s from the upload's start to the job's end.
  - Peak Go heap during the import: 8 MB at most at the start of a GC, 4 MB at most live (383 GCs). The process's
    peak RSS is 150 MiB, set by the sign-in's argon2id (64 MiB), not by the import.
  - `cassetta check` passes, and `/data/tmp` is empty after the job.
- **Bench** at c0fa85e: 1M synthetic listens (an 80 MB export) import in 1 m 32 s (10.8k listens/s) with a peak Go
  heap of 6 MiB (bound 64 MiB); `cassetta check` is clean.
- **Checks:** `make check` green. `make docker-test` not run: the image is unchanged (no Dockerfile or runtime-layout
  change; `/data/tmp` is created at startup).
- **PR:** https://github.com/tilnp/cassetta/pull/6 (open, waiting for the owner's review).
- **Next:** the owner reviews PR #6. M6 after the merge.
- **Open:** see the update below.

### Owner decisions on PR #6 (2026-12-08)

The owner's review of PR #6 decided:

- Question 24: the import limits stay fixed constants, and ADR-0018 says so.
- Username mismatch: the status stays 400, but the problem has a type of its own (`username-mismatch`). Sending the
  same export again with `confirmUsernameMismatch=true` imports it anyway (ADR-0006: a mismatch needs an explicit
  confirmation). Both paths are tested.
- The job lock is no longer held while the upload is received. A separate one-upload-at-a-time guard covers the
  upload, and the job lock is taken once the file is received and validated, so a slow upload doesn't block a sync.
- The branch is rewritten so that every commit passes `make check`: `f020424` is squashed into the next commit.

Slices, each test first:

- [x] 1. History: `f020424` squashed into its successor, now `2657504`.
      - Done with plumbing: every later commit keeps its own tree, author, dates and message.
      - Verified: the final tree is identical (same tree hash, empty diff). `c9435fa`, which was pushed together with
        the next commit and never checked on its own, passes the Go checks; its only difference from that commit
        is the fix for a flaky test probe.
      - Pushed with `--force-with-lease` (pinned to the old head `96dc730`), `make check` green.
      - The hashes quoted in this section are remapped to the rewritten commits.
- [x] 2. Problem types: a `ValidationError` can name a problem type (`errs.ProblemType`).
      - The api maps a known type to its URI, title and detail (listed in `docs/api/problems.md`); an unknown type
        stays generic. Spec first.
      - Test: the ErrorWriter gives the typed problem with its `errors` list, and the generic ones stay `about:blank`.
      - Done: `username-mismatch`, URI `…/docs/api/problems.md#username-mismatch`; a test holds `problems.md` and
        the api's table in step.
- [x] 3. Username mismatch: the service's refusal carries `username-mismatch`.
      - Test through `serve`: another user's export gets a 400 with the type and the
        `confirmUsernameMismatch`/`usernameMismatch` error, and nothing is imported. The same file with
        `confirmUsernameMismatch=true` gets 202, then the import is ok.
      - Done: `TestServeAsksToConfirmAnotherUsersExport` (cmd/cassetta) covers both paths; the unconfirmed upload
        leaves no temp file and no import; the service test checks the type.
- [x] 4. Upload guard: one upload or import at a time (409 before the body is read). The job lock is taken after the
      upload is received and validated, and the job holds it until it ends. If another job holds it then: 409, the
      upload deleted.
      - Test: a slow upload doesn't block a sync; the job lock is free while the body is read.
      - Test: a job that holds the lock when the upload is complete refuses it cleanly.
      - Test: a second upload during an upload or an import is refused before it is read.
      - Done: `TestASlowUploadDoesNotBlockASync`, `TestStartTakesTheLockOnceTheUploadIsChecked` (a broken upload
        gets its 400 while the lock is held; a good one is read whole, then 409, deleted),
        `TestStartRefusesWhileAnImportRuns`. Also: the account is read before the upload (409 before setup) and
        checked again under the job lock, where M9's user change will run (`TestStartRechecksTheAccountUnderTheLock`:
        409 if it changed). The spec's order of checks follows.
- [x] 5. Docs: the ADR-0018 amendment (fixed limits, the problem type, the guard and the order of the checks), the
      digest, README, architecture, and question 24 marked decided.
      - Done: ADR-0018's 2026-12-08 amendment gains "Username mismatch" and "Upload guard and job lock", the new
        order of checks, and "The limits are fixed constants" (replacing "configurable"); the digest, the ADR
        index, README (mismatch, one upload at a time), architecture; question 24 settled.
- [x] 6. `/security-review` on these changes, the PR description, the handoff.
      - `/security-review` on `40dd440..dac5554`: no finding at its bar. Checked:
        - no import writes alongside another job: nothing before the lock touches the database;
        - no import lands in a replaced account;
        - every refusal releases the guard and the lock, and leaves no file;
        - CleanUp deleting another process's upload in flight does no harm;
        - the typed problem quotes no input or username;
        - admin-only is enforced first, as before;
        - shutdown.
        It noted two availability-only effects, both documented: a 409 at the lock after the upload has used its rate
        token, and a starting server's CleanUp briefly holding the lock.
      - The real import, rerun at `dac5554`: 50,000 read and inserted, 0 rejected, 7.5 s, Go heap at most 8 MB at a
        GC's start and 4 MB live, `cassetta check` passes, `/data/tmp` empty.
      - The PR description lists the decisions, the new security decisions (16: the guard, then the lock) and the
        remapped hashes.

### Handoff (owner decisions, 2026-12-08)

- **Done:** slices 1 to 6 above. Commits: `192ee5e` problem types, `472415e` username-mismatch, `48ee282` the
  upload guard and the lock after validation, `dac5554` ADR-0018 and the docs. Every push passed `make check`.
- **PR:** https://github.com/tilnp/cassetta/pull/6, description updated, still waiting for the owner's review.
- **Next:** the owner reviews PR #6. M6 after the merge.
- **Open, for the owner to confirm in review:**
  - An upload that is complete while another job holds the lock is refused with 409 after it was read whole, and
    it has used a rate-limit token. A try-and-release of the lock before reading would refuse it early, but it could
    make a sync that starts at that instant fail. Kept as decided: the lock only after the upload is checked.
    (Superseded by the owner's tweak below: a 60 s wait, and the token given back.)
  - The upload rate limit stays global (one admin).

### Owner tweak on PR #6: wait for the job lock (2026-12-08)

The owner asked for this: when an upload has been received and checked but the job lock is busy, wait up to 60 s
for it before refusing. If the wait still ends in a busy 409, the upload's rate-limit token is given back. Both
outcomes are tested. Slices, each test first:

- [x] 1. `ratelimit.Bucket.Refund` gives a taken token back, never past the burst.
      - Test: after a refund the next take succeeds; refunds on a full bucket add nothing.
- [x] 2. The service waits for the job lock, polling it, up to `Options.LockWait` (default 60 s, a fixed constant
      like the other limits).
      - Test: a lock freed within the wait → the import runs.
      - Test: a lock held past the wait → 409, the upload deleted, and the token is back (the next upload isn't
        rate limited).
      - Test: a client that hangs up during the wait gets its context's error.
      - Test: Close ends the wait at once with a 503, and nothing is left behind.
      - The spec says so.
      - Done: `acquire` tries the lock every 100 ms. `TestStartWaitsForTheLock`,
        `TestStartGivesTheTokenBackWhenTheLockStaysBusy`, `TestALockWaitEndsWhenTheClientGoesAway` and
        `TestCloseEndsALockWait` pass 10 runs in a row with `-race`.
- [x] 3. When the body ends, the api moves the write deadline once, to cover the checks and the wait.
      - My first premise was wrong: net/http's read after the body does not cancel the request at the last read's
        deadline, because it clears the read deadline when it starts (`startBackgroundRead`).
      - The write deadline was still the last read's: the read deadline (capped at the upload's 1 h end) plus 60 s.
        An upload ending at its limit could then lose its answer after a full wait.
      - At the body's end the write deadline is now `UploadCheckTimeout` (the 60 s wait + 60 s) + `WriteTimeout`,
        and a read after the end moves nothing back.
      - Tests: `TestTheBodysEndMovesTheWriteDeadline` (red first: 61 s), and
        `TestTheRequestOutlivesTheIdleTimeoutAfterTheBody`, a regression guard that the context survives.
- [x] 4. `serve` closes the import service when the HTTP shutdown begins, so an upload waiting for the lock is
      answered with a 503 at once. Without it, the shutdown would wait out its 8 s and exit 1.
      - Test: SIGTERM during a lock wait → 503, and serve exits 0 promptly.
      - Done: `srv.RegisterOnShutdown(importSvc.Close)`. `TestServeAnswersALockWaitAtShutdown` was red first (8.6 s,
        exit 1); with the change it passes 3 runs in a row with `-race`.
- [x] 5. Docs (ADR-0018, README), the PR description, the handoff.
      - ADR-0018: the order of checks, "Upload guard and job lock" (the wait, the refund, the shutdown, the write
        deadline) and the fixed limits include the lock wait. The digest, README and architecture follow.
      - The real import, rerun at `2b02dc1`: 50,000 read and inserted, 0 rejected, 8.1 s, Go heap at most 8 MB at a
        GC's start and 4 MB live, `cassetta check` passes, `/data/tmp` empty.

#### Handoff (the lock-wait tweak, 2026-12-08)

- **Done:** slices 1 to 5. Commits: `3793405` Refund, `8babf67` the wait and the refund, `a39bc03` the write
  deadline after the body, `2b02dc1` serve answers a wait at shutdown, plus the docs commit. Every push passed `make
  check`.
- **Beyond the request:** slices 3 and 4, needed so that a 60 s wait is answered:
  - The answer's write deadline after the body: an upload ending at its 1 h limit could have lost its answer.
  - The shutdown: SIGTERM during a wait would have held serve for its 8 s timeout, then exited 1 without an answer.
- **Not run:** `/security-review`, not asked for this tweak. The change touches the upload path; a fresh pass before
  the merge is the owner's call.
- **PR:** https://github.com/tilnp/cassetta/pull/6, description updated, waiting for the owner's review.
- **Next:** the owner reviews PR #6. M6 after the merge.
- **README:** behind nginx, `proxy_read_timeout 120s;` too. Its default, 60 s, would answer 504 during a full wait.
  (Superseded by the 20 s wait below: no proxy setting is needed.)
- **Open:** the upload rate limit stays global (one admin).

### Owner tweak on PR #6: a 20 s lock wait (2026-12-08)

The owner asked for this: reduce the upload's lock wait from 60 s to 20 s, below nginx's default 60 s
`proxy_read_timeout`, and drop the README's `proxy_read_timeout 120s` requirement. Tests keep a short or injected
wait, never real seconds. Then `/security-review` on the commits since `dac5554`.

- [x] 1. `DefaultLockWait` is 20 s.
      - Test: the default is 20 s; the other tests keep their injected waits (100 ms in the fixture, and upper bounds
        that end within 300 ms).
      - The spec, ADR-0018, the digest, README (no proxy read timeout) and architecture follow.
      - Done: `TestTheLockWaitDefaultsTo20Seconds` was red first. The answer's write allowance after the body is the
        wait + 60 s, now 80 s, and ADR-0018 says so.
- [x] 2. `/security-review` on `dac5554..HEAD` (the lock wait, the token refund, the write deadline, the shutdown
      close); its result recorded here and in the PR description.
      - No finding at its bar. Checked:
        - no import writes alongside another job: the wait only polls the unchanged flock, and the guard admits one
          upload;
        - every refusal during or after the wait leaves no file, guard or lock;
        - only the admin reaches the wait and the refund, and each refund pairs with one take, never past the
          burst;
        - the moved write deadline applies only after a real end of the body (a truncated one is
          `io.ErrUnexpectedEOF`) and writes nothing extra;
        - Close at shutdown start can't panic on its second call, and no import writes after the database closes;
        - the new error texts are fixed strings.

#### Handoff (the 20 s wait, 2026-12-08)

- **Done:** `8787caf` makes the wait 20 s, and the README asks for no proxy read timeout. `/security-review` on
  `dac5554..HEAD` found nothing. Every push passed `make check`.
- **PR:** https://github.com/tilnp/cassetta/pull/6, description updated, waiting for the owner's review.
- **Next:** the owner reviews PR #6. M6 after the merge.
- **Open:** the upload rate limit stays global (one admin).
