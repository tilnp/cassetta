# Database schema

The target schema, designed up front so later features don't need a redesign. Migration `00001_init.sql` (M3,
`internal/persistence/sqlite/migrations`) creates the iteration-1 tables below and `00002_import_progress.sql` (M5)
adds `import_jobs.total`, `00004_stale_entities.sql` adds `stale_entities` and `00005_artist_indexes.sql` the indexes on
the columns that name an artist, `00006_covers.sql` (M12) the three cover tables; later iterations add theirs in new
migrations. The migrations are the source of truth and this page explains them; the later-iteration tables are still the
plan. Reasons are in the ADRs referenced per table.

Conventions:
- Times are unix seconds (UTC) unless named `local_ts`. JSON columns are `TEXT` holding JSON. JSON that is part of a
  UNIQUE key is serialized canonically by one function (ADR-0008), so equal values are equal strings.
- `PRAGMA foreign_keys = ON` on every connection. `ON DELETE CASCADE` only for owned rows; `RESTRICT` otherwise
  (ADR-0003).
- Listen columns come in three groups (ADR-0006). "Submitted" columns are written once at ingest and never
  rewritten. "LB mapping" columns may be updated by a sync (never by an import) when ListenBrainz re-maps a listen,
  which then re-resolves it (ADR-0017). Together they are the raw input. "Derived" columns are rebuildable (ADR-0028).

## Iteration 1

