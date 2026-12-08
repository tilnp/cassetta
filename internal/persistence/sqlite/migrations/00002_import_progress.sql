-- +goose Up
-- M5 (ADR-0018): the listens an import's verify pass counted, so a running import reports its progress. NULL until
-- the verify pass is done.
ALTER TABLE import_jobs ADD COLUMN total INTEGER;

-- +goose Down
ALTER TABLE import_jobs DROP COLUMN total;
