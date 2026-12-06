-- Orphan cleanup (ADR-0016, ADR-0017) and the MBID refresh. "Used" counts the listens of every account: a dormant
-- account keeps its catalog. account_id IN (SELECT id FROM accounts) lets the per-entity index lead.

-- name: CreditUsed :one
SELECT EXISTS (SELECT 1 FROM listens WHERE account_id IN (SELECT id FROM accounts) AND credit_id = ?);

-- name: TrackUsed :one
SELECT EXISTS (SELECT 1 FROM listens WHERE account_id IN (SELECT id FROM accounts) AND track_id = ?);

-- name: ReleaseUsed :one
SELECT EXISTS (SELECT 1 FROM listens WHERE account_id IN (SELECT id FROM accounts) AND release_id = ?);

-- An artist is used while it is credited, owns a track or release, or scopes a key: a key scoped under it after a
-- merge still routes its listens.
-- name: ArtistUsed :one
SELECT EXISTS (SELECT 1 FROM credit_artists WHERE credit_artists.artist_id = sqlc.arg(id))
    OR EXISTS (SELECT 1 FROM credits WHERE primary_artist_id = sqlc.arg(id))
    OR EXISTS (SELECT 1 FROM tracks WHERE tracks.artist_id = sqlc.arg(id))
    OR EXISTS (SELECT 1 FROM releases WHERE releases.artist_id = sqlc.arg(id))
    OR EXISTS (SELECT 1 FROM track_keys WHERE scope_artist_id = sqlc.arg(id))
    OR EXISTS (SELECT 1 FROM release_keys WHERE scope_artist_id = sqlc.arg(id));

-- name: CreditArtistIDs :many
SELECT artist_id FROM credit_artists WHERE credit_id = ? ORDER BY position;

-- name: TrackArtistIDs :many
SELECT artist_id FROM tracks WHERE id = sqlc.arg(id)
UNION SELECT scope_artist_id FROM track_keys WHERE track_id = sqlc.arg(id);

-- name: ReleaseArtistIDs :many
SELECT artist_id FROM releases WHERE id = sqlc.arg(id)
UNION SELECT scope_artist_id FROM release_keys WHERE release_id = sqlc.arg(id);

-- name: DeleteCredit :exec
DELETE FROM credits WHERE id = ?;

-- name: DeleteTrack :exec
DELETE FROM tracks WHERE id = ?;

-- name: DeleteRelease :exec
DELETE FROM releases WHERE id = ?;

-- name: DeleteArtist :exec
DELETE FROM artists WHERE id = ?;

-- name: DeleteMBIDs :exec
DELETE FROM entity_mbids WHERE kind = ? AND entity_id = ?;

-- The MBID refresh keeps the MBIDs a source still carries (docs/schema.md, entity_mbids).
-- name: RefreshTrackMBIDs :exec
DELETE FROM entity_mbids WHERE kind = 'track' AND entity_id = sqlc.arg(id) AND mbid NOT IN (
  SELECT recording_mbid FROM listens
  WHERE account_id IN (SELECT id FROM accounts) AND track_id = sqlc.arg(id) AND recording_mbid IS NOT NULL
);

-- name: RefreshReleaseMBIDs :exec
DELETE FROM entity_mbids WHERE kind = 'release' AND entity_id = sqlc.arg(id) AND mbid NOT IN (
  SELECT release_group_mbid FROM listens
  WHERE account_id IN (SELECT id FROM accounts) AND release_id = sqlc.arg(id) AND release_group_mbid IS NOT NULL
);

-- name: RefreshArtistMBIDs :exec
DELETE FROM entity_mbids WHERE kind = 'artist' AND entity_id = sqlc.arg(id) AND mbid NOT IN (
  SELECT mbid FROM credit_artists WHERE credit_artists.artist_id = sqlc.arg(id) AND mbid IS NOT NULL
);
