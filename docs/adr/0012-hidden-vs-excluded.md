# 0012. Hidden vs excluded

- **Status:** Accepted; amended 2026-12-07 (see [Amendment](#amendment-2026-12-07-display-names))
- **Date:** 2026-12-04

## Context

Some entities shouldn't appear in charts (an embarrassing guilty pleasure, a podcast) and some listens shouldn't
count at all (white-noise tracks, a sleep playlist, test scrobbles).

## Decision

- `visibility` on artists, releases and tracks: `0` shown, `1` hidden, `2` excluded.
  - **Hidden:** not in top lists or guest search; its listens still count in play totals, heatmap and time. For
    guests, **distinct counts** (artists, releases, tracks) leave hidden entities out, so a count never reveals that
    a hidden item exists; the admin's distinct counts include them.
  - **Excluded:** its listens don't count anywhere, including listens of it that arrive later.
- Listens carry `excluded INTEGER NOT NULL`: bit 1 = excluded by hand (a single listen), bit 2 = excluded through an
  excluded entity. Stats filter `excluded = 0`.
- Bit 2 has exactly two writers, ingest (new listens of excluded entities) and Apply, both through one function
  `RecomputeExcluded(listenIDs)`. `cassetta check` and a property test assert after every ingest and Apply that
  bit 2 matches entity visibility.

## Consequences

- Stats never join entity tables just to filter excluded listens.
- Changing visibility is an edit (staged, ADR-0011) because it rewrites listen rows.

## Amendment (2026-12-07): display names

"Counts nowhere" is about statistics. **Excluded listens still count towards display names** (owner decision, open
question 19): an entity's display name is the spelling its listens submitted most often (M3: most plays, then the
spelling heard first, then byte order; never for a locked name), and every listen of it votes, excluded or not. A
name is the submitted spelling, not a statistic, and an excluded entity still needs a name in the admin's views.
Excluding or un-excluding listens therefore never renames anything.
