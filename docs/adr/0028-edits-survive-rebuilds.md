# 0028. Edits survive rebuilds

- **Status:** Accepted (the rebuild command lands with the changes engine, M11)
- **Date:** 2026-12-04

## Context

Key rules (ADR-0010) and credit splitting (ADR-0008) will improve over time. When they change, the catalog must be
re-derived from raw listens, and the admin's edits must still apply. Edits that only stored entity ids would point
at rows that no longer exist after a rebuild.

## Decision

- Entities, keys and credits are a **materialization** of raw listens + applied edits. Raw listen columns are never
  rewritten.
- `keys.Version` is stored as `settings.key_version`.
- Every change payload records **natural references**: entity kind, scope artist key, key under its version, and the
  raw spellings involved at apply time. Ids are only a cache. The same holds for art overrides, home pins and
  suggestion dismissals (`entity_ref` JSON).
- **Rebuild** (`cassetta rebuild`): re-ingest all raw listens into fresh tables with the current key version, replay
  the applied changesets in order (re-resolving refs through their raw spellings), re-attach art, pins and
  dismissals, run the invariant checks, then swap atomically. A ref that no longer resolves is reported, not
  guessed.
- Key test: after any sequence of ingests and edits, **incremental state equals rebuilt state**.
- From M3 on, nothing may depend on entity ids surviving a rebuild (URLs use ids but tolerate a 404 after a rebuild;
  bookmarks resolve through refs where it matters).

## Consequences

- Changes carry more data than ids alone.
- A key-rule change is a version bump + rebuild, never an in-place migration of keys.
