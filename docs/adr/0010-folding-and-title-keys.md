# 0010. Folding and title keys (key version 1)

- **Status:** Accepted; amended 2026-12-05 after the export scan (see [Amendment](#amendment-2026-12-05)) and
  2026-12-06 after the key report (see [Amendment](#amendment-2026-12-06)), 2026-12-08 (see
  [Amendment](#amendment-2026-12-08-long-runs-of-combining-marks)) and twice on 2026-12-20 (see
  [Amendment](#amendment-2026-12-20-dashes-after-leading-feat-parts-a-pre-v010-exception) and
  [Amendment](#amendment-2026-12-20-every-feat-fix-in-the-shared-parser)), both implemented 2026-12-21 (`fix/a5-keys`),
  2026-12-22 (see [Amendment](#amendment-2026-12-22-known-limits-of-the-feat-parser)), 2026-12-24 (see
  [Amendment](#amendment-2026-12-24-the-separator-before-a-feat-part)) and 2026-12-29 (see
  [Amendment](#amendment-2026-12-29-how-a-key-change-reaches-a-database))
- **Date:** 2026-12-04

## Context

Identity keys decide which spellings are one entity (ADR-0007). Two code paths deriving "the same" key differently
is a classic source of bugs, and so is changing key rules without migrating what was derived from them. Titles carry
noise that doesn't change the song: remaster tags, featured-artist parts, edition labels.

## Decision

- All keys come from one package, `domain/keys`, and carry a version: `keys.Version = 1`, stored as
  `settings.key_version`.
- **Identity fold:** `lower(NFC(trim(s)))`, internal whitespace collapsed. Diacritics are kept ("Björk" ≠ "Bjork").
- **Track title key** additionally strips:
  - remaster tags: "- Remastered 2011", "(2011 Remaster)", "[Remastered]", and similar;
  - feat. parts: "(feat. X)", "[ft. X]", "(featuring X)", trailing " feat. X". Never "with".
  Live, acoustic, remix, edit, version and demo tags **stay**: they are different performances or mixes.
- **Release title key** strips bracketed or dashed edition labels: Deluxe, Super Deluxe, Expanded, Remastered or
  Remaster (+ year), Anniversary, Special, Collector's, Bonus Track Version.
- If stripping leaves nothing, the unstripped fold is used ("Remastered" as a whole title stays).
- The displayed name is the most-played raw spelling. It is recounted at the end of the job that
  stored or removed listens, not per batch, so it can be out of date while a job runs (amended 2026-12-22, ADR-0018).
- Artists parsed from a stripped feat. part are credited (ADR-0008).
- A **golden table** of examples (including non-English titles, nested brackets, whole-title tags) pins version 1.
- **SearchFold** is separate: identity fold + diacritics removed, only for search (ADR-0027, parked).
- Any change to key output bumps `keys.Version`, and the catalog is derived again (ADR-0028; how, in the
  [amendment of 2026-12-29](#amendment-2026-12-29-how-a-key-change-reaches-a-database)).

## Consequences

- "Song - Remastered 2011" and "Song" are one track; "Song (Live)" is another.
- A lint test forbids case changes (`ToLower`, `ToUpper`, `ToTitle`… of `strings`, `bytes`, `unicode`) and the
  `x/text` `norm`, `cases`, `runes`, `transform`, `secure/precis` and `width` packages outside `domain/keys` and `domain/search`.
  One exception (2026-12-07): `domain/password` may import `norm`, to put a password in NFC before hashing it
  (ADR-0015); that derives no key.

## Amendment (2026-12-05)

The M2 export scan of a real ListenBrainz export (50,000 listens, a demo count: ADR-0006, March 2023 to December 2026, 47 archive entries) counted the title tags (shares of all listens). Four spellings the rules above missed
were each above 0.1 %, so the owner was asked before the key slices and decided on 2026-12-05. No key had been
derived yet, so the rules below are still **key version 1**:

- **Release title key** also strips Complete and Ultimate ("(Complete Edition)" 0.15 %); allows a leading "The", a
  year, an ordinal or "N Year" before a label ("(The Deluxe Edition)", "(2026 Deluxe Edition)", "(10th Anniversary
  Edition)"); strips any trailing group whose last word is "Edition" ("- The Paradise Edition" 0.11 %, "(Belgian
  Edition)"); and strips the store type suffix "EP" or "Single" ("- EP" 0.19 %). "… Version" groups stay unless
  made of label words ("(Deluxe Version)" goes, "(Afro House Version)" and "(International Deluxe Version)" stay).
  Trailing groups are stripped repeatedly ("(Deluxe Edition) [Remastered]").
- **Track title key** also strips a "Bonus" or "Bonus Track" group ("- Bonus Track", "(Bonus)": 0.19 %), the same
  recording, not a new performance. A remaster group is stripped only when it holds nothing but remaster words
  (Remaster(ed), Digital(ly), a year, Version), so "(Re-Recorded / Remastered)" stays (a re-recording is another
  performance).
- Feat. parts: bracketed "(feat. X)", "[ft. X]", "(featuring X)" anywhere in the title (6.5 % of listens carry one),
  and an unbracketed " feat. X" running to the end, the next " - " or bracket. "with" stays ("(with X)": 0.72 %);
  an unbracketed "ft" without a dot (0.008 %) is not recognised.
- Recorded only: live/remix/edit/version tags on 1.6 % (they stay); remaster tags on 0.03 % of track titles; v1
  edition labels on 2.2 % of release names; "(feat. X)" in 3.4 % of release names (singles; the release key strips
  edition labels only, so it stays).
- Tags are matched case-insensitively on the NFC, trimmed, whitespace-collapsed title; only the remainder is
  lower-cased, so parsed feat. names keep their spelling for credits.
- The identity fold also maps final sigma (ς) to σ, as Unicode case folding does, so all-caps and mixed-case Greek
  spellings are one key (found in the M2 re-review).

## Amendment (2026-12-06)

Before merging M2 the owner read a local report of what the version 1 keys merge in the real export (track keys with
several spellings, release titles changed by each stripping rule, "- EP"/"- Single" releases sharing a key with the
plain title). Key version 1 was still not released (nothing derived), so the owner decided on 2026-12-06 to change it
without a version bump and regenerate the golden table:

- The **identity fold** drops invisible format characters (Unicode category Cf: zero-width space, non-joiner and
  joiner, word joiner, byte order mark, soft hyphen, bidi marks) before everything else. The export has titles
  whose submitter put word joiners in front ("\u2060\u2060Butterflies"), which otherwise key apart from the plain
  title. Every key (artist, track, release) and SearchFold inherit it. Inputs with such characters appear in tests
  and the golden table only as escapes.
- The **identity fold** maps the hyphen and dash variants U+2010–U+2015 (hyphen, non-breaking hyphen, figure, en
  and em dash, horizontal bar), U+2212 (minus), U+FE58, U+FE63 and U+FF0D to "-" (second decision of 2026-12-06):
  LB's MusicBrainz mapping spells "G\u2010Eazy" and "Anne\u2010Marie" with U+2010 where scrobblers send "-". A
  spaced en or em dash in a title becomes " - ", still a dashed tail. Golden tables store these characters as
  escapes.
- The **identity fold** maps apostrophe variants (U+2019, U+2018, U+02BC, U+2032 and the grave accent "`") to "'"
  and double-quote variants (U+201C, U+201D, U+201E, U+2033) to '"' (third decision of 2026-12-06): a scrobbler's
  "Rag\u2019n\u2019Bone Man" and "Rag'n'Bone Man" were two artists. Golden tables store them as escapes.
- Order inside the fold: format characters are dropped, then NFC, then the dash, apostrophe and quote mapping (NFC
  turns U+1FEF into the grave accent, so mapping first left the fold not idempotent), then lower case.
- The **track title key** also strips the release edition labels: a label group ("(Deluxe Version)", "(Super
  Deluxe Edition)", "(10th Anniversary Edition)") or any group ending in "Edition" ("- The Paradise Edition"),
  repeatedly from the end like the remaster and bonus tags. A song taken from a deluxe edition is the same
  recording ("Black Friday (pretty like the sun) (deluxe version)" and the plain title were two tracks). The store
  type "EP"/"Single" is not stripped from track titles ("(Single Version)" and "(EP)" stay).
- The **track title key** writes every trailing group in the round-bracket form after stripping: "Title - X",
  "Title (X)" and "Title [X]" are one key, "title (x)" ("Waves - Robin Schulz Radio Edit" and "Waves (Robin Schulz
  radio edit)" were two tracks). Groups are taken from the end like the tags (a dashed tail needs a spaced dash and
  balanced brackets) and trimmed; brackets inside a group stay. A whole-title tag that falls back is written the
  same way ("[Remastered]" → "(remastered)"). The release key keeps its form: only the edition labels change it.

## Amendment (2026-12-08): long runs of combining marks

Owner decision (M4, open question 23). This is still **key version 1**: nothing has been released and no data is
deployed, so the golden table is re-pinned and the version is not bumped.

x/text's NFC follows UAX #15's Stream-Safe Text Format. After 30 non-starters (combining marks) in a row it inserts
U+034F COMBINING GRAPHEME JOINER, and canonical reordering never crosses it. So two canonically equivalent spellings
with a longer run normalized, and keyed, apart: the same marks in another order, or a precomposed letter at the start
of the run.

- **Approach:** the fold's two NFC steps (in `clean` and `lower`) go through `nfc`.
  - It takes x/text's NFC, unless the result holds more U+034F than the input; canonical NFC never adds one.
  - In that case it normalizes the input's canonical decomposition instead: every character decomposed on its own,
    then each run of non-starters stably sorted by canonical combining class.
  - Every canonically equivalent spelling has the same canonical decomposition, so they all get one key.
- **The key keeps the inserted U+034F.** The result is deterministic, and only names with such a run are affected
  (in practice none, short of "zalgo" text). Every other input keys exactly as before; the common path only adds a
  check for U+034F.
- **Tests:**
  - `TestFoldLongMarkRuns`: equivalent pairs through `Fold`, `Track` and `Release`, and a non-equivalent order that
    stays apart.
  - `TestFoldKeysEquivalentMarkOrdersAlike`: seeded random runs of up to 80 marks.
  - Two escaped golden rows.
- **Passwords** handle the same case the other way: ADR-0015 refuses such a password.

## Amendment (2026-12-20): dashes after leading feat. parts, a pre-v0.1.0 exception

Owner decision on the iteration 1 review (area A5, open question 42). Implemented 2026-12-21 (`fix/a5-keys`).

- **The rule:** when a title starts with feat. parts, the dash after **each** of them goes with it, not only the one
  after the first. `(feat. X) - (feat. Y) - Song` has the key of `Song`; it had the key `- song`. A dash that is the
  title's own stays.
- **What changes:** the track title key of titles that start with two or more feat. parts, each followed by a dash, and
  the title a guest sees for them. Artist and release keys, and the feat. names credited, don't change.
- **Pre-v0.1.0 exception:** this stays **key version 1**. The key output changes without a version bump and without
  the catalog derived again, because nothing is deployed and no database needs keeping (as for question 23, 2026-12-08). The
  golden table is re-pinned in the same change.
- **No recompute on upgrade:** keys are stored in `track_keys`, and `listens.track_id` points at the track a key chose.
  A database made before the fix keeps such a title's old track, apart from the plain title's, until it is created
  anew with a fresh import.
- **From v0.1.0 on** this ADR and ADR-0028 apply as written: any change to key output bumps `keys.Version`. How it then
  reaches an existing database is in the [amendment of 2026-12-29](#amendment-2026-12-29-how-a-key-change-reaches-a-database).

## Amendment (2026-12-20): every feat. fix in the shared parser

Owner decision on the iteration 1 review (areas A5 and A11). It extends the pre-v0.1.0 exception above from the dash
titles to every feat.-parsing fix in `fix/a5-keys`. Implemented 2026-12-21 (`fix/a5-keys`).

- **One parser.** The feat. forms the parser misses today, which show a guest a hidden artist's name, are fixed in the
  parser that keys, credits and display share, not in a filter for guests only. A form it recognises is stripped from
  the track title key, credited (ADR-0008) and removed from a guest's titles (ADR-0012) alike.
- **The forms** are those of the A5 finding ([the iteration 1 review](https://github.com/tilnp/cassetta/blob/v0.5.0/docs/history/iteration-1-review.md)): fullwidth brackets, a space after the
  opening bracket, an unclosed bracket, a nested or later part, no space after "feat.", a part right after a removed
  one, and a bracketed name.
- **Artist names** go through the same parser: "Alpha (feat. Hush)" is credited as Alpha and Hush (ADR-0008,
  amendment of the same day).
- **What changes:** the track title keys, credits and guest titles of such spellings. This replaces the previous
  amendment's "the feat. names credited don't change", which holds for the dash fix alone.
- **Still key version 1**, on the same terms: no version bump, no recompute of stored keys or credits, the golden
  table re-pinned in the same change. From v0.1.0 on any change to key output bumps `keys.Version`.
- **The grammar, as implemented** (decided in `fix/a5-keys`' plan check, [the fix phase](https://github.com/tilnp/cassetta/blob/v0.5.0/docs/history/iteration-1-fixes.md)):
  - Brackets are round and square, ASCII and fullwidth (`（）［］`), and the CJK lenticular and tortoise-shell ones
    (`【】`, `〔〕`; owner decision 2026-12-22), all nesting together: a closing bracket closes the innermost open one
    of any kind. The corner brackets `「」` and `『』` are quotation marks, not brackets. The wide ones are brackets to
    the feat. parser only, not to tag groups.
  - A bracketed part is a group at any depth whose content, trimmed, starts with "feat.", "feat", "ft." or
    "featuring"; only "feat." may run into the name (`feat.X`), so "Ft.Worth" stays a word. A group never closed runs
    to the end of the title.
  - An unbracketed part (" feat.", " ft. ", " featuring ") may follow a space or a closing bracket, at any depth, and
    runs to the next bracket, opening or closing, or dashed tail: `(Remix feat. X)` keeps `(Remix)`. "feat" without
    a dot never splits, bracketed only (question 44). A feat. word that starts a part's name is a part of its own:
    "Song feat. feat. X" names X, and so does "Song feat.feat.X" ("feat." runs into the next word too). In an artist
    name (ADR-0008) the part runs on to the end of its group or of the name instead, as the " feat. " separator
    does: a name has no tails. So does one inside a bracketed part, or inside a group a part takes as its name
    (next item), which hold names too: "Song (feat. A ft. B (Live))" and "Song feat. (A ft. B (Live))" name A and
    "B (Live)".
  - A part whose name is a bracket group (`feat. (X)`) takes it, and the name loses its brackets. The unbracketed
    parts it follows, which stopped at that bracket, end with it: "Song feat. A feat. (X)" names A and X.
  - Parts nest: a part inside another is removed with it and named apart ("(feat. A (feat. B))" names A and B).
  - A removed part and the spaces around it vanish after an opening bracket, before a closing one and at either end;
    elsewhere they become one space.
  - The work stays linear in the title (`TestHugeTitlesAreLinear`) and the parser's memory a small multiple of it
    (`TestCutFeatsBoundedMemory`, ADR-0018); for that a title or name over 64 KiB, no real one, keeps its submitted
    spelling only without parts: with them it is shown cleaned, parsed once. `FuzzFeats` checks that no input
    panics. From the PR's review: the sentences on a repeated feat. word, an artist name, a part inside a bracketed
    one and the parts a bracketed name follows, and the memory bound.

## Amendment (2026-12-22): known limits of the feat. parser

Owner decision on `fix/a5-keys`' review ([the fix phase](https://github.com/tilnp/cassetta/blob/v0.5.0/docs/history/iteration-1-fixes.md), "Accepted limits").

- **Guaranteed:** the well-formed feat. forms the grammar above describes. A part in one is stripped from the key,
  credited (ADR-0008) and removed from a guest's titles (ADR-0012), so hiding its artist hides it from guests.
- **Best effort:** for a malformed or contrived title or artist name, hiding an artist is best effort. The parser
  reads such a spelling by the grammar, which may credit a name with brackets or another word on it, or leave a name
  in the title a guest sees. Known cases, each reported in the review and not fixed:
  - "Song feat. (Other) & Hidden": a part that names nobody before a group takes only the group, so Other is
    credited and a guest sees "Song & Hidden".
  - "Alpha•feat. Hidden": "•" isn't a space before the word, so no part starts; the separators split it into
    "Alpha" and an artist "feat. Hidden".
  - "(feat. Hidden (feat. Other) Remix)": a bracketed part with text after another part inside it credits "Hidden
    Remix".
  - "(feat. (X) & Y)": a name with a bracketed artist inside a part credits "(X)"; so do "feat. ((X))" and, in an
    artist name, "Alpha feat. (Hidden), Beta" ("(Hidden)"). Only a name that is one whole group loses its brackets.
  - "- (feat. Hidden), (feat. Other)": a text that is only a dash and feat. parts, also with commas or slashes between
    them, has nothing left without its parts, so it is kept whole and credits nobody from them. As an artist name it is one
    artist under that name, which a guest still sees when Hidden is hidden; a guest sees such a title as "Untitled track".
    Added 2026-12-24, from the review of the amendment below. A guest can't cause it: the listen has to be in the
    owner's own data.
- **Why accepted:** these spellings aren't how titles or credit names are written, each fix would add a grammar rule
  for one contrived form, and the admin can still hide the artist the credit names, or rename the track.
- **Changing it:** a new form found in real listens that leaks a hidden artist is a bug in the guaranteed set, fixed
  in the parser as the forms of the 2026-12-20 amendment were.

## Amendment (2026-12-24): the separator before a feat. part

Two owner decisions of that day, before v0.1.0 ([#106](https://github.com/tilnp/cassetta/issues/106)): first inside
brackets, then outside them too.

- **The rule:** a comma or a spaced slash directly before a removed feat. part goes with it, when the title or the bracket
  ends there or only the title's tails follow (bracket groups and a dashed tail). A spaced dash also goes at the end of a
  bracket; elsewhere the rules for dashes stay as they were.
  - "Song, feat. X" and "Song / feat. X" have the key of "Song"; they had `song,` and `song /`.
  - "Song, feat. X (Live)" has the key of "Song (Live)".
  - "Song (Remix - feat. X)", "Song (Remix, feat. X)" and "Song (Remix / feat. X)" have the key of "Song (Remix)"; they had
    `song (remix -)`, `song (remix,)` and `song (remix /)`.
  - Each of several parts takes its own: "Song, (feat. X), (feat. Y)" has the key of "Song".
- **The title's own punctuation stays:** only the one separator next to a part goes. "Hello, Goodbye, feat. X" is
  "Hello, Goodbye". "Hello, (feat. X) Goodbye" and "Hello, (feat. X) (Goodbye) Friend" keep the comma, since text follows.
  A dash or slash attached to a word stays ("Song/ feat. X"), and so does a comma or slash with nothing before it
  in the title or its bracket ("/ feat. X" is the title "/"). A part never takes two: "Song -, feat. X" is "Song -".
- **An artist name has no tails,** so there a comma or slash goes only at the end of the name or of its bracket: in
  "Alpha, (feat. Hush) [Beta]" it separates two artists (ADR-0008).
- **What changes:** the track title key of such titles, the title a guest sees for them, and an artist name written so,
  since all three share the parser. The artists credited from the part don't change, except in a text that has nothing
  else left (the last known limit above).
- **Still key version 1**, under the pre-v0.1.0 exception of 2026-12-20: no version bump, no recompute of stored keys;
  rows were added to the golden table and none changed.

## Amendment (2026-12-29): how a key change reaches a database

Checked in the code. It replaces the sentence that no key change can ship before a command `cassetta rebuild` exists: a restore does
what is needed (ADR-0028).

- **What an upgrade alone does:** nothing to the catalog. `serve` starts on a database of another key version and shows its statistics
  under the old keys. Imports and syncs are refused (`ingest.ErrKeyVersion`), so new listens don't arrive until the catalog is
  derived again.
- **What brings it over:** a backup, restored with the new version. The backup can be made before the upgrade or after it, because it holds
  only listens, settings, accounts and sync runs, and writing it doesn't look at the key version. The restored database gets every
  key from the new rules and the new `key_version`, and accepts listens again.
- **What it costs the admin:** it is a step by hand, with the time and the free disk space a restore needs (ADR-0019), and entity ids and
  cover addresses change.
- **What shipping one therefore needs:** a release that says so in the CHANGELOG and the upgrade guide, and an app that tells the admin
  why syncs stop. Neither exists yet, because no key change has been made since v0.1.0. The change that needs them brings them.
- **Credit rules have no version** (ADR-0008). A change in how names are split applies to new listens at once and to stored ones only
  after a restore, without anything refusing the mix. So a change of the credit rules has to bump `keys.Version` too, or accept that.
  The lists of separators and never-split names are stored at the first start and aren't in a backup: an upgrade keeps the stored lists,
  and a restore takes the version's own.
