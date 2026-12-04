# 0025. Error handling and disclosure

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

Assume clients are hostile. Error responses are a classic leak: stack traces, SQL, file paths, library and upstream
messages tell an attacker about the system, and different messages for "no such user" and "wrong password" enable
enumeration.

## Decision

- **5xx:** always `500` `application/problem+json` with a generic title and detail ("Something went wrong") and a
  `requestId`. Never stack traces, SQL, file paths, upstream (ListenBrainz/CAA) messages or library errors. A small,
  fixed set of generic 5xx messages may exist (e.g. "Service temporarily unavailable" with 503), nothing dynamic.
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
