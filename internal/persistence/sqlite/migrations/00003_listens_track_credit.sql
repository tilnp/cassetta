-- +goose Up
-- M7 (ADR-0012 amendment, ADR-0013): a top track's credit is the credit with the most plays of the track in the
-- range. With credit_id right after track_id, the vote groups a track's plays per credit in index order: it reads
-- no listen's row and sorts no listen. The index still covers what it covered (top tracks, totals): every column is
-- there, and a range filters local_ts in the index.
DROP INDEX listens_track;
CREATE INDEX listens_track ON listens(account_id, track_id, credit_id, local_ts, excluded, duration_ms);

-- +goose Down
DROP INDEX listens_track;
CREATE INDEX listens_track ON listens(account_id, track_id, local_ts, excluded, duration_ms);