```sql
-- ADR-0016: the only place the ListenBrainz username lives.
CREATE TABLE accounts (
  id           INTEGER PRIMARY KEY,
  lb_username  TEXT    NOT NULL UNIQUE,
  created_at   INTEGER NOT NULL,
  is_current   INTEGER NOT NULL DEFAULT 0 CHECK (is_current IN (0, 1))
);
CREATE UNIQUE INDEX accounts_one_current ON accounts(is_current) WHERE is_current = 1;

-- ADR-0007, ADR-0009, ADR-0012: one catalog shared by all accounts. visibility: 0 shown, 1 hidden, 2 excluded.
CREATE TABLE artists (
  id           INTEGER PRIMARY KEY,
  name         TEXT    NOT NULL,                 -- display name: most-played spelling, or an admin rename
  name_locked  INTEGER NOT NULL DEFAULT 0 CHECK (name_locked IN (0, 1)), -- 1 after a rename: ingest no longer
                                                 -- updates the display name
  visibility   INTEGER NOT NULL DEFAULT 0 CHECK (visibility IN (0, 1, 2)),
  created_at   INTEGER NOT NULL
);
CREATE TABLE releases (
  id             INTEGER PRIMARY KEY,
  artist_id      INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,   -- album artist
  title          TEXT    NOT NULL,
  title_locked   INTEGER NOT NULL DEFAULT 0 CHECK (title_locked IN (0, 1)),
  is_compilation INTEGER NOT NULL DEFAULT 0 CHECK (is_compilation IN (0, 1)),
  visibility     INTEGER NOT NULL DEFAULT 0 CHECK (visibility IN (0, 1, 2)),
  created_at     INTEGER NOT NULL
);
CREATE INDEX releases_artist ON releases(artist_id);  -- 00005: an album artist's name, an artist nothing names any more
CREATE TABLE tracks (
  id           INTEGER PRIMARY KEY,
  artist_id    INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,     -- primary artist
  title        TEXT    NOT NULL,
  title_locked INTEGER NOT NULL DEFAULT 0 CHECK (title_locked IN (0, 1)),
  visibility   INTEGER NOT NULL DEFAULT 0 CHECK (visibility IN (0, 1, 2)),
  created_at   INTEGER NOT NULL
);
CREATE INDEX tracks_artist ON tracks(artist_id);      -- 00005

-- ADR-0007, ADR-0010: match keys (derived, produced by keys.Version = settings.key_version). Merges move keys.
CREATE TABLE artist_keys (
  key        TEXT    PRIMARY KEY,
  artist_id  INTEGER NOT NULL REFERENCES artists ON DELETE CASCADE
) WITHOUT ROWID;
CREATE INDEX artist_keys_artist ON artist_keys(artist_id);
CREATE TABLE release_keys (
  scope_artist_id INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,
  key             TEXT    NOT NULL,
  release_id      INTEGER NOT NULL REFERENCES releases ON DELETE CASCADE,
  PRIMARY KEY (scope_artist_id, key)
) WITHOUT ROWID;
CREATE INDEX release_keys_release ON release_keys(release_id);
CREATE TABLE track_keys (
  scope_artist_id INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,
  key             TEXT    NOT NULL,
  track_id        INTEGER NOT NULL REFERENCES tracks ON DELETE CASCADE,
  PRIMARY KEY (scope_artist_id, key)
) WITHOUT ROWID;
CREATE INDEX track_keys_track ON track_keys(track_id);

-- ADR-0007: MusicBrainz ids are attributes and a suggestion signal, never match keys. Polymorphic, so no FK:
-- merges and deletes maintain it; `cassetta check` asserts there are no orphans.
CREATE TABLE entity_mbids (
  kind       TEXT    NOT NULL CHECK (kind IN ('artist', 'release', 'track')),
  entity_id  INTEGER NOT NULL,
  mbid       TEXT    NOT NULL,                   -- by kind: artist (its credit_artists.mbid, lent by mb_artists),
                                                 -- release-group (the submitter's release_group_mbid), recording
                                                 -- (recording_mbid); only canonical MBIDs (lowercase UUIDs)
  is_primary INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),  -- unused
  PRIMARY KEY (kind, entity_id, mbid)
) WITHOUT ROWID;
CREATE INDEX entity_mbids_mbid ON entity_mbids(kind, mbid);

-- ADR-0008: credits. Identity = (raw string, both artist lists as received, title feats); JSON canonical.
CREATE TABLE credits (
  id                INTEGER PRIMARY KEY,
  raw_name          TEXT    NOT NULL,
  artist_names      TEXT    NOT NULL DEFAULT '',   -- JSON: the submitter's list, '' when none
  mb_artists        TEXT    NOT NULL DEFAULT '',   -- JSON: the MusicBrainz list from LB's mapping, '' when none
  title_feats       TEXT    NOT NULL DEFAULT '',   -- JSON list parsed from the title's feat. part, '' when none
  primary_artist_id INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,
  display_name      TEXT    NOT NULL,              -- "A, B"
  mb_match          TEXT    NOT NULL DEFAULT 'none' -- how mb_artists compares with the credit (credits.MBMatch),
                    CHECK (mb_match IN ('none', 'agrees', 'reordered', 'disagrees')), -- for merge suggestions
  UNIQUE (raw_name, artist_names, mb_artists, title_feats)
);
CREATE INDEX credits_primary_artist ON credits(primary_artist_id);  -- 00005
CREATE TABLE credit_artists (
  credit_id     INTEGER NOT NULL REFERENCES credits ON DELETE CASCADE,
  position      INTEGER NOT NULL,
  artist_id     INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,
  credited_name TEXT    NOT NULL,
  mbid          TEXT,
  PRIMARY KEY (credit_id, position),
  UNIQUE (credit_id, artist_id)
) WITHOUT ROWID;
CREATE INDEX credit_artists_artist ON credit_artists(artist_id, credit_id);
CREATE TABLE credit_split_overrides (                -- admin data, keyed by the raw string across sources
  raw_name TEXT PRIMARY KEY,
  names    TEXT NOT NULL                             -- JSON array of artist names, in order
);

-- ADR-0006: listens. UNIQUE(account_id, listened_at, recording_msid) mirrors ListenBrainz's own key.
CREATE TABLE listens (
  id                  INTEGER PRIMARY KEY,
  account_id          INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
  -- submitted: from track_metadata as the scrobbler sent it; written once at insert, never rewritten
  listened_at         INTEGER NOT NULL,            -- listened_at
  recording_msid      TEXT    NOT NULL,            -- recording_msid
  inserted_at         INTEGER,                     -- inserted_at; NULL when absent or outside listened_at's range
  artist_name         TEXT    NOT NULL,            -- track_metadata.artist_name
  track_name          TEXT    NOT NULL,            -- track_metadata.track_name
  release_name        TEXT,                        -- track_metadata.release_name; the release title key, ADR-0009
  release_artist_name TEXT,                        -- additional_info.release_artist_name (when blank, the names of
                                                   -- release_artist_names joined with ', '); its first artist is
                                                   -- the album artist, ADR-0009
  artist_names        TEXT,                        -- JSON, additional_info.artist_names (canonical), ADR-0008
  release_group_mbid  TEXT,                        -- additional_info.release_group_mbid; attribute only, ADR-0009
  duration_ms         INTEGER,                     -- additional_info.duration_ms (or duration × 1000); NULL when
                                                   -- absent or outside (0, 24 h], so sums can't overflow
  origin              TEXT    NOT NULL CHECK (origin IN ('api', 'export')),   -- ours: the first copy's source
  -- LB mapping: from track_metadata.mbid_mapping; only a sync may update these, then re-resolves (ADR-0017)
  recording_mbid      TEXT,                        -- mbid_mapping.recording_mbid
  release_mbid        TEXT,                        -- mbid_mapping.release_mbid; attribute only, ADR-0009
  caa_release_mbid    TEXT,                        -- mbid_mapping.caa_release_mbid (cover art, ADR-0022)
  artist_mbids        TEXT,                        -- JSON, mbid_mapping.artist_mbids
  mb_artists          TEXT,                        -- JSON, mbid_mapping.artists (canonical), ADR-0008
  -- derived
  local_ts            INTEGER NOT NULL,            -- ADR-0014, written only by domain/time.LocalTS
  track_id            INTEGER NOT NULL REFERENCES tracks   ON DELETE RESTRICT,
  release_id          INTEGER          REFERENCES releases ON DELETE RESTRICT,
  credit_id           INTEGER NOT NULL REFERENCES credits  ON DELETE RESTRICT,
  excluded            INTEGER NOT NULL DEFAULT 0 CHECK (excluded BETWEEN 0 AND 3), -- bit 1 (value 1) manual, bit 2
                                                   -- (value 2) via an excluded entity (ADR-0012)
  UNIQUE (account_id, listened_at, recording_msid)
);
CREATE INDEX listens_stats   ON listens(account_id, local_ts, excluded, track_id, release_id, credit_id, duration_ms);
-- ADR-0013: covering per-entity indexes. Long ranges and all-time top lists group in index order (no temp B-tree);
-- short ranges and the heatmap use listens_stats. The planner chooses, so keep statistics fresh (ANALYZE/optimize).
CREATE INDEX listens_track   ON listens(account_id, track_id,   credit_id, local_ts, excluded, duration_ms);
-- credit_id after track_id (00003, M7): a top track's credit vote (the credit with the most plays in the range,
-- ADR-0012 amendment) groups the track's plays per credit in index order.
CREATE INDEX listens_release ON listens(account_id, release_id, local_ts, excluded, duration_ms);
CREATE INDEX listens_credit  ON listens(account_id, credit_id,  local_ts, excluded, duration_ms);

CREATE TABLE settings (                              -- timezone, timezone_rules (ADR-0014: the fingerprint of
  key   TEXT PRIMARY KEY,                            -- the zone's rules local_ts follows: zone, digest, tzdata and
                                                     -- Go release), guest_timeframes (ADR-0014: the timeframe
                                                     -- kinds guests may use), guest_heatmap (ADR-0014: whether
                                                     -- guests see plays per day), guest_show_more (ADR-0012:
                                                     -- guests' top lists go to 25, not 10), guest_rewind
                                                     -- (ADR-0034: which Rewinds guests may open and how far back,
                                                     -- single days, listening habits), rewind_cards (ADR-0033:
                                                     -- the cards that are switched off), sync_schedule ({enabled,
                                                     -- intervalHours}), cover_art (ADR-0022: on or off), art_key
                                                     -- (ADR-0022: signs cover addresses; never logged, sent or
                                                     -- backed up), covers_generation (ADR-0022: the db_generation
                                                     -- the cover tables were computed at),
                                                     -- admin_credential (ADR-0015: SHA-256 of the configured
                                                     -- hash), last_restore (ADR-0019: when the last restore ended
                                                     -- and what it restored), theme, separators, never-split list,
                                                     -- key_version, db_generation (ADR-0013: bumped by
                                                     -- stats-changing writes only), …
  value TEXT NOT NULL                                -- JSON. Never the LB username (that is accounts).
);

CREATE TABLE sessions (                              -- ADR-0015
  token_hash   BLOB    PRIMARY KEY,                  -- SHA-256 of the cookie token
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER NOT NULL,
  last_seen_at INTEGER NOT NULL
) WITHOUT ROWID;

CREATE TABLE sync_runs (                             -- ADR-0017
  id          INTEGER PRIMARY KEY,
  account_id  INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
  mode        TEXT    NOT NULL CHECK (mode IN ('incremental', 'full', 'range')),
  status      TEXT    NOT NULL CHECK (status IN ('running', 'ok', 'failed', 'skipped')),   -- skipped: job lock taken
                                                     -- (a scheduled run; it finishes as it starts)
  started_at  INTEGER NOT NULL,
  finished_at INTEGER,
  fetched     INTEGER NOT NULL DEFAULT 0,
  inserted    INTEGER NOT NULL DEFAULT 0,
  updated     INTEGER NOT NULL DEFAULT 0,
  vanished    INTEGER NOT NULL DEFAULT 0,            -- full/range: listens the swap removed (or, refused by the
                                                     -- guard, would have removed)
  rejected    TEXT,                                  -- JSON: counts per rejection reason (ADR-0006)
  lb_count    INTEGER,                               -- full sync: LB's listen-count after the swap (ADR-0006)
  local_count INTEGER,                               -- full sync: the account's listens after the swap (the swap
                                                     -- checked it against fetched − sum(rejected), ADR-0017);
                                                     -- mismatch: local_count + sum(rejected) < lb_count − threshold;
                                                     -- above lb_count it is lbBehind (LB's count lags); both are
                                                     -- derived from these, not stored
  error       TEXT                                   -- an error class (e.g. vanished_guard, count_mismatch), never
                                                     -- upstream text or personal data
);
CREATE TABLE staging_listens (                       -- full/range sync, swapped in atomically
  run_id              INTEGER NOT NULL REFERENCES sync_runs ON DELETE CASCADE, -- owned by its run (ADR-0003)
  -- the submitted columns of listens (origin is always 'api') and its LB mapping columns, as in listens
  listened_at         INTEGER NOT NULL,
  recording_msid      TEXT    NOT NULL,
  inserted_at         INTEGER,
  artist_name         TEXT    NOT NULL,
  track_name          TEXT    NOT NULL,
  release_name        TEXT,
  release_artist_name TEXT,
  artist_names        TEXT,
  release_group_mbid  TEXT,
  duration_ms         INTEGER,
  recording_mbid      TEXT,
  release_mbid        TEXT,
  caa_release_mbid    TEXT,
  artist_mbids        TEXT,
  mb_artists          TEXT,
  UNIQUE (run_id, listened_at, recording_msid)           -- a listen LB pages twice is staged once
);
CREATE TABLE import_jobs (                           -- ADR-0018
  id         INTEGER PRIMARY KEY,
  account_id INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,   -- owned by its account (ADR-0003)
  status     TEXT    NOT NULL CHECK (status IN ('queued', 'running', 'ok', 'failed')),   -- created running
  bytes      INTEGER NOT NULL DEFAULT 0,             -- the upload's size
  listens    INTEGER NOT NULL DEFAULT 0,             -- listen lines done so far; duplicates = listens − inserted −
  inserted   INTEGER NOT NULL DEFAULT 0,             -- the rejected (not stored)
  rejected   TEXT,                                   -- JSON: counts per rejection reason (malformed included)
  error      TEXT,                                   -- an error class when failed, never input or library text:
                                                     -- invalid_archive, too_large, line_too_long,
                                                     -- too_many_malformed, interrupted, internal
  created_at INTEGER NOT NULL,
  finished_at INTEGER,
  total      INTEGER                                 -- 00002: the listens the verify pass counted (progress);
                                                     -- NULL until it is done
);
CREATE TABLE stale_entities (                        -- 00004: the work queue of the derived values an import or a sync
  what      TEXT    NOT NULL CHECK (what IN ('artist_name', 'track_title', 'release_title', 'is_compilation')),
                                                     -- may have made stale (ADR-0010, ADR-0018): queued with its
  entity_id INTEGER NOT NULL,                        -- listens, recounted once at the end of the job; empty when no
  PRIMARY KEY (what, entity_id)                      -- job runs. No FK: the entity may be gone by then
) WITHOUT ROWID;

-- 00006 (M12), ADR-0022: which cover belongs to what. Derived from the listens, recomputed as a whole. No row: no cover.
CREATE TABLE release_covers (
  release_id INTEGER PRIMARY KEY REFERENCES releases ON DELETE CASCADE,
  mbid       TEXT    NOT NULL                        -- the caa_release_mbid most of its listens carry; canonical
);
CREATE TABLE track_covers (                          -- its most-played shown album that has a cover
  track_id   INTEGER PRIMARY KEY REFERENCES tracks ON DELETE CASCADE,
  release_id INTEGER NOT NULL REFERENCES release_covers ON DELETE CASCADE
);
CREATE INDEX track_covers_release ON track_covers(release_id);
CREATE TABLE artist_covers (                         -- their own most-played shown album that has a cover
  artist_id  INTEGER PRIMARY KEY REFERENCES artists ON DELETE CASCADE,
  release_id INTEGER NOT NULL REFERENCES release_covers ON DELETE CASCADE
);
CREATE INDEX artist_covers_release ON artist_covers(release_id);
```

