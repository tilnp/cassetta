# 0008. Artist credits

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

Scrobblers put collaborators in different places. Some send one string ("A, B" or "A • B"), some send ListenBrainz
a list (`additional_info.artist_names`), some put guests in the title ("Song (feat. C)"). ListenBrainz's MusicBrainz
mapping (`mbid_mapping.artists`) gives a list when it matched. If the raw string were the artist, every
collaboration would become a separate "artist" and split its tracks from the same song sent by another scrobbler.

## Decision

- A **credit** is the list of artists credited on a listen. A play counts fully (plays and duration) for **every**
  credited artist. Total plays and total time stay real (one listen counts once).
- Split order, first that applies:
  1. an admin **override** for the raw artist string;
  2. the MusicBrainz artist list from LB (`mbid_mapping.artists[].artist_credit_name`, with `artist_mbid`);
  3. the submitter's list (`additional_info.artist_names`);
  4. the raw string split on separators: `", "`, `"•"`, `" feat. "`, `" ft. "`, `" featuring "` (case-insensitive,
     trimmed, empties dropped, duplicates removed), protected by a **never-split** list (e.g. "Tyler, The Creator",
     also inside a longer string). A string that splits to nothing stays one artist.
- Then artists named in the track title's feat. part (ADR-0010) are **appended**, after the artist-field artists,
  without duplicates.
- Credit identity: `(raw artist string, LB list as received, title feats)`; `UNIQUE(raw_name, source, title_feats)`.
  Credits are computed once per distinct identity, never per listen.
- The first artist of the credit is its **primary artist** (`credits.primary_artist_id`).
- `credit_artists(credit_id, position, artist_id, credited_name, mbid)`, `PRIMARY KEY(credit_id, position)`,
  `UNIQUE(credit_id, artist_id)`, `WITHOUT ROWID`, plus an index `(artist_id, credit_id)` for an artist's credits.
- An override is keyed by the **raw string only** (`credit_split_overrides.raw_name`), on purpose: one fix applies to
  that string whatever list a scrobbler or LB sent alongside it.
- Separators, the never-split list and overrides are admin settings; changing them re-splits credits through the
  rebuild path (ADR-0028).

## Consequences

- Top artists aggregates listens per credit first (thousands of rows), then fans out through `credit_artists`
  (ADR-0013).
- Merging two artists that appear in the same credit must delete one `credit_artists` row before repointing
  (ADR-0011).
