# 0025. Error handling and disclosure

- **Status:** Accepted; amended, last 2026-12-25 (see the amendments below)
- **Date:** 2026-12-04

## Context

Assume clients are hostile. Error responses are a classic leak: stack traces, SQL, file paths, library and upstream
messages tell an attacker about the system, and different messages for "no such user" and "wrong password" enable
enumeration.

## Decision

- **5xx:** one of a fixed set of generic `application/problem+json` responses, each with a fixed title and detail
  and a `requestId`: `500` "Something went wrong" (the default for every unexpected error) and `503` "Service
  temporarily unavailable". Nothing dynamic. Never stack traces, SQL, file paths, upstream (ListenBrainz/CAA)
  messages or library errors. Adding a status to the set is a change to this ADR. The health endpoints are the
  exception: their 503 carries the health body (ADR-0021).
- **4xx:** generic per status. A 400 lists only the failing field paths and the rule that failed, from validation;
  it never echoes submitted values. A 401 is the same for every login failure. 404 doesn't say whether something
  exists but is hidden from guests (hidden = not found for a guest).
- A recover middleware turns panics into the same generic 500.
- **Full detail** (error chain, stack, request id, route, method) goes only to the server log, which no endpoint
  exposes. Every response carries `X-Request-Id`, so a user can report it and the admin can find the log line.
- Services return typed domain errors; the api layer maps them to problems in one place. Unknown errors are 500.
- Tests force an internal error and a panic and assert both the generic body and the detailed log line.

## Consequences

- Debugging uses logs and request ids, not response bodies.
- The frontend shows its own friendly messages per status and offers the request id.

## Amendment (2026-12-07): a client's hang-up

Owner decision (M4, open question 22): a client that goes away while its request waits is no server error, so it is
not logged as a 500.

- When the error is a cancellation (`context.Canceled`) and the request's own context was canceled (net/http does so
  when the client's connection closes), the error writer logs the error at debug level as `request canceled by the
  client` and aborts the connection with `http.ErrAbortHandler`.
- The access log's `request` line is then info level, with `aborted: true` and the status actually sent (0), and no
  error-level line is written.
- A cancellation while the request's context is still live is the server's own and stays the generic 500.
- A test has a real client hang up on a login that waits for a verification slot.

## Amendment (2026-12-22): a 400 lists at most 100 failures

Owner decision (`fix/http-core`): a body under the 1 MiB cap can hold hundreds of thousands of invalid items, and the 400
listed them all, tens of MB. The `errors` list now ends after 100 entries, without a marker: which of the further
failures are left out isn't promised, and the spec says so (`maxItems`). The debug log line has the same bound.

## Amendment (2026-12-23): a response that fails after it started

A write that fails after the response has started (the client is gone) is logged as `response write failed` at warn level
and now also aborts the connection, as a panic at that point does: the access log's line says `aborted: true` with the
status sent, no longer a completed 200.

## Amendment (2026-12-23): conflicts with problem types of their own

Owner decision (open question 49, `fix/web-views`): a 409 was one generic problem, so the web app told an admin whose setup
wasn't done to wait for another job, which never helps.

- A 4xx stays generic per status, unless the client can act on what happened. Then it is a problem type of its own, listed in
  [problems.md](../api/problems.md) with a fixed title and detail: nothing dynamic, never a submitted value. `username-mismatch`
  (a 400, ADR-0018) was the first.
- The 409s with a type: `job-running` (the job lock or the upload guard is held: a sync, an import, a timezone change),
  `setup-required` (no account to sync or import into yet) and `account-changed` (another account became current during an
  upload). They answer the admin only, since the operations are the admin's.
- Any other conflict stays the generic 409, such as a second setup.
- A new type is added to the spec and problems.md first; a test compares that page with the texts the server sends.

## Amendment (2026-12-25): problem types of a restore

For M9 (ADR-0019), two problems the admin can act on:

- `backup-too-new`, a 400: a newer version of Cassetta made the backup. Restore it with that version or a newer one.
- `not-enough-space`, a 409: the data volume has too little free space for the restore. Nothing was changed. It names no size and no path; the
  server's log has the sizes.
