-- +goose Up
-- Which cover belongs to what (ADR-0022): derived from the listens and recomputed as a whole. No row: no cover. All
-- owned rows (ADR-0003): a cover goes with its entity, and with the release it comes from.
CREATE TABLE release_covers (
  release_id INTEGER PRIMARY KEY REFERENCES releases ON DELETE CASCADE,
  mbid       TEXT    NOT NULL
);
CREATE TABLE track_covers (
  track_id   INTEGER PRIMARY KEY REFERENCES tracks ON DELETE CASCADE,
  release_id INTEGER NOT NULL REFERENCES release_covers ON DELETE CASCADE
);
CREATE INDEX track_covers_release ON track_covers(release_id);
CREATE TABLE artist_covers (
  artist_id  INTEGER PRIMARY KEY REFERENCES artists ON DELETE CASCADE,
  release_id INTEGER NOT NULL REFERENCES release_covers ON DELETE CASCADE
);
CREATE INDEX artist_covers_release ON artist_covers(release_id);

-- +goose Down
DROP TABLE artist_covers;
DROP TABLE track_covers;
DROP TABLE release_covers;
