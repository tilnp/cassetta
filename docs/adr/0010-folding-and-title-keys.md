# 0010. Folding and title keys (key version 1)

- **Status:** Accepted (export tag frequencies pending the export scan in M2's first slice)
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
- The displayed name is the most-played raw spelling (or an admin rename).
- Artists parsed from a stripped feat. part are credited (ADR-0008).
- A **golden table** of examples (including non-English titles, nested brackets, whole-title tags) pins version 1.
- **SearchFold** is separate: identity fold + diacritics removed, used only for search (ADR-0027).
- Any change to key output bumps `keys.Version` and is applied through the rebuild path (ADR-0028).

## Consequences

- "Song - Remastered 2011" and "Song" are one track; "Song (Live)" is another.
- A lint test forbids `strings.ToLower`/`norm.*` outside `domain/keys` and `domain/search`.
- **Pending:** the export scan (M2's first slice, on the export in `local/`) counts feat., remaster and edition tags,
  to check these rules against real data before the key slices.
