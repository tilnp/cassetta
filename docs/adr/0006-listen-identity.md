# 0006. Listen identity

- **Status:** Accepted (pending one measurement: the export scan in M2's first slice, see below)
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
  copies of a listen dedupe against each other through this key; re-importing is a no-op.
- A listen without `recording_msid` is **rejected and counted** in the import/sync report (`import_jobs.rejected`,
  `sync_runs.rejected`: counts per reason; logged without personal data). No synthetic fallback key: it could duplicate a listen that later arrives with its msid.
- `listened_at` must be integral; a fractional value is rejected and counted.
- The export's month files are found by walking `listens/`, not by assuming a name pattern.
- The username in the export's `user.json` is compared with the account it is imported into; a mismatch needs an
  explicit confirmation.
- Empirical check (M6): after a full sync, the account's listen count must equal LB's
  `GET /1/user/{user}/listen-count` (with tolerance for listens arriving during the sync). Both counts are recorded
  in `sync_runs` (`lb_count`, `local_count`); a mismatch fails the end-to-end check.
- Other importers (Spotify, Last.fm…) get their own identity ADR when they are added.

## Consequences

- A listen's columns come in three groups (docs/schema.md):
  - **submitted** (artist, track and release names, `release_artist_name`, `recording_msid`, `listened_at`,
    `inserted_at`, `duration_ms`, `origin`): written once at insert and **never rewritten**;
  - **LB mapping** (`recording_mbid`, `release_group_mbid`, `release_group_name`, `artist_mbids`,
    `caa_release_mbid`, and `credit_source`, which carries the MusicBrainz artist list): ListenBrainz re-maps listens
    after the fact, so a sync **may update** them (ADR-0017). A listen whose mapping changed is re-resolved through
    the same ingest path;
  - **derived** (`local_ts`, track, release, credit, `excluded`): rebuildable (ADR-0007, ADR-0028).
- **Pending:** the scan of a real export for missing msids and fractional timestamps. The export is in `local/`;
  M2's first slice runs the scan and adds the result here as an amendment.
