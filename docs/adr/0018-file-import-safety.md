# 0018. File import safety

- **Status:** Accepted; amended 2026-12-05 after the export scan (see [Amendment](#amendment-2026-12-05)) and
  2026-12-08 with the implementation and the owner's decisions on its review (see
  [Amendment](#amendment-2026-12-08-the-implementation)) and 2026-12-22 (see
  [Amendment](#amendment-2026-12-22-the-outcome-and-analyze)) and 2026-12-25 (see
  [Amendment](#amendment-2026-12-25-a-restores-upload))
- **Date:** 2026-12-04

## Context

The ListenBrainz export import accepts a user-uploaded zip: the largest attack surface in the app (zip bombs, path
traversal, huge lines, wrong file types, memory exhaustion).

## Decision

- Upload: admin only, streamed to a temp file under `/data/tmp` through `http.MaxBytesReader` (default cap 1 GiB).
  Never buffered in memory.
- Type check by magic bytes (`PK\x03\x04`), not by name or Content-Type.
- The uploaded zip is the only file written: one temp file, deleted when the job ends (success or failure) and on
  startup if a crash left one behind. It is read in place with `archive/zip`, entry by entry, as bounded streams;
  **no entry is ever extracted to disk.**
  Limits: at most 10,000 entries; per-entry and total **uncompressed bytes are counted while reading** (default
  total cap 4 GiB), not trusted from headers; nested archives are not opened.
- Entry names are validated (no absolute paths, no `..`, no backslashes or NUL), and only the expected entries are
  read (`user.json`, `listens/**/*.jsonl`); everything else is ignored.
- JSONL is parsed line by line with a maximum line length (default 1 MiB) and strict decoding into a fixed struct;
  bad lines are counted and skipped, with a cap after which the import fails.
- The import runs as a job (`import_jobs`) with progress, batched writes through the normal ingest path (as an
  `export` batch, so a duplicate changes nothing, ADR-0006), and a final report: listens read, inserted, rejected by
  reason, and duplicates (read − inserted − rejected, not stored separately). The job takes the global job lock
  (ADR-0017); an upload while another job runs is refused with 409 before anything is written. It ends with
  `ANALYZE` (ADR-0003).
- Fuzz tests for the zip walker and JSONL reader; fixtures for a zip bomb, nested zip, `../` and absolute names, an
  oversized line, wrong magic, an oversize upload and a truncated archive; a streaming test asserts bounded memory
  with a large synthetic export.

## Consequences

- Limits are configurable but have safe defaults, checked against a real export (amendment below).

## Amendment (2026-12-05)

The M2 export scan of a real ListenBrainz export (50,000 listens, a demo count: ADR-0006, March 2023 to December 2026, 47 archive entries) (10.8 MB compressed) stays far below half of every default, so the defaults stand:
largest line 2,754 B (limit 1 MiB), 47 entries (limit 10,000), largest entry 4.1 MB and total 57.3 MB uncompressed
(limit 4 GiB).

## Amendment (2026-12-08): the implementation

M5 implements the decision as follows; where it is stricter than the text above, this section holds.

- **Request.** `POST /api/imports` takes the zip itself as the body (`application/zip`, else 415), not multipart, so
  nothing is parsed before the bytes reach the temp file. The JSON body check and the request validator's body and
  security checks read whole bodies (kin-openapi decompresses a zip body in memory), so the upload skips them; its
  query is validated. A `Content-Length` over the cap is a 413 before anything is read; otherwise the body is capped
  while it streams (`http.MaxBytesReader` and the service's own count).
- **Order of the checks in the request**, each refusal leaving nothing behind: admin (401); shutting down (503);
  the upload guard (409, before a byte is read); a current account (409); the rate limit, 5 uploads, then 1 per 10
  minutes (429 with `Retry-After`); the body streamed to `/data/tmp/import-*.zip` (directory mode 0700); magic bytes
  (400 `zip`); the archive's structure (400 `archive`); `user.json`, at most 64 KiB, naming a valid username (400
  `export`); that username the account's, ignoring case, unless `confirmUsernameMismatch=true`; then the job lock,
  waited for up to 20 s (409 if another job still holds it: the upload deleted, its rate-limit token given back)
  and, under it, the same account still current (409). Then 202, and the import runs as a background job.
- **Username mismatch.** An export of another ListenBrainz user than the account's is not imported without
  confirmation (ADR-0006, ADR-0016): a 400 of its own problem type, `username-mismatch`, listed with its URI, title
  and detail in docs/api/problems.md. It names `confirmUsernameMismatch` (rule `usernameMismatch`) and never the
  usernames. The same upload with `confirmUsernameMismatch=true` imports it into the current account. A client
  tells it from other 400s by its type, not by parsing the errors list.
- **Upload guard and job lock.** The upload holds no job lock while it is received: an upload of up to an hour
  would otherwise block every sync and rebuild meanwhile. A guard in the import service admits one upload at a
  time, held from before the body is read until its import ends (a second one gets 409 before a byte is read), so
  `/data/tmp` holds one upload and memory one import. The job lock (ADR-0017) is taken only once the upload is
  received and checked, and held until the job ends. An upload that finds another job holding it then waits for
  it, trying every 100 ms, up to 20 s: a job that ends within that doesn't refuse a whole upload. The wait is
  20 s, not the 60 s first chosen (owner, 2026-12-08), so that the answer comes well before a reverse proxy's
  default read timeout (nginx: 60 s), and no proxy setting is needed. If the job still runs, the upload is refused
  with 409 and deleted, and its rate-limit token is given back: the upload was fine, only the timing was not. A
  client that goes away ends the wait, and so does the shutdown, at once, with a 503 (`serve` closes the import
  service as the HTTP shutdown begins). When the body ends, the answer's write deadline moves to cover the checks
  and the wait (80 s, then the write timeout); net/http clears the read deadline itself after the body. Under the
  lock the account is read again and must be the one the upload was checked against: a user change runs under the
  lock.
- **Slow uploads.** The server's fixed timeouts would cut a large upload off: each read moves the connection's read
  deadline 60 s ahead, never past 1 hour from the first read, and the write deadline after it. An upload holds the
  upload guard, never the job lock, for at most that long. One that runs past a deadline gets the 400 `read`:
  net/http cancels the request's context then, as for a client that went away, so the service tells the two apart
  by the deadline error.
- **The archive's structure**, checked before `archive/zip` parses anything (it allocates a record for every
  central-directory entry it finds, whatever the end record declares): the end record is the last 22 bytes (no
  archive comment, nothing after it), on a single disk, without zip64 (markers or records); the central directory
  sits right before it, at most 10 MiB, and its records tile it exactly, at most 10,000, as many as declared.
  Prepended data is refused. The entries read have their local headers checked when the archive is opened, and
  their data must not overlap or run into the central directory: entries that share their data (an
  overlapping-entry bomb) are refused before anything is inflated.
- **Names.** Every entry's name is checked, not only the read ones: UTF-8; no absolute path, `.`, `..` or empty
  segment; no backslash, colon or control character; no duplicate. One unsafe name refuses the archive. The entries
  read are stored or deflated, never encrypted.
- **Reading.** At most 1 GiB per entry and 4 GiB per pass, uncompressed, counted while reading; `archive/zip` also
  refuses an entry longer than its header says. A listens entry that starts with zip magic is a nested archive and
  refused. Lines are at most 1 MiB, decoded strictly (`encoding/json/v2`: exact member names; duplicate members,
  invalid UTF-8, lone surrogates and trailing data refused; unknown members ignored; a member of the wrong type makes
  the line malformed, except `listened_at`, which is then rejected as `invalid_listened_at`, ADR-0006).
- **Verify pass.** The job reads the whole archive and decodes every line under every limit, with at most 1,000
  malformed lines, before it writes anything: a malicious or broken archive fails with no listen stored. Then it
  ingests in batches of 1,000 listens, or fewer once a batch holds about 8 MiB decoded (its lines' bytes plus a value
  per list element, which an empty element's 3 bytes decode to many times over; 1,000 lines of up to 1 MiB would
  otherwise be 1 GiB in memory, or more), and stores the progress after each. A failure after the verify pass (a
  database error, a shutdown) keeps the batches stored; importing the export again completes it (ADR-0006).
- **Failures** are stored as fixed classes (`invalid_archive`, `too_large`, `line_too_long`, `too_many_malformed`,
  `interrupted`, `internal`), never input or a library's text. A disk error reading the upload back is `internal`
  (in the request, a 500), never blamed on the archive: the reader keeps the first read error that is no end of
  data, and reports it in place of the archive error it caused.
- **Temp files.** Deleted when the job ends, and at startup, before the server listens, with the imports a crash
  interrupted failed as `interrupted` (under the job lock; left while another process holds it). An upload that
  another process is still receiving holds no lock. Deleting it does that process no harm: it writes and reads the
  file through its open handle. Shutdown interrupts a running import before the database closes.
- **Memory.** A synthetic export of 1M listens (80 MB) imports with a peak Go heap of 6 MiB (`make bench` fails over
  64 MiB), at 11,300 listens/s; on 2026-12-24, after the fixes of iteration 1, at about 10,000.
- **The limits are fixed constants** (the owner's decision on [question 24](https://github.com/tilnp/cassetta/blob/v0.5.0/docs/history/questions.md)): the upload cap and
  timeouts, the archive and line limits, the malformed-line cap, the batch sizes, the rate limit and the lock wait
  above. No
  `CASSETTA_*` variable or setting changes them; this replaces "configurable" in the Consequences. The import
  service's options exist only so that tests can set small ones; `serve` passes none. A limit changes with a new
  release and an amendment here.

## Amendment (2026-12-22): the outcome and `ANALYZE`

An import's outcome shared one 30 s deadline with the `ANALYZE` before it, so a slow one left the import `running` until
the next restart failed it. Owner decision, as for a sync (ADR-0017): storing the outcome has a deadline of its own that
starts right before the write, and it outlives a shutdown; `ANALYZE` has its own 30 s and a shutdown cancels it at once,
so the outcome is stored within Docker's default 10 s stop grace period. An import whose `ANALYZE` fails or is canceled
is still ok, but the statistics stay old until the next `ANALYZE`; importing the same export again inserts nothing and
doesn't run it (accepted limit, ADR-0017's amendment of the same day).

## Amendment (2026-12-22): a listen's size

A line may be 1 MiB, so one listen could carry a name, or lists of names, a hundred times longer than any real one, and
everything stored or computed from a listen had to cope with that. ListenBrainz refuses a submission over 10,240 bytes
(`MAX_LISTEN_SIZE`, "Maximum overall listen size in bytes, to prevent egregious spamming",
[its API documentation](https://listenbrainz.readthedocs.io/en/latest/users/api/core.html)), so no listen it holds is
larger. Owner decision (question 45): **a listen whose submitted part is over 10,240 bytes is refused**, in an import and
in a sync, which share the decoder (`listen.DecodeLB`).

- **Measured** is what the user submitted: `track_metadata` with only `artist_name`, `track_name`, `release_name` and
  `additional_info`, as compact JSON in UTF-8 without optional escapes, so white space and `\u` escapes, which differ
  between an export and the API, don't change the verdict. `mbid_mapping`, which LB adds, doesn't count: only the 1 MiB
  line limit (a sync: the 16 MiB page) bounds it.
- **Such a listen is malformed** (owner, 2026-12-22): skipped, counted under `malformed` and paged by in a sync like any
  other malformed listen (ADR-0017). More than 1,000 of them fail an import. The malformed listens skipped are logged in
  one line per import, and per page of a sync, with their number and how many are only over the limit; never their
  content.
- The owner's export has none over the limit: 50,000 listens, the largest submitted part 1,846 bytes.

## Amendment (2026-12-22): bounded work and memory

The line and batch limits bounded what a batch holds, not what it then computed: a batch that spelled an entity another
way read every spelling of it into memory to recount its display name (ADR-0010), so an export that spells one track
400,000 ways, 10 KiB each and within every limit, took gigabytes. Now:

- **A display name is picked in SQL** (`GROUP BY` the spelling, the winner first, `LIMIT 1`): one row comes back.
  An album artist's names are what the credit rules make of the release artist strings: SQL calls the Go split itself
  through a registered function (`cassetta_album_artist`), so the rules exist once.
- **A release's compilation flag** is recomputed from its listens' inputs read one at a time.
- **SQLite sorts in a temp file.** The driver is built with `SQLITE_TEMP_STORE=1` and `temp_store` is left at its default (a
  test pins both). Measured: a `GROUP BY` over 100,000 spellings of 9.9 KB wrote a 945 MiB file, the process's peak
  memory at 32 MiB. The file goes to `SQLITE_TMPDIR` when that is set, else to `/var/tmp`, `/usr/tmp` or `/tmp`;
  the image sets it to `/data`, the volume that has to hold the database anyway.
- **A batch's caches are emptied at 20,000 entries**, and the values it queues are written then: 10 KiB of artist name can
  list over a thousand artists, so 800 such listens held 264 MiB, however few bytes the batch had. Such a crafted batch
  still holds the writer for over ten seconds. A sync's removal of vanished listens cleans up in parts for the same reason.
- **A pass checks for a shutdown every 256 lines or 256 KiB read**, whichever comes first: 256 lines alone may be 256 MiB,
  minutes of decoding.
- **The job recounts at its end** (owner decision). What it queued (`stale_entities`: names and compilation flags) is
  recounted after `ANALYZE` and before the outcome is stored, also when the import failed after a batch, in transactions
  of at most 100 values or about 200 ms, so that other writers get in between. The recount has no deadline, since one
  crafted name can take minutes; it runs on the job's context, so a shutdown cancels it at once and the next start does
  the rest, in the background under the job lock (readiness doesn't wait for it: only names can be out of date). The
  outcome's own deadline starts after it, and neither its failure nor a panic in it changes the outcome: it is logged. An
  import can stay `running` while names are recounted.
- **What a name is recounted from is found by index**, whatever the planner knows: the queries fix their join order
  (`CROSS JOIN`; a new database has no statistics during its first import), and migration 00005 indexes the columns that
  name an artist.
- **Measured** (`make bench`, `TestBenchWorstCaseImport`, development machine): the largest export the limits allow, 4 GiB
  in 416,512 listens of 10,240 bytes that each spell one track another way, imports in 5 min 17 s with a peak Go heap of
  20 MiB, the same as for 64 MiB of them, the process at 85 MiB and 9 GiB of disk in use. One byte more is refused in 18 s
  with nothing stored.

## Amendment (2026-12-22): an upload at shutdown

An upload still being received when the server was told to stop held the shutdown up for its whole 8 s; then the connection
was cut without an answer and `serve` exited 1. Owner decision: it gets **an immediate 503**, as one that waits for the
job lock does, whether its client has stalled or keeps sending, and the exit is clean. Its temp file is deleted; the
client uploads the export again. The import service tells the body to stop (`Interrupt`), which moves the connection's
read deadline to now; a body that has just ended is left alone, and the import that then starts is interrupted.

An upload refused before its body has ended (401, 409, 415, 400, 503) is answered at once too, with `Connection: close`:
to keep the connection, net/http would first wait for the rest of the body, up to the read deadline if the client stalls.
The server reads on for at most 0.5 s after such an answer, so that the client gets it; a stalled one holds no shutdown up.

## Amendment (2026-12-25): a restore's upload

For M9 (ADR-0019). A backup is uploaded as an export is: the same guard (one upload at a time, of either kind, until its job ends), rate limit, caps on
time, magic bytes, checks of the archive's structure and names, and wait for the job lock. Nothing in it is extracted. Its own limits are 8 GiB unpacked, 512 MiB per
file and 32 MiB per line. It needs no verify pass: it fills a fresh database, so a bad line in the middle leaves the live one untouched.
