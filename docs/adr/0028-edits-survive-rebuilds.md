# 0028. Edits survive rebuilds

- **Status:** Accepted (the rebuild command lands with the changes engine, M11); amended 2026-12-25 (see
  [Amendment](#amendment-2026-12-25-cover-art) and [Amendment](#amendment-2026-12-25-a-restore-derives-the-catalog-again));
  the admin's own cover taken out 2026-12-28 (ADR-0022)
- **Date:** 2026-12-04

## Context

Key rules (ADR-0010) and credit splitting (ADR-0008) will improve over time. When they change, the catalog must be
re-derived from raw listens, and the admin's edits must still apply. Edits that only stored entity ids would point
at rows that no longer exist after a rebuild.

## Decision

- Entities, keys and credits are a **materialization** of raw listens + applied edits. A raw listen is its
  **submitted** columns, never rewritten, plus its **LB mapping** columns, which a sync may update when ListenBrainz
  re-maps the listen; the listen is then re-resolved through the ingest path (ADR-0006, ADR-0017). A rebuild uses
  the mapping as currently stored.
- `keys.Version` is stored as `settings.key_version`.
- Every change payload records **natural references**: entity kind, scope artist key, key under its version, and the
  raw spellings involved at apply time. Ids are only a cache. The same holds for every other table that points at
  entities, with one `*_ref` JSON column per referenced entity: `entity_ref` for home pins, `a_ref` / `b_ref` for suggestion dismissals, `track_ref` / `from_release_ref` / `to_release_ref` for track
  release rules.
- **Rebuild** (`cassetta rebuild`): re-ingest all raw listens into fresh tables with the current key version, replay
  the applied changesets in order (re-resolving refs through their raw spellings), re-attach pins, dismissals
  and track release rules by their refs (rules are upserted by their key, so a replayed "move track to release"
  and the re-attach can't duplicate one), run the invariant checks, then swap atomically. A ref that no longer
  resolves is reported, not guessed. Rebuild takes the global job lock (ADR-0017), runs `ANALYZE` (ADR-0003) and
  bumps `db_generation` in the database, so a running server's cache is invalidated (ADR-0013).
- A rebuild never creates an entity without listens, so the incremental path must not keep one either: entities
  left with no listen after sync re-resolution or a full-sync swap are cleaned up (ADR-0016, ADR-0017).
- Key test: after any sequence of ingests, syncs (including re-mapped listens) and edits, **incremental state equals
  rebuilt state**, once the queue of names and compilation flags to recount (`stale_entities`) is empty.
- From M3 on, nothing may depend on entity ids surviving a rebuild (URLs use ids but tolerate a 404 after a rebuild;
  bookmarks resolve through refs where it matters).

## Consequences

- Changes carry more data than ids alone.
- A key-rule change is a version bump + rebuild, never an in-place migration of keys.

## Amendment (2026-12-25): cover art

Owner decisions at the start of M12 (ADR-0022). Which cover belongs to an album, a track or an artist is derived from the listens. A
rebuild recomputes it and makes a new key for the cover addresses, so an address from before the rebuild can't show another
entity's cover. Incremental equals rebuilt holds for the cover tables too. The admin's own cover ([#166](https://github.com/tilnp/cassetta/issues/166)) has to survive a
rebuild as well; how is decided with its own plan.

## Amendment (2026-12-25): a restore derives the catalog again

A backup holds the listens, not the catalog (ADR-0019), so a restore is a rebuild from the backup's listens: other entity ids, the same statistics. From M11 on
a backup also holds the applied changesets, and a restore replays them as `cassetta rebuild` does.
