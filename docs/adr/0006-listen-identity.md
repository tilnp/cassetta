# 0006. Listen identity

- **Status:** Accepted; amended 2026-12-05 after the export scan (see [Amendment](#amendment-2026-12-05)) and
  2026-12-06 at the start of M3 (see [Amendment](#amendment-2026-12-06-listened_at-bounds)) and 2026-12-09 after
  M6's real sync (see [Amendment](#amendment-2026-12-09-reconciliation))
- **Date:** 2026-12-04

## Context

Listens arrive twice over: from an export file (the initial import) and from the ListenBrainz API (ongoing sync),
and syncs overlap on purpose (lookback). The same listen must be stored once, and two different listens must never
collapse into one.

ListenBrainz's own storage defines a listen's identity:
- `admin/listens/create_tables.sql` in listenbrainz-server: `recording_msid UUID NOT NULL`;
- `admin/listens/create_indexes.sql`: `CREATE UNIQUE INDEX user_id_listened_at_recording_msid_ndx_listen ON listen
  (user_id, listened_at DESC, recording_msid)`;
- the `POST /1/delete-listen` API identifies a listen by `listened_at` + `recording_msid`.

The export format (a zip with `user.json` and `listens/<year>/<month>.jsonl`, month not zero-padded) carries
`recording_msid` on every listen and writes `listened_at` as a number that may be a float.

## Decision

- `UNIQUE(account_id, listened_at, recording_msid)` on `listens`, with `recording_msid TEXT NOT NULL`. API and export
  copies of a listen dedupe against each other through this key. An **import** duplicate is a no-op: it changes
  nothing, not even the LB mapping columns, because an export is a snapshot that can be older than what is stored.
  Only a **sync** updates mapping columns (ADR-0017). Re-importing is therefore a no-op.
- A listen without `recording_msid` is **rejected and counted** in the import/sync report (`import_jobs.rejected`,
  `sync_runs.rejected`: counts per reason; logged without personal data). No synthetic fallback key: it could duplicate
  a listen that later arrives with its msid.
- `listened_at` must be integral; a fractional value is rejected and counted.
- The export's month files are found by walking `listens/`, not by assuming a name pattern.
- The username in the export's `user.json` is compared with the account it is imported into; a mismatch needs an
  explicit confirmation.
- Empirical check (M6; changed by the [amendment of 2026-12-09](#amendment-2026-12-09-reconciliation)): after a full sync, LB's `GET /1/user/{user}/listen-count` must equal the listens stored
  plus the listens rejected: `lb_count = local_count + rejected` (the sum over `sync_runs.rejected`). `lb_count` is
  read after the swap; listens scrobbled during the sync are absorbed by a threshold: the run is a **mismatch** when
  the difference exceeds max(5, 0.1 % of `lb_count`). All three numbers are stored in the run; a mismatch is
  flagged in the admin UI and fails the end-to-end check.
- Other importers (Spotify, Last.fm…) get their own identity ADR when they are added.

## Consequences

- A listen's columns come in three groups (docs/schema.md, which names the source field of each column):
  - **submitted**, from `track_metadata` and its `additional_info` as the scrobbler sent them (artist, track and
    release names, `release_artist_name`, the submitter's `artist_names` list, `release_group_mbid`,
    `recording_msid`, `listened_at`, `inserted_at`, `duration_ms`, `origin`): written once at insert and **never
    rewritten**;
  - **LB mapping**, from `track_metadata.mbid_mapping` (`recording_mbid`, `release_mbid`, `caa_release_mbid`,
    `artist_mbids`, and `mb_artists`, the MusicBrainz artist list): ListenBrainz re-maps listens after the fact, so
    a **sync** (never an import) **may update** them (ADR-0017). A listen whose mapping changed is re-resolved
    through the same ingest path. LB's mapping carries no release-group fields (checked against a real export), so
    `release_group_mbid` is the submitter's and there is no release-group name column;
  - **derived** (`local_ts`, track, release, credit, `excluded`): rebuildable (ADR-0007, ADR-0028).

## Amendment (2026-12-05)

The M2 export scan of a real ListenBrainz export (50,000 listens, March 2023 to December 2026, 47 archive entries), counted per listen
(here and in the other documents, counts of the owner's listens are demo numbers in the real proportions; percentages,
timings and the sizes of single listens are as measured):

- Missing `recording_msid`: 0. Fractional `listened_at`: 0. Both are under the 0.1 % that would have needed the
  owner, so rejecting them stays as decided.
- Every `listened_at` is written as an integral float literal (`1678376068.0`); `inserted_at` is a plain integer.
  The JSONL reader (M5) therefore accepts an integral float literal and rejects only a fractional value.
- **Blank names** (owner decision after the M2 code review): a listen whose `artist_name` or `track_name` is blank
  (empty or whitespace) has no identity to resolve, so it is **rejected and counted** like a missing msid (reasons
  "blank artist_name", "blank track_name"). ListenBrainz refuses such submissions, and the scan found none.
- LB mapping coverage: `mbid_mapping` present on 64.9 % of listens (`artists` 64.9 %, more than one artist
  29.3 %, `recording_mbid` 64.9 %, `release_mbid` 63.5 %, `caa_release_mbid` 59.5 %); the submitter's
  `additional_info.release_group_mbid` on 1.9 %. The mapping has no release-group field, as stated above.

## Amendment (2026-12-06): listened_at bounds

`IngestBatch` (M3) is the boundary that import and sync share, so it checks every rule above for both. Besides a
fractional value, a `listened_at` that is absent, not a JSON number, negative, or not before 9999-12-31T00:00:00Z
is rejected and counted: SQLite's date functions end at year 9999 (ADR-0014), and a `local_ts` up to 14 hours later
must stay inside it. The value is parsed exactly (`1678376068.0` and `1.678376068e9` are integral,
`1678376068.0000000001` is not), in time bounded by the literal's length.

Rejection reasons are stored as codes, in this order (the first that applies): `missing_msid`,
`fractional_listened_at`, `invalid_listened_at`, `blank_artist_name`, `blank_track_name`.

## Amendment (2026-12-09): reconciliation

M6's real sync of the owner's account found LB's `listen-count` stale: 49,950, the listens submitted up to about
five days before, while the listens endpoint returned 50,240 distinct listens, all stored. LB's count is cached and
can lag by days, so the two-sided check above flagged most full syncs of an active account. The owner decided
(question 27) to check a full sync in two steps instead:

1. **Primary check, against what was fetched.** After the swap, inside its transaction, the account's stored
   listens must equal the distinct listens fetched minus the rejected ones (plus the stored listens of a second the
   walk couldn't page through, which the swap keeps; ADR-0017). A difference is an error: the swap rolls back and
   the run fails as `count_mismatch`.
2. **LB's listen-count, one-sided.** The run is a **mismatch** only when `local_count + rejected` falls short of
   `lb_count` by more than max(5, 0.1 % of `lb_count`): listens LB has and Cassetta doesn't. When
   `local_count + rejected` is above `lb_count`, LB's count is behind by the difference: the run reports it
   (`lbBehind`) and logs it at info, and it is not a mismatch.

Both the mismatch flag and `lbBehind` are derived from the stored `lb_count`, `local_count` and `rejected`; no
column was added.

## Amendment (2026-12-22): a listen's size

A listen whose submitted part is over 10,240 bytes, ListenBrainz's own limit, is refused and counted as `malformed`, in an
import and in a sync; `mbid_mapping` doesn't count towards the size. ADR-0018's amendment of the same day defines how it is
measured.
