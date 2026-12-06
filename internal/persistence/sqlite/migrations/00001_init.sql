-- Iteration-1 schema (docs/schema.md explains every table and column, the ADRs the reasons).

-- +goose Up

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
  name         TEXT    NOT NULL,
  name_locked  INTEGER NOT NULL DEFAULT 0 CHECK (name_locked IN (0, 1)),
  visibility   INTEGER NOT NULL DEFAULT 0 CHECK (visibility IN (0, 1, 2)),
  created_at   INTEGER NOT NULL
);
CREATE TABLE releases (
  id             INTEGER PRIMARY KEY,
  artist_id      INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,
  title          TEXT    NOT NULL,
  title_locked   INTEGER NOT NULL DEFAULT 0 CHECK (title_locked IN (0, 1)),
  is_compilation INTEGER NOT NULL DEFAULT 0 CHECK (is_compilation IN (0, 1)),
  visibility     INTEGER NOT NULL DEFAULT 0 CHECK (visibility IN (0, 1, 2)),
  created_at     INTEGER NOT NULL
);
CREATE TABLE tracks (
  id           INTEGER PRIMARY KEY,
  artist_id    INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,
  title        TEXT    NOT NULL,
  title_locked INTEGER NOT NULL DEFAULT 0 CHECK (title_locked IN (0, 1)),
  visibility   INTEGER NOT NULL DEFAULT 0 CHECK (visibility IN (0, 1, 2)),
  created_at   INTEGER NOT NULL
);

-- ADR-0007, ADR-0010: match keys, produced by keys.Version = settings.key_version. Merges move keys.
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

-- ADR-0007: MusicBrainz ids are attributes and a suggestion signal, never match keys. Polymorphic, so no FK.
CREATE TABLE entity_mbids (
  kind       TEXT    NOT NULL CHECK (kind IN ('artist', 'release', 'track')),
  entity_id  INTEGER NOT NULL,
  mbid       TEXT    NOT NULL,
  is_primary INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),
  PRIMARY KEY (kind, entity_id, mbid)
) WITHOUT ROWID;
CREATE INDEX entity_mbids_mbid ON entity_mbids(kind, mbid);

-- ADR-0008: credits. Identity = (raw string, both artist lists as received, title feats), JSON canonical.
CREATE TABLE credits (
  id                INTEGER PRIMARY KEY,
  raw_name          TEXT    NOT NULL,
  artist_names      TEXT    NOT NULL DEFAULT '',
  mb_artists        TEXT    NOT NULL DEFAULT '',
  title_feats       TEXT    NOT NULL DEFAULT '',
  primary_artist_id INTEGER NOT NULL REFERENCES artists ON DELETE RESTRICT,
  display_name      TEXT    NOT NULL,
  mb_match          TEXT    NOT NULL DEFAULT 'none'
                    CHECK (mb_match IN ('none', 'agrees', 'reordered', 'disagrees')),
  UNIQUE (raw_name, artist_names, mb_artists, title_feats)
);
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
CREATE TABLE credit_split_overrides (
  raw_name TEXT PRIMARY KEY,
  names    TEXT NOT NULL
);

-- ADR-0006: listens. UNIQUE(account_id, listened_at, recording_msid) mirrors ListenBrainz's own key.
CREATE TABLE listens (
  id                  INTEGER PRIMARY KEY,
  account_id          INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
  -- submitted: written once at insert, never rewritten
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
  origin              TEXT    NOT NULL CHECK (origin IN ('api', 'export')),
  -- LB mapping: only a sync may update these, then re-resolves (ADR-0017)
  recording_mbid      TEXT,
  release_mbid        TEXT,
  caa_release_mbid    TEXT,
  artist_mbids        TEXT,
  mb_artists          TEXT,
  -- derived
  local_ts            INTEGER NOT NULL,
  track_id            INTEGER NOT NULL REFERENCES tracks   ON DELETE RESTRICT,
  release_id          INTEGER          REFERENCES releases ON DELETE RESTRICT,
  credit_id           INTEGER NOT NULL REFERENCES credits  ON DELETE RESTRICT,
  excluded            INTEGER NOT NULL DEFAULT 0 CHECK (excluded BETWEEN 0 AND 3),
  UNIQUE (account_id, listened_at, recording_msid)
);
CREATE INDEX listens_stats   ON listens(account_id, local_ts, excluded, track_id, release_id, credit_id, duration_ms);
-- ADR-0013: covering per-entity indexes for long ranges and all-time top lists.
CREATE INDEX listens_track   ON listens(account_id, track_id,   local_ts, excluded, duration_ms);
CREATE INDEX listens_release ON listens(account_id, release_id, local_ts, excluded, duration_ms);
CREATE INDEX listens_credit  ON listens(account_id, credit_id,  local_ts, excluded, duration_ms);

-- JSON values. Never the LB username (that is accounts).
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- ADR-0015
CREATE TABLE sessions (
  token_hash   BLOB    PRIMARY KEY,
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER NOT NULL,
  last_seen_at INTEGER NOT NULL
) WITHOUT ROWID;

-- ADR-0017
CREATE TABLE sync_runs (
  id          INTEGER PRIMARY KEY,
  account_id  INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
  mode        TEXT    NOT NULL CHECK (mode IN ('incremental', 'full', 'range')),
  status      TEXT    NOT NULL CHECK (status IN ('running', 'ok', 'failed', 'skipped')),
  started_at  INTEGER NOT NULL,
  finished_at INTEGER,
  fetched     INTEGER NOT NULL DEFAULT 0,
  inserted    INTEGER NOT NULL DEFAULT 0,
  updated     INTEGER NOT NULL DEFAULT 0,
  vanished    INTEGER NOT NULL DEFAULT 0,
  rejected    TEXT,
  lb_count    INTEGER,
  local_count INTEGER,
  error       TEXT
);
-- A full or range sync stages the submitted and LB mapping columns, then swaps them in atomically.
CREATE TABLE staging_listens (
  run_id              INTEGER NOT NULL REFERENCES sync_runs ON DELETE CASCADE,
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
  UNIQUE (run_id, listened_at, recording_msid)
);

-- ADR-0018
CREATE TABLE import_jobs (
  id          INTEGER PRIMARY KEY,
  account_id  INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
  status      TEXT    NOT NULL CHECK (status IN ('queued', 'running', 'ok', 'failed')),
  bytes       INTEGER NOT NULL DEFAULT 0,
  listens     INTEGER NOT NULL DEFAULT 0,
  inserted    INTEGER NOT NULL DEFAULT 0,
  rejected    TEXT,
  error       TEXT,
  created_at  INTEGER NOT NULL,
  finished_at INTEGER
);

-- +goose Down
DROP TABLE import_jobs;
DROP TABLE staging_listens;
DROP TABLE sync_runs;
DROP TABLE sessions;
DROP TABLE settings;
DROP TABLE listens;
DROP TABLE credit_split_overrides;
DROP TABLE credit_artists;
DROP TABLE credits;
DROP TABLE entity_mbids;
DROP TABLE track_keys;
DROP TABLE release_keys;
DROP TABLE artist_keys;
DROP TABLE tracks;
DROP TABLE releases;
DROP TABLE artists;
DROP TABLE accounts;
