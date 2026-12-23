# 0008. Artist credits

- **Status:** Accepted; amended 2026-12-05 after the export scan (see [Amendment](#amendment-2026-12-05)); split
  order changed 2026-12-06 (see [Amendment](#amendment-2026-12-06-the-submitted-name-decides)); LB names only
  suggested (see [Amendment](#amendment-2026-12-06-lb-names-are-suggestions)); feat. parts in artist names 2026-12-20
  (see [Amendment](#amendment-2026-12-20-feat-parts-in-artist-names)), implemented 2026-12-21 (`fix/a5-keys`); white space
  at separators 2026-12-23 (see [Amendment](#amendment-2026-12-23-white-space-at-separators))
- **Date:** 2026-12-04

## Context

Scrobblers put collaborators in different places. Some send one string ("A, B" or "A • B"), some send ListenBrainz
a list (`additional_info.artist_names`), some put guests in the title ("Song (feat. C)"). ListenBrainz's MusicBrainz
mapping (`mbid_mapping.artists`) gives a list when it matched. If the raw string were the artist, every
collaboration would become a separate "artist" and split its tracks from the same song sent by another scrobbler.

## Decision

- A **credit** is the list of artists credited on a listen. A play counts fully (plays and duration) for **every**
  credited artist. Total plays and total time stay real (one listen counts once).
- Split order, first that applies (step 2 was removed on 2026-12-06, see the amendment below):
  1. an admin **override** for the raw artist string;
  2. ~~the MusicBrainz artist list from LB (`mbid_mapping.artists[].artist_credit_name`, with `artist_mbid`)~~;
  3. the submitter's list (`additional_info.artist_names`);
  4. the raw string split on separators: `", "`, `"•"`, `" feat. "`, `" ft. "`, `" featuring "` (case-insensitive,
     trimmed, empties dropped, duplicates removed), protected by a **never-split** list (e.g. "Tyler, The Creator",
     also inside a longer string). A string that splits to nothing stays one artist.
- Then artists named in the track title's feat. part (ADR-0010) are **appended**, after the artist-field artists,
  without duplicates.
- Both artist lists are stored as received when both exist, in two columns because they change differently
  (ADR-0006): `artist_names`, the submitter's list (`additional_info.artist_names`, a submitted column, never
  rewritten), and `mb_artists`, the MusicBrainz list (`mbid_mapping.artists`, an LB mapping column a sync may
  update). `credits` has the same two columns. The split order above decides which list is used; the other is kept
  so a later change to the mapping or to the rules can re-split without the original listen.
- JSON that is part of a UNIQUE key (`artist_names`, `mb_artists`, `title_feats`) is serialized **canonically** by
  one function in `domain/credits`: compact, fixed key order, list order as received, `''` when absent. Two equal
  lists can then never make two credits.
- Credit identity: `(raw artist string, artist_names, mb_artists, title feats)`;
  `UNIQUE(raw_name, artist_names, mb_artists, title_feats)`. Credits are computed once per distinct identity, never
  per listen. A sync that sees LB's MusicBrainz list change re-resolves the listen to the credit of the new identity
  (ADR-0017).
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

## Amendment (2026-12-05)

The M2 export scan of a real ListenBrainz export (50,000 listens, a demo count: ADR-0006, March 2023 to December 2026, 47 archive entries):

- Sources: the MusicBrainz list on 64.9 % of listens (more than one artist on 29.3 %); the submitter's
  `artist_names` on 22.4 % (more than one on 9.1 %). The raw `artist_name` contains `", "` on 47.2 % and `"•"` on
  1.7 %; `" & "` on 1.6 % (not a separator: "Simon & Garfunkel"); `" feat. "` almost never (0.002 %).
- Every `mbid_mapping.artists` entry has exactly `artist_credit_name`, `artist_mbid` and `join_phrase`. The
  canonical `mb_artists` JSON is an array of objects with these three keys in this order (other keys dropped);
  `artist_names` and `title_feats` are arrays of strings; empty or absent lists are `''`; no HTML escaping.
- An override matches the raw string exactly. Separator splitting dedupes by the identity fold (ADR-0010) and keeps
  the first spelling. A never-split entry matches case-insensitively and only as whole separator-delimited parts
  (it is not found inside a longer name).
- Title feat. parts (ADR-0010) are split into names on the separators plus `" & "` ("feat. A & B" credits two
  artists), with the never-split list applied.

## Amendment (2026-12-06): the submitted name decides

Section 4 of the M2 key report compared, per listen, the first artist of LB's MusicBrainz list with the first artist
of the submitted name: they differed on 897 of 32,450 listens with a mapping (2.76 %). The top cases were wrong
mappings ("Cloud, Viertel 105" → Heino, "Avicii, Sandro Cavazza" → Kygo first, "MARA, VELA" → Curses!), spelling
variants ("G\u2010Eazy") and a different order ("The Walkers, Alan Walker" → Alan Walker first). Correcting wrong
matches is what this app is for, so the owner decided on 2026-12-06 (before any credit was derived):

- **The primary artist and the credit order come from the submitted name.** Split order: an override, else the
  submitter's `artist_names`, else the submitted `artist_name` split by the separators and the never-split list.
  LB's MusicBrainz list is no longer an artist source.
- LB's MusicBrainz list is used only to:
  1. **attach MBIDs**: every credited artist (artist field and title feats) and the album artist takes the first
     non-empty `artist_mbid` of an LB entry with the same identity fold. An LB name that matches no submitted
     artist adds nothing.
  2. ~~**keep a split whole**~~ (removed the same day, see the next amendment).
  3. **record a disagreement**: each credit stores how LB's list compares with its artists (title feats included),
     by identity fold: `none` (no list), `agrees` (same artists, same order), `reordered` (LB names only credited
     artists, in another order or fewer), `disagrees` (LB names an artist the credit lacks). It decides nothing;
     it feeds future merge suggestions (`credits.mb_match`, docs/schema.md).
- The credit identity is unchanged: `mb_artists` stays part of it, because the MBIDs (and what else is derived from
  LB's list) come from it, and a sync that changes it re-resolves the listen (ADR-0017).
- ~~Consequence: a submitter list that holds one combined name is one artist~~ (its entries are split since the
  last amendment of 2026-12-06).

## Amendment (2026-12-06): LB names are suggestions

Keeping an LB name whole automatically (rule 2 above) also kept strings whole where LB's list carries several
artists as one name ("Klangkarussell, GIVVEN", "zaichkou888, VØJ, IVOXYGEN, HXPETRAIN"). The owner decided on
2026-12-06:

- **Splitting uses only the submitted names, the separators and the never-split list** (an admin setting). LB's
  MusicBrainz list never changes a split.
- When an LB name of 2 to 8 parts appears whole (as separator-delimited parts, by identity fold) in a string being
  split (the artist field, the release artist, a title feat. part) and the never-split list doesn't hold it yet, it
  is recorded as a **never-split suggestion** (`Resolved.NeverSplitSuggestions`, LB's spelling) for the suggestions
  UI of iteration 3, where the admin can add it to the never-split list. Suggestions derive from the stored listen
  columns, so they can be recomputed at any time.
- The never-split list of a fresh installation is seeded with "Tyler, The Creator", "Earth, Wind & Fire" and
  "Crosby, Stills, Nash & Young"; the admin adds more.
- "Dream, Ivory" (a real duo) therefore splits by default until the admin accepts the suggestion.
- **Each entry of the submitter's `artist_names` is split** by the same separator rules (never-split list
  respected), and the names are deduped by fold across the list: some submitters send a combined entry
  (`["CARSTN feat. H. Kenneth"]` → CARSTN, H. Kenneth). `" & "` is not a separator, so `["01099, Zachi &
  Trettmann"]` → 01099, Zachi & Trettmann. An entry being split is scanned for never-split suggestions like the
  artist field.

## Amendment (2026-12-20): feat. parts in artist names

Owner decision on the iteration 1 review (area A11, open question 43). "Alpha (feat. Hush)" as an artist name matched
no separator, so it stayed one artist, and hiding Hush still showed a guest the name.

- **A feat. part in an artist name is split off** by the parser that reads titles (ADR-0010, amendment of the same
  day): "Alpha (feat. Hush)" is credited as Alpha and Hush, two separate artists, Alpha the primary one.
- **Credits change, for everyone**, not only what a guest sees: each artist has its own plays and can be hidden.
- **Pre-v0.1.0 exception:** key version 1 stays and stored credits aren't recomputed (ADR-0010).
- **Implemented 2026-12-21** in `fix/a5-keys`. `credits.Split` takes the feat. parts off first (`keys.NameFeats`, the
  title parser; a leading unbracketed part isn't one, as in a key). Then come the rest's artists, by the separators and
  the never-split list, then the parts' names, split like a title's feat. part (the separators and " & "), deduped by
  fold: "Alpha (feat. Hush), Beta" is Alpha, Beta, Hush. This holds for the raw artist string, each entry of the
  submitter's list and the release artist (the album artist of "Alpha (feat. Hush)" is Alpha). An override still
  replaces splitting. A name with nothing left once its parts are off stays one artist. From the PR's review: in a
  name an unbracketed part runs to the end of its group or of the name, as the " feat. " separator did ("Alpha ft.
  Hush (Live)" is Alpha and "Hush (Live)", not "Alpha (Live)" and Hush); and a separator at the edge of a part's
  name, or ending what is left, still separates ("Alpha feat. Hush, " is Alpha and Hush, not "Hush,").

## Amendment (2026-12-23): white space at separators

Scrobblers copy names from pages that use other white space than the ASCII space, and the identity fold doesn't tell them apart.
Separators don't either now:

- A space in a separator matches any one white space character (a no-break, thin or ideographic space, a tab).
- Invisible format characters (Unicode category Cf) inside a separator are skipped: a comma, a zero-width space and a space
  separate as a comma and a space do. Those in a separator itself don't count either.
- **An invisible character alone separates nothing** (owner decision): "Alpha,Beta" with a zero-width space after the comma is
  one artist, as it is without it.

The never-split list already compares by identity fold, so "Tyler, The Creator" stays one artist with any of these spaces. The
key version stays 1 and nothing is recomputed: before v0.1.0 there is no database to keep (ADR-0010).