## Later iterations

```sql
-- Iteration 2 (M11): staged edits, ADR-0011 / ADR-0028. Created by the M11 migration, not by 0001.
CREATE TABLE changesets (
  id            INTEGER PRIMARY KEY,
  status        TEXT    NOT NULL CHECK (status IN ('draft', 'applied', 'discarded')),
  created_at    INTEGER NOT NULL,
  applied_at    INTEGER,
  snapshot_path TEXT,
  summary       TEXT
);
CREATE UNIQUE INDEX changesets_one_draft ON changesets(status) WHERE status = 'draft';
CREATE TABLE changes (
  id           INTEGER PRIMARY KEY,
  changeset_id INTEGER NOT NULL REFERENCES changesets ON DELETE CASCADE,
  seq          INTEGER NOT NULL,
  op           TEXT    NOT NULL,                     -- rename, merge, hide, exclude, split_off, set_album_artist,
                                                     -- move_track_release, …
  key_version  INTEGER NOT NULL,
  payload      TEXT    NOT NULL,                     -- JSON with natural entity refs, never only ids
  UNIQUE (changeset_id, seq)
);
-- Created only by the move_track_release op (ADR-0011); merges repoint them; RESTRICT so none is lost silently.
CREATE TABLE track_release_rules (
  track_id         INTEGER NOT NULL REFERENCES tracks   ON DELETE RESTRICT,
  from_release_id  INTEGER NOT NULL REFERENCES releases ON DELETE RESTRICT,
  to_release_id    INTEGER NOT NULL REFERENCES releases ON DELETE RESTRICT,
  track_ref        TEXT    NOT NULL,                 -- natural refs (JSON), ADR-0028
  from_release_ref TEXT    NOT NULL,
  to_release_ref   TEXT    NOT NULL,
  PRIMARY KEY (track_id, from_release_id)
);

-- Iteration 2 (M11: images, the admin's own choice of a cover) / 3: art, pins, suggestions, themes. Each entity
-- reference also stores a *_ref JSON column (entity_ref, or a_ref / b_ref for pairs) so a rebuild can re-resolve it (ADR-0028).
CREATE TABLE images (kind TEXT NOT NULL, entity_id INTEGER NOT NULL, entity_ref TEXT NOT NULL, source TEXT NOT NULL,
                     mbid TEXT, PRIMARY KEY (kind, entity_id));
CREATE TABLE home_pins (slot INTEGER PRIMARY KEY, kind TEXT NOT NULL, entity_id INTEGER NOT NULL, entity_ref TEXT NOT NULL);
CREATE TABLE suggestion_dismissals (kind TEXT NOT NULL, a_id INTEGER NOT NULL, b_id INTEGER NOT NULL,
                                    a_ref TEXT NOT NULL, b_ref TEXT NOT NULL, PRIMARY KEY (kind, a_id, b_id));
CREATE TABLE themes (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, tokens TEXT NOT NULL, builtin INTEGER NOT NULL);

-- Iteration 3: search, ADR-0027. Kept in sync by triggers on entity names and keys.
CREATE VIRTUAL TABLE search_fts USING fts5(text, kind UNINDEXED, entity_id UNINDEXED, tokenize = 'trigram');
-- Queries under 3 characters (below the trigram length): prefix range scan on the folded search key.
CREATE TABLE search_keys (
  fold      TEXT    NOT NULL,                        -- SearchFold of a name or match key (ADR-0010)
  kind      TEXT    NOT NULL,
  entity_id INTEGER NOT NULL
);
CREATE INDEX search_keys_fold ON search_keys(fold, kind, entity_id);
```

