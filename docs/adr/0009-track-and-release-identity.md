# 0009. Track and release identity

- **Status:** Accepted; amended 2026-12-05 after the export scan (see [Amendment](#amendment-2026-12-05)); known
  limitation recorded 2026-12-06, its repair moved out of M11a 2026-12-28 (see [Consequences](#consequences)); amended 2026-12-23 (see
  [Amendment](#amendment-2026-12-23-a-blank-release-artist))
- **Date:** 2026-12-04

## Context

The same song is released several times (single, album, deluxe edition, compilation). For listening statistics the
song matters more than the pressing, but which album a listen came from is still worth keeping. Compilations credit
a different artist on every track; grouping a compilation by track artist splits it into one album per artist.

## Decision

- A **track** is a song across releases: keyed by its **primary artist** + track title key (ADR-0010). Each listen
  still records its **release**.
- A **release** is keyed by its **album artist** + release title key. The release title key is derived from the
  **submitted `release_name`** (edition labels stripped, ADR-0010), never from MusicBrainz data: LB's
  MusicBrainz mapping can be wrong, and correcting wrong matches is what this app is for. A listen without a
  submitted release name has no release (`release_id` NULL).
- `release_group_mbid` (sent by some submitters in `additional_info`; LB's mapping has no release-group fields) and
  the mapping's `release_mbid` are attributes and merge-suggestion signals only (ADR-0007). There is no
  release-group name to use: no source carries one.
- The album artist is, in order:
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
- **Known limitation: different songs with one primary artist and one title are one track.** The key holds only
  the primary artist and the title key, so co-artists and MBIDs never split a track (ADR-0007). In the M2 key
  report (2026-12-06) David Guetta's "Together" with Hypaton and Bonnie Tyler (30 plays) and his "Together" with
  MORTEN (1 play), two songs, are one track. The owner accepted this on 2026-12-06. No edit repairs it: both songs have
  the same spelling and differ only in their co-artists, so an edit for it needs the credit as well. It isn't part of M11a
  (owner, 2026-12-28), and has an issue of its own: [#167](https://github.com/tilnp/cassetta/issues/167).

## Amendment (2026-12-05)

The M2 export scan of a real ListenBrainz export (50,000 listens, a demo count: ADR-0006, March 2023 to December 2026, 47 archive entries):

- No listen lacks a `release_name` (0 %, the limit to stop and ask was 10 %), so `release_id` NULL stays rare.
- `release_artist_name` is sent on 96.6 % of listens, so the primary-artist fallback (step 3) runs for 3.4 %;
  `release_artist_names` on 19.1 %, and wherever both are sent the name is the list joined with `", "`. "Various
  Artists" is the release artist on 6.5 %.
- **Album artist of a multi-artist string** (owner decision, 2026-12-05): 34.3 % of listens send a
  `release_artist_name` naming several artists ("A, B"). Taken whole it would create composite artists, so the album
  artist is the **first artist** of `release_artist_name` split by the credit rules (override, separators,
  never-split; ADR-0008). Only the stored column is used, so a rebuild resolves the same way (ADR-0028); ingest
  stores `release_artist_names` joined with `", "` when only the list is sent. The raw string stays on the listen.
- "Various Artists" is recognised by the folded name of the album artist, or by its MBID. No source sends a
  release-artist MBID, so the album artist takes the MBID of the credited artist with the same key (the same artist
  entity), which covers the primary-artist fallback.

## Amendment (2026-12-23): a blank release artist

A `release_artist_name` that is blank (only spaces and invisible characters, an empty identity fold) counts as missing: the
names of `release_artist_names` that aren't blank take its place. If there is none, the submitted value is stored as it was
sent, and the album artist is the primary artist. No rebuild: listens imported before keep their value (no database has to be
kept before v0.1.0).
