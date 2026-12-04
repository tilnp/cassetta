# 0011. Staged edits, Apply is final

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

The admin fixes the catalog: rename, merge, hide, exclude, split off a spelling, set an album artist. Edits rewrite
resolved columns on many listens and move keys; a wrong merge should be caught before it happens, not undone after.

## Decision

- Edits are staged in a **tray** (one draft changeset at a time, enforced by a partial unique index on
  `changesets(status) WHERE status = 'draft'`).
- **Preview:** the draft is applied inside a SAVEPOINT, the affected stats are read, then rolled back.
- **Apply** runs in one transaction: takes a `VACUUM INTO` snapshot first (keep the last 5 under `/data`), applies
  the changes in order, runs the invariant checks, commits. Apply is final: there is no per-change undo. Repair
  paths are later edits (split off by raw spelling) or restoring a snapshot.
- **Every merge op is specified against every UNIQUE or PRIMARY KEY it touches**, with a test where both sides
  already hold a row:
  - `artist_keys`, `release_keys`, `track_keys`: keys move to the target; releases and tracks of merged artists
    cascade-merge when their keys collide;
  - `credit_artists`: in a credit naming both source S and target T, S's row is deleted (T keeps the lower
    position), the rest are repointed, then `primary_artist_id` and display names of the touched credits are
    recomputed;
  - `entity_mbids`: insert-or-ignore into the target, then delete the source's rows;
  - `track_release_rules`, `images` (the target's art wins), `home_pins` (the target keeps its slot),
    `suggestion_dismissals` (pairs that collapse to a = b or to a duplicate are deleted).
- A property test runs random merge sequences over credits that share artists and expects Apply never to fail on
  a constraint.
- Change payloads store natural references, not just ids (ADR-0028).

## Consequences

- Snapshots cost disk (up to 5× the DB size).
- The changes engine is iteration 2 (M11); the schema for it exists from the start.