## Invariants (`cassetta check`, from M3)

- Every listen has a track and a credit; every credit has at least one `credit_artists` row and its
  `primary_artist_id` is the artist at position 0.
- Keys are unique per scope and point at existing entities; `entity_mbids` has no orphans.
- No orphaned entities: every track, release and credit is used by a listen of some account, and every artist by a
  credit, a release, a track or a key scope (a key scoped under it after a merge still routes its listens)
  (ADR-0016, ADR-0017). From M11: images, home pins, suggestion dismissals and
  track release rules point only at existing entities.
- Credit JSON columns are in canonical form (re-serializing changes nothing).
- A cover's MBID is canonical (a lowercase UUID), and the album a track or an artist takes its cover from is shown, as is
  its album artist (ADR-0022).
- `excluded` bit 2 matches the visibility of the listen's track, release and credit artists.
- `settings.timezone` names an IANA zone by its canonical name (`domain/time.LoadZone`: not `""`, `Local`,
  `localtime`, `posixrules`, `posix/…`, `right/…` or a path such as `Europe/./Berlin`), and `local_ts` equals
  `domain/time.LocalTS(listened_at, settings.timezone)` for every listen, with the zone's rules from the binary's
  embedded tzdata. `settings.timezone_rules` is `Same` as the binary's `domain/time.Fingerprint` of that zone (zone
  and digest; the releases may differ); `serve` repairs it at startup by rebuilding `local_ts` (ADR-0014).
- At most one current account (also enforced by a partial unique index). From M11: at most one draft changeset
  (likewise).
