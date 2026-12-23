# M2: domain core

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M2 Domain core (pure) (done, PR #3 merged 2026-12-05)

Re-checked against ADR-0006/0008/0009/0010/0014/0018/0028 and schema.md on 2026-12-05. Changes from the plan:

- The export scan triggered ADR-0010's "stop and ask": four tag spellings the v1 rules missed were each above 0.1 %
  of listens, and ADR-0009 left the album artist of a multi-artist `release_artist_name` (34 % of listens) open. The
  owner decided on 2026-12-05 (recorded in the ADR amendments): the release key also strips Complete and Ultimate,
  a leading "The", a year or ordinal before the label, any trailing group whose last word is "Edition", and
  "- EP"/"- Single"; the track key strips "Bonus"/"Bonus Track" groups; the album artist is the first artist of
  the release artist string split by the credit rules. Nothing was derived yet, so this is still key version 1.
- Packages: `domain/keys` (folds, title keys, version, golden table), `domain/search` (SearchFold),
  `domain/credits` (split, precedence, canonical JSON), `domain/resolve` (one listen → keys), `domain/time`
  (LocalTS). The lint test lives in `internal/archtest`.
- `keys` matches tags case-insensitively on the NFC, trimmed, whitespace-collapsed text and lower-cases only the
  remainder, so the parsed feat. names keep their spelling for credits. It returns the raw feat. parts; `credits`
  splits them into names (never-split applies there).
- The album artist uses only the stored `release_artist_name` (a rebuild has nothing else, ADR-0028); "Various
  Artists" by MBID can only come from the primary-artist fallback (no source sends a release-artist MBID).

Slices:

- [x] Export scan (spike 2, moved from M0) on `local/listenbrainz_tilnp_1796421579.zip`: `local/spikes/exportscan`
      fixed (release MBID and the submitter's release-group MBID), extended (limits, 50 random examples per
      title-tag class, a tally of bracketed and dashed suffixes) and run. Done when the counts are recorded and each
      rule below is applied:
      - ADR-0006: missing `recording_msid` or fractional `listened_at` above 0.1 % → stop and ask; else record.
      - ADR-0009: missing `release_name` above 10 % → stop and ask; record the `release_artist_name(s)` share.
      - ADR-0010: a reviewed example the v1 rules strip wrongly, or a missed tag spelling above 0.1 % → stop and
        ask (it did; answered, see above).
      - ADR-0018: the largest line, the entry count or the uncompressed total above half its default → stop and ask.
- [x] Record the results and the owner's decisions as amendments to ADR-0006/0008/0009/0010/0018; remove their
      "pending" lines and statuses; update the ADR index and the CLAUDE.md digest; note the result on M0's spike 2
      line and on question B. Done when `make refcheck` passes and no ADR says "pending" for the scan
- [x] `keys.Fold`: NFC, lowercase, trim, collapse whitespace. Test `TestFold`: NFD and NFC "Björk" equal; "Björk" ≠
      "Bjork"; tabs, newlines and repeated spaces collapse; empty stays empty. Property `TestFoldIdempotent`
- [x] `keys.Track` remaster tags: a trailing bracketed or dashed group made only of remaster words (Remaster(ed),
      a year, Digital(ly), Version). Test `TestTrackRemaster`: "Song - Remastered 2011", "Song (2011 Remaster)",
      "Song [Remastered]", "Song - 2011 Remaster" → "song"; "Song - Radio Edit - Remastered 2026" → "song - radio
      edit"; "(Live)", "(Remix)", "(Edit)", "(Demo)", "(Acoustic)", "(… Version)", "(Re-Recorded / Remastered)" stay
- [x] `keys.Track` bonus tags: a trailing group "Bonus" or "Bonus Track". Test `TestTrackBonus`: "Song - Bonus
      Track", "Song (Bonus Track)", "Song (Bonus)" → "song"; "Song (Bonus Remix)" stays
- [x] `keys.Track` feat. parts, returned raw: bracketed "(feat. X)", "[ft. X]", "(featuring X)" anywhere; an
      unbracketed " feat. X" / " ft. X" / " featuring X" up to the end, the next " - " or bracket. Test
      `TestTrackFeat`: each form; "Waves [feat. A & B] - C Remix" → "waves - c remix" with feat part "A & B";
      "Song feat. X (Bonus)" → "song"; "(with X)" stays and returns no feat
- [x] `keys.Release` edition labels: a trailing bracketed or dashed group made of label words (Deluxe, Super,
      Expanded, Remaster(ed), Anniversary, Special, Collector's, Complete, Ultimate, Bonus, Track(s)) with an optional
      leading "The", a year, an ordinal or "N Year", and Edition/Version; or any group whose last word is "Edition";
      or "EP"/"Single". Groups are stripped from the end repeatedly. Test `TestReleaseLabels`: each label bracketed and
      dashed, with and without a year; "(The Deluxe Edition)", "(2026 Deluxe Edition)", "(10th Anniversary
      Edition)", "- The Paradise Edition", "- EP"; nested brackets "(Deluxe (Remastered))"; a non-English title with
      a label; "(Afro House Version)", "(Edition)", "(International Deluxe Version)" stay
- [x] Fallback when stripping leaves nothing ("Remastered", "(Deluxe Edition)", "(feat. X)" as whole titles: the
      unstripped fold, no feat. parts). Test `TestWholeTitleTags`
- [x] `keys.Version = 1` and the golden table `testdata/keys_v1.golden` (track key, feat. parts, release key per
      input; non-English, nested brackets, whole-title tags). Test `TestGolden`: any changed output fails; the
      file's SHA-256 is pinned per version, so regenerating v1 without bumping `keys.Version` fails too
- [x] `search.Fold`: identity fold + diacritics removed, for search only. Test `TestSearchFold`: "Björk" = "Bjork";
      "Ø" stays; property: idempotent
- [x] Lint test in `internal/archtest`: no `strings.ToLower`, `bytes.ToLower` or import of `x/text/unicode/norm` /
      `x/text/cases` outside `domain/keys` and `domain/search` (test files included). Test: a fixture tree using
      `strings.ToLower` (also under an import alias) elsewhere fails; the same call in `domain/keys` passes; the real
      module passes
- [x] `credits.Split`: separators `", "`, `"•"`, `" feat. "`, `" ft. "`, `" featuring "`, any case; trimmed, empties
      dropped, deduped by `keys.Fold` (first spelling kept). Test `TestSplitSeparators`: each separator; "A, , B";
      "A, A"; "a, A"; a string that splits to nothing stays one artist
- [x] Never-split list. Test `TestSplitNeverSplit`: "Tyler, The Creator" alone, inside "Tyler, The Creator, Frank
      Ocean", in another case, and not matched inside a longer name ("Tyler, The Creatorz")
- [x] Canonical JSON (ADR-0008): `artist_names` and `title_feats` as string arrays, `mb_artists` as objects with the
      three keys LB sends (`artist_credit_name`, `artist_mbid`, `join_phrase`, in that order; others dropped), compact,
      no HTML escaping, list order kept, `''` for absent or empty. Tests `TestCanonical*`: equal lists → equal
      strings regardless of key order or whitespace; absent → `''`; invalid JSON → error; property: re-serializing
      changes nothing
- [x] Source precedence: override (exact raw string) > MusicBrainz list > `artist_names` > separators. Test
      `TestCreditPrecedence`: each step wins when it and all lower steps are present; the MusicBrainz step carries
      the MBIDs
- [x] Title feats: the raw feat. parts split on the separators plus `" & "` (never-split applies), appended after the
      artist-field artists, deduped by fold. Test `TestTitleFeats`: "A & B" → two names; a feat. artist already in
      the artist field appears once; property: a credit is never empty
- [x] `resolve.Listen`: credit identity (raw name, canonical lists, title feats), artists with keys, primary artist,
      track key scoped to the primary artist key. Test: two scrobbles of a song with different credit strings but the
      same primary artist give one track key
- [x] `resolve.Listen` release: key from the submitted `release_name` only, scoped to the album artist key. Tests:
      changing `release_mbid`, `release_group_mbid` or the mapping doesn't change the key; no release name → no release
- [x] Album artist: the first artist of `release_artist_name` split by the credit rules (override, separators,
      never-split), else the primary artist. Tests: "A, B" → A; no release artist → the primary artist (with its
      MBID); "Various Artists" by name (any case) and as the primary artist by MBID → compilation
- [x] Property: resolution doesn't depend on input order (a shuffled batch resolves every listen the same way)
- [x] `time.LocalTS(listenedAt, *time.Location)`. Test `TestLocalTS`: the DST spring and fall days (Europe/Ljubljana,
      both sides of each change and the repeated hour), New Year in UTC+1 (UTC Dec 31 23:30 → local Jan 1),
      ISO week 53 (2026-W53 from local `local_ts`), a +5:45 zone (Asia/Kathmandu)

### Review (2026-12-05)

Branch review (`/code-review`, high) before the PR: 9 findings (4 important, 5 nits), each verified with a failing
test and fixed in its own slice:

- [x] A dashed tail is only cut at bracket depth 0 ("Song (Live - 2011) Remastered" kept whole, not "song (live")
- [x] A removed bracketed feat. part leaves a space ("Song(feat. X)Remix" → "song remix")
- [x] A blank artist or track name is rejected (owner decision 2026-12-05: reject and count, ADR-0006 amended):
      `resolve.Listen` returns `ErrBlankArtist` / `ErrBlankTrack`
- [x] A dash left before a stripped bracket tag goes too ("Song - (Remastered)" → "song")
- [x] Feat. parts come back in title order ("Song feat. A (feat. B)" → A, B)
- [x] The fold lint also forbids `unicode.ToLower/ToUpper/ToTitle`, `strings`/`bytes` `ToUpper`/`ToTitle` and their
      `Special` forms, and the `x/text/runes` and `x/text/transform` imports (`EqualFold` stays allowed: it compares
      protocol tokens and separators, it derives no key)
- [x] The fold lint reports "uses", sorted by file and line
- [x] `.gitattributes` keeps golden tables byte-exact (`-text`); `-update` starts a new version's table from the
      previous version's inputs
- [x] `words()` documents `;` as a separator (pinned by key version 1)

Re-review (`bug-reviewer`, fresh contexts), area "local time, search fold, fold lint": no critical/major; 5 minor
at confidence ≥ 50, each fixed with a failing test; 1 dropped (LocalTS overflow within one UTC offset of
`MaxInt64`, confidence 15: M5 bounds `listened_at` at the boundary):

- [x] Fold lint: `unicode.SpecialCase` values (`TurkishCase`, `AzeriCase`) are forbidden too
- [x] Fold lint: dot imports report only references to the package's functions (no selector names, declared names
      or composite-literal keys)
