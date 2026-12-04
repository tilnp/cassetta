# 0009. Track and release identity

- **Status:** Accepted (export field coverage pending the M0 export scan)
- **Date:** 2026-12-04

## Context

The same song is released several times (single, album, deluxe edition, compilation). For listening statistics the
song matters more than the pressing, but which album a listen came from is still worth keeping. Compilations credit
a different artist on every track; grouping a compilation by track artist splits it into one album per artist.

## Decision

- A **track** is a song across releases: keyed by its **primary artist** + track title key (ADR-0010). Each listen
  still records its **release**.
- A **release** is keyed by its **album artist** + release title key. The album artist is, in order:
  1. the submitted `additional_info.release_artist_name` / `release_artist_names`, stored raw on the listen as
     `release_artist_name`;
  2. later, optionally, the MusicBrainz release-group artist (needs MusicBrainz lookups; turning it on is a key
     change and goes through the rebuild path, ADR-0028);
  3. the track's primary artist.
- "Various Artists" (MusicBrainz id `89ad4ac3-39f7-470e-963a-56509c546377`, or that name) is an ordinary artist; its
  releases get `is_compilation = 1`.
- Admin operation "set album artist" is a replayable edit (ADR-0011, ADR-0028).
- Merge suggestion: the same release-group MBID under three or more primary artists is "probably a compilation".

## Consequences

- Top tracks merges a song's single and album versions; top albums keeps releases apart unless edited.
- **Pending:** how often scrobbles carry `release_artist_name(s)` decides how much step 3 is used. The M0 export scan
  measures it once an export is supplied; the result is added here as an amendment.
