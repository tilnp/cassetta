# 0007. Entities and match keys

- **Status:** Accepted; amended 2026-12-06 (see [Amendment](#amendment-2026-12-06))
- **Date:** 2026-12-04

## Context

Scrobblers spell the same artist, album or track differently, and ListenBrainz's MusicBrainz mapping is sometimes
wrong; wrong matches are a main reason this app exists. Statistics need a stable entity per artist, release and
track, and the admin needs to merge and split them.

## Decision

- Artists, releases and tracks are rows created at **write time** (ingest), one catalog shared by all accounts.
- Identity is decided by **match keys**: folded strings produced only by `domain/keys` (ADR-0010).
  `artist_keys(key → artist_id)`, `release_keys(scope_artist_id, key → release_id)`,
  `track_keys(scope_artist_id, key → track_id)`.
- A merge **moves the source's keys to the target**, so later scrobbles of the merged-away spelling resolve to the
  target without any rule lookup at read time.
- MusicBrainz ids (`entity_mbids`) are **attributes and a merge-suggestion signal, never match keys**: matching on
  them would import exactly the mis-matches the app is meant to correct.
- Each listen stores its resolved `track_id`, `release_id` and `credit_id` next to its submitted and LB mapping
  columns (ADR-0006). Apply and re-resolution after a mapping change rewrite the resolved columns; submitted columns
  are never rewritten, and mapping columns change only through sync (ADR-0017).
- All of this is derived from raw listens + applied edits and can be rebuilt (ADR-0028).

## Consequences

- Reads are plain joins on ids, with no alias resolution per query.
- Merges are writes that touch listens and keys and must handle every unique constraint they cross (ADR-0011).
- One package owns all key derivation; a lint test forbids case changes (`ToLower`, `ToUpper`, `ToTitle`…) and the
  `x/text` normalization and transform packages outside `domain/keys` and `domain/search` (SearchFold, ADR-0010).

## Amendment (2026-12-06)

MusicBrainz data from LB's mapping also never decides **which artists** a listen credits or **their order**: the
submitted name does (ADR-0008, amendment of 2026-12-06). LB's MusicBrainz list attaches MBIDs to submitted artists
whose identity fold matches, and stays an attribute and a merge-suggestion signal.
