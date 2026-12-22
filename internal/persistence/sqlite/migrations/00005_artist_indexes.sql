-- +goose Up
-- What names an artist, by index. An album artist's name is recounted from its releases' listens, and an artist left
-- without listens is deleted once nothing names it: without these, each such artist read every release, track and
-- credit, so an export or a sync with many of them took quadratic time (ADR-0018).
CREATE INDEX releases_artist ON releases(artist_id);
CREATE INDEX tracks_artist ON tracks(artist_id);
CREATE INDEX credits_primary_artist ON credits(primary_artist_id);

-- +goose Down
DROP INDEX credits_primary_artist;
DROP INDEX tracks_artist;
DROP INDEX releases_artist;
