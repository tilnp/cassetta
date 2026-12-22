-- +goose Up
-- The derived values an import or a sync may have made stale, queued with its listens and recounted once at the end of
-- the job (ADR-0010, ADR-0018). A work queue, not a counter (ADR-0013): it is empty when no job runs. No foreign key:
-- the entity may be gone by then, and the recount then only drops the row.
CREATE TABLE stale_entities (
  what      TEXT    NOT NULL CHECK (what IN ('artist_name', 'track_title', 'release_title', 'is_compilation')),
  entity_id INTEGER NOT NULL,
  PRIMARY KEY (what, entity_id)
) WITHOUT ROWID;

-- +goose Down
DROP TABLE stale_entities;