- [x] Fold lint: `x/text/secure/precis` and `x/text/width` imports are forbidden too
- [x] Fold lint: `strings.Title` / `bytes.Title` are forbidden too
- [x] Fold lint: a root with no Go files, or a tree it can't read, is an error; the module test takes the root from
      the test's directory (not `go list -m`, which lists every workspace module)

Re-review, area "credits and resolution": 1 major, fixed with a failing test; 3 minor dropped below confidence 50
(per-listen `IsCompilation`, 35: M3 needs a release-level rule, noted there; canonical JSON of invalid UTF-8, 35:
M5's decoder replaces invalid bytes; whitespace variants of a separator, 25):

- [x] `credits.Split` does bounded work: the never-split scan looks ahead only as many parts as the longest entry
      has, and not at all without entries. Test: a 100 KB artist string of `"A, "` splits within the deadline

Re-review, area "domain keys": no critical/major; 4 minor at confidence ≥ 50, each fixed with a failing test; 4
dropped below 50 ("Song - Remastered (2011)", 40; "( feat. X )" with inner padding, 45; an unclosed "(" before a
tag, 35; "(2011 - Remaster)", 35):

- [x] An unbracketed feat. part stops where a bracketed one starts ("Song feat. X (feat. Y) Z" → "song z", feats
      X, Y); inline parts are found in one pass over the original title
- [x] Key derivation is linear: the dashed tail is found scanning back from the end, bracket depth and the next
      stop are precomputed. Test: 1 MiB crafted titles (many feat. parts, many remaster tails, one huge group)
      finish within the deadline
- [x] A dash left by a stripped feat. part goes too ("Song - (feat. X)", "Song - feat. X" → "song")
- [x] The fold maps final sigma to sigma ("ΣΊΣΥΦΟΣ" = "Σίσυφος"), as case folding does (ADR-0010 amended)

Re-review pass 2 (fresh `bug-reviewer`s on the changed areas). Area "fold lint": no critical/major; 4 minor at
confidence ≥ 50, each fixed with a failing test; 3 dropped (a nested subpackage of keys/search may fold, 45: they
are part of the owning package's tree; `x/text/collate` and `x/text/search`, 35: outside ADR-0010's list, owner's
call if ever needed; SQL `lower()`/`NOCASE`, 25: M3's queries must match on keys, never on SQL folds):

- [x] Fold lint: under a dot import, `TurkishCase.ToLower` and `SpecialCase`/`CaseRanges` are reported
- [x] Fold lint: under a dot import, names the file declares itself (variables, types, parameters, range
      variables, labels) are not reported
- [x] Fold lint: `web/` (part of the module) is walked, `node_modules` skipped
- [x] Fold lint: files and directories Go ignores (`.` or `_` prefix) are skipped

Pass 2, area "credits and resolution": no critical/major; 2 minor dropped (`TitleFeats` rebuilds the never-split
set per feat. part, 40; a never-split entry with a no-break space after its comma, 15). Area "domain keys": no
critical/major; 1 minor at confidence 50 fixed; 2 dropped (Turkish "FEATURİNG", 40; case-fold variants such as
µ/μ beyond final sigma, 30: a key change, so only with a version bump):

- [x] Only a dash next to a removed feat. part goes ("- Song (feat. X)" → "- song", "Song - - Remix (feat. X)" keeps
      its dashes)

The loop ended: pass 2 had no critical or major finding in any area. The last fix (adjacent dashes) had no third
reviewer pass; it has its own regression tests. `/security-review` was not needed: the diff touches no auth, upload,
SQL, outbound HTTP or visibility code. `make docker-test` not needed: the image is unchanged.

### Owner decisions from the key report (2026-12-06)

The owner read the local key report (`local/m2-key-report.md`, generated from the export) before merging and
decided on 2026-12-06. Key version 1 is not released (nothing was derived), so the golden table is regenerated
without a version bump. Slices:

- [x] Identity fold drops Unicode format characters (category Cf: U+200B–U+200D, U+2060, U+FEFF, soft hyphen,
      bidi marks). Test `TestFoldFormatChars`; golden rows `"\u2060\u2060Butterflies"` and `"Butter\u200Bflies"`
      key as "butterflies". The golden writer escapes Cf runes and `TestGoldenHasNoRawFormatChars` fails on a raw
      one, so no source or testdata file holds an invisible character. Done: tests and `make check` green.
- [x] Track key strips the release edition labels (label groups and "… Edition", not EP/Single). Test
      `TestTrackEditionLabels`; golden row "Black Friday (pretty like the sun) (deluxe version)". Done: green.
- [x] Track key: a trailing " - X" and a "[X]" group take the round-bracket form "(X)", repeatedly from the end.
      Test `TestTrackBracketForm`, a perf case in `TestHugeTitlesAreLinear`; golden rows "Waves - Robin Schulz Radio
      Edit" and "Waves (Robin Schulz radio edit)" share a key. Done: green.
- [x] ADR-0009 records the "Together" false merge (same primary artist and title, different songs) as a known
      limitation, repaired by split-off (M11). Done: ADR text.
- [x] Measure (no code change): listens whose primary artist from the LB artist list differs from the first artist
      of the submitted name, with the top 20 by plays, in `local/m2-key-report.md`; regenerate the report. The owner
      decides afterwards. Done: report regenerated, `make check` green, pushed.

### Owner decisions on the primary artist and dashes (2026-12-06)

After section 4 of the key report the owner decided on 2026-12-06 (still key version 1; golden tables re-pinned):
the primary artist and credit order come from the submitted name (`artist_names`, else the split string); LB's
MusicBrainz list only attaches MBIDs, keeps an LB name whole when splitting, and records a disagreement; the fold
maps dash variants to "-"; `make check` rejects raw format characters. Slices:

- [x] Identity fold maps the dash variants U+2010–U+2015, U+2212, U+FE58, U+FE63, U+FF0D to "-". Test
      `TestFoldDashVariants`; golden rows "G\u2010Eazy" and "Anne\u2010Marie" (escapes; the golden writer escapes
      format characters and non-ASCII dashes through `internal/testutil/golden`). Done: green.
- [x] Resolution golden table `internal/domain/resolve/testdata/resolve.golden`, pinned by SHA-256, generated from
      the current rules: Avicii/Kygo, Cloud/Heino, The Walkers (order only), John Summit/Britney Spears, G-Eazy
      (MBIDs), Klangkarussell, GIVVEN (an LB name with a separator). Test `TestResolveGolden`. Done: green.
- [x] The MusicBrainz list is no longer an artist source: override > `artist_names` > separators; MBIDs attach to
      every credited artist (title feats and the album artist too) whose fold matches an LB entry. Tests
      `TestCreditPrecedence`, `TestMBIDsAttachByFold`; golden re-pinned. Done: green.
- [x] An LB name with separators that appears whole (as separator-delimited parts) in the split string stays one
      artist, in the credit and the album artist; only names of at most 8 parts count, so splitting stays linear.
      Tests `TestSplitKeepsLBNames`, a case in `TestSplitBoundedWork`; golden re-pinned. Done: green.
- [x] The credit records how LB's list compares (`MBMatch`: none, agrees, order differs, names differ) for future
      merge suggestions. Test `TestMBMatch`; golden re-pinned. Done: green.
- [x] `make check` fails on a raw Unicode format character (Cf) in any tracked text file, except an explicit
      allowlist (empty). Tests `TestCheckFormatChars` (fixtures) and `TestTrackedFilesHaveNoFormatChars`. Done:
      green.
- [x] ADR-0007 and ADR-0008 amended; M3 notes (persist `MBMatch`); `local/m2-key-report.md` regenerated with
      section 4 against the submitted name. Done: `make check` green, pushed.

### Owner decisions on split suggestions, quotes and hooks (2026-12-06)

Still key version 1; golden tables re-pinned. Slices:

- [x] Identity fold maps apostrophe variants ’ ‘ ʼ ′ ` to ' and quote variants “ ” „ ″ to ". Test
      `TestFoldQuoteVariants`; golden rows "Rag\u2019n\u2019Bone Man" and "Rag'n'Bone Man" (one key); the golden
      writer escapes non-ASCII quotes too. Done: green.
- [x] Never-split defaults are "Tyler, The Creator", "Earth, Wind & Fire", "Crosby, Stills, Nash & Young". Test
      `TestDefaultNeverSplit`. Done: green.
- [x] LB names no longer keep a split whole: an LB name of 2–8 parts that appears whole in a split string (artist
      field, release artist, title feats) is recorded as a never-split suggestion (`Credit.NeverSplitSuggestions`,
      `Resolved.NeverSplitSuggestions`) for the iteration-3 suggestions UI. Tests `TestSplitIgnoresLBNames`,
      `TestNeverSplitSuggestions`; resolve golden re-pinned ("Dream, Ivory" and "Klangkarussell, GIVVEN" split).
      ADR-0008. Done: green.
- [x] `cfcheck` also checks untracked files that git doesn't ignore (`git ls-files --cached --others
      --exclude-standard`). Test `TestRepoFiles` on a fixture repository. Done: green.
- [x] `.githooks/pre-push` runs `make check` and blocks the push on failure. Test `TestPrePushHook` (a stub `make`
      on PATH: failing blocks, passing allows, `check` is the target). CLAUDE.md, README, ADR-0023. Done: green.
- [x] Section 4 of `local/m2-key-report.md` regenerated (with the never-split suggestions); handoff. Done: `make
      check` green, pushed.

### Owner decision: split the submitter's list entries (2026-12-06)

- [x] Each `artist_names` entry is split by the same separator rules (never-split list respected), so a combined
      entry is several artists ("CARSTN feat. H. Kenneth" → CARSTN, H. Kenneth); entries are deduped by fold across
      the list. An entry being split is scanned for never-split suggestions like the artist field. Tests
      `TestSubmitterEntriesAreSplit`, a case in `TestNeverSplitSuggestions`; resolve golden re-pinned (01099 and
      CARSTN rows); ADR-0008; section 4 of `local/m2-key-report.md` regenerated. Done: `make check` green, pushed.

### Handoff (M2, 2026-12-05)

- **Done:** every M2 slice: the export scan and ADR amendments, `domain/keys` (key version 1 with a golden table),
  `domain/search`, `domain/credits`, `domain/resolve`, `domain/time.LocalTS`, and the fold lint. Code review and two
  re-review passes, every accepted finding fixed with a regression test; `make check` green. Sanity run on the real
  export (throwaway test): 50,000 listens resolved in 1.3 s with no rejection.
- **Owner decisions (2026-12-05):** more edition labels, "… Edition", EP/Single and bonus-track tags (ADR-0010);
  album artist = first artist of `release_artist_name` (ADR-0009); blank artist/track names rejected (ADR-0006).
  M1 was merged by the owner's instruction at the start of this session.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).
- **Open:** none blocking. For M3: `is_compilation` needs a release-level rule, and the credit upsert must dedupe
  by `artist_id` after merges (both noted on M3's slices). M5's JSONL reader must accept `N.0` timestamps (noted).
- **Next:** the owner reviews PR #3. After it is merged, M3 (persistence + ingest) in a new session.

### Handoff (M2 key report decisions, 2026-12-06)

- **Done:** the owner's decisions 1, 2 and 4 from the key report (ADR-0010 and ADR-0009 amended; golden table
  regenerated, still key version 1): the identity fold drops Cf characters; track keys strip edition labels and
  write trailing groups in the round-bracket form; the "Together" false merge is a known limitation (split-off, M11).
  Decision 3 is measured only (`local/m2-key-report.md`, section 4, not committed): the first artist of LB's
  MusicBrainz list differs from the first artist of the submitted name on 897 of 32,450 listens with a mapping
  (2.76 %; 1.79 % of all listens through the resolved primary artist); the submitter's `artist_names` on 11 of
  11,225. Most of the top 20 are hyphen variants (U+2010 in "G‐Eazy", "Anne‐Marie") or wrong mappings
  ("Cloud" → Heino, "MARA" → Curses!, "Avicii" → Kygo); 77 listens are only a different order.
- **Open question (owner):** decision 3 (primary artist source) and hyphen variants: decided on 2026-12-06, see
  the next handoff.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).

### Handoff (M2 primary artist and dashes, 2026-12-06)

- **Done:** the primary artist and credit order come from the submitted name; LB's MusicBrainz list only lends
  MBIDs by fold, keeps an LB name of 2–8 parts whole when splitting (artist field, release artist, title feats), and
  is compared into `credits.mb_match` (ADR-0007, ADR-0008, docs/schema.md); the fold maps dash variants to "-"
  (ADR-0010); a pinned resolution golden table (`internal/domain/resolve/testdata/resolve.golden`); `make cfcheck`
  (part of `make check`) rejects raw format characters in tracked files. Still key version 1, golden tables
  re-pinned. `make check` green, pushed.
- **Report** (`local/m2-key-report.md`, not committed): the resolved primary differs from the first artist of the
  split `artist_name` on 10 of 50,000 listens (0.02 %): 5 from LB names kept whole ("Dream, Ivory", but also
  "Klangkarussell, GIVVEN" and "zaichkou888, VØJ, IVOXYGEN, HXPETRAIN", which LB's list carries as one name on
  some listens), 5 from a submitter's `artist_names` that differs (one combined entry: "01099, Zachi & Trettmann",
  "CARSTN feat. H. Kenneth"; a shortened name: "Toše", "Emina"; a straight apostrophe: "Rag'n'Bone Man").
  `mb_match`: none 35.1 %, agrees 57.2 %, reordered 5.0 %, disagrees 2.7 %.
- **Open questions (owner):** combined LB names and apostrophes: decided on 2026-12-06, see the next handoff.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).

### Handoff (M2 split suggestions, quotes and hooks, 2026-12-06)

- **Done:** LB names no longer keep a split whole; they are recorded as never-split suggestions
  (`Resolved.NeverSplitSuggestions`) for iteration 3; never-split defaults are three names (ADR-0008). The fold maps
  apostrophe and quote variants to ASCII, after NFC (ADR-0010; mapping before NFC broke idempotency on U+1FEF, found
  by `TestFoldIdempotent` and fixed with a regression test). `cfcheck` covers untracked, not ignored files;
  `.githooks/pre-push` runs `make check` and blocks a failing push (ADR-0023, CLAUDE.md, README). Golden tables
  re-pinned, still key version 1. `make check` green, pushed through the new hook.
- **Report** (`local/m2-key-report.md`, not committed): the resolved primary differs from the first artist of the
  split `artist_name` on 5 of 50,000 listens (0.01 %), all from a submitter's `artist_names` (a combined entry:
  "01099, Zachi & Trettmann", "CARSTN feat. H. Kenneth"; a shortened name: "Toše", "Emina"). 5 never-split
  suggestions: "Klangkarussell, GIVVEN" (3 listens), "Dream, Ivory" (2), "zaichkou888, VØJ, IVOXYGEN, HXPETRAIN" (2),
  "Vargas & Lagola" (1, from a title feat. part, which splits on " & "), "iGRES, ENXK" (1). `mb_match`: none
  35.1 %, agrees 57.3 %, reordered 5.0 %, disagrees 2.6 %.
- **Open:** none blocking.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).

### Handoff (M2 submitter list entries, 2026-12-06)

- **Done:** each `artist_names` entry is split by the separator rules (never-split respected, deduped by fold across
  the list) and scanned for never-split suggestions (ADR-0008); resolve golden re-pinned (CARSTN → CARSTN, H.
  Kenneth; 01099 → 01099, Zachi & Trettmann). `make check` green, pushed.
- **Report** (`local/m2-key-report.md`, not committed): the resolved primary differs from the first artist of the
  split `artist_name` on 2 of 50,000 listens, both submitters shortening the name ("Toše Proeski" → "Toše",
  "Emina Jahović" → "Emina"). 6 never-split suggestions (now also "CARSTN feat. H. Kenneth").
- **Open (owner):** `" & "` is not an artist separator (ADR-0008: "Simon & Garfunkel"), so "Zachi & Trettmann"
  stays one artist; an override or a separator change would split it.
- **PR:** https://github.com/tilnp/cassetta/pull/3 (open, waiting for the owner's review).
