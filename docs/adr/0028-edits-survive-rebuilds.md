# 0028. The catalog is derived from the listens

- **Status:** Accepted; amended 2026-12-25 (cover art; a restore derives the catalog again) and 2026-12-29 (see
  [Amendment](#amendment-2026-12-29-edits-and-the-rebuild-command-are-parked)). Until then its title was "Edits survive rebuilds"
- **Date:** 2026-12-04

## Context

Key rules (ADR-0010) and credit splitting (ADR-0008) will improve over time. When they change, the catalog must be
derived again from the raw listens.

## Decision

- Entities, keys and credits are a **materialization** of the raw listens. A raw listen is its
  **submitted** columns, never rewritten, plus its **LB mapping** columns, which a sync may update when ListenBrainz
  re-maps the listen; the listen is then re-resolved through the ingest path (ADR-0006, ADR-0017). Deriving again uses
  the mapping as currently stored.
- `keys.Version` is stored as `settings.key_version`. Ingest refuses a catalog of another key version, so an import or a sync
  can't mix two sets of rules.
- **A restore derives the catalog again** (2026-12-25): a backup holds the listens, not the catalog (ADR-0019). So a restore
  stores them through the one ingest path, with the rules and the key version of the Cassetta that restores: other entity ids, the
  same statistics when the rules are the same. It is the only way to derive a whole catalog again. How a change of the key rules
  can ship with it is in ADR-0010 (amendment of 2026-12-29).
- Deriving never creates an entity without listens, so the incremental path must not keep one either: entities
  left with no listen after sync re-resolution or a full-sync swap are cleaned up (ADR-0016, ADR-0017).
- Key test: after any sequence of ingests and syncs (including re-mapped listens), **incremental state equals
  the state derived from scratch**, once the queue of names and compilation flags to recount (`stale_entities`) is empty.
- **Covers** (2026-12-25, ADR-0022): which cover belongs to an album, a track or an artist is derived from the listens too, and the
  equality holds for the cover tables. Deriving everything again makes a new key for the cover addresses, so an address from
  before can't show another entity's cover.
- Nothing may depend on entity ids surviving (URLs use ids but tolerate a 404 afterwards).

## Consequences

- A key-rule change is a version bump and a catalog derived again, never an in-place migration of keys.
- "Rebuild" in the code's comments means deriving the catalog again from the listens.

## Amendment (2026-12-29): edits and the rebuild command are parked

This record also said how the admin's edits would survive: stored with natural references instead of ids, and replayed by a command
`cassetta rebuild`. Editing is parked (ADR-0011), and the command was never built, so both are left out here. The text as it was is in the tag
[v0.5.0](https://github.com/tilnp/cassetta/blob/v0.5.0/docs/adr/0028-edits-survive-rebuilds.md).
