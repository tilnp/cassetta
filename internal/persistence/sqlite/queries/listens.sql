-- name: FindListen :one
SELECT id, recording_mbid, release_mbid, caa_release_mbid, artist_mbids, mb_artists
FROM listens
WHERE account_id = ? AND listened_at = ? AND recording_msid = ?;

-- name: InsertListen :one
INSERT INTO listens (
  account_id, listened_at, recording_msid, inserted_at, artist_name, track_name, release_name, release_artist_name,
  artist_names, release_group_mbid, duration_ms, origin,
  recording_mbid, release_mbid, caa_release_mbid, artist_mbids, mb_artists,
  local_ts, track_id, release_id, credit_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: CreditOverrides :many
SELECT raw_name, names FROM credit_split_overrides;

-- name: ListenSubmitted :one
SELECT artist_name, track_name, release_name, release_artist_name, artist_names, release_group_mbid,
       track_id, release_id, credit_id
FROM listens WHERE id = ?;

-- name: Reresolve :exec
UPDATE listens SET
  recording_mbid = ?, release_mbid = ?, caa_release_mbid = ?, artist_mbids = ?, mb_artists = ?,
  track_id = ?, release_id = ?, credit_id = ?
WHERE id = ?;

-- ADR-0012: bit 2 of excluded follows the visibility of the listen's track, release and credited artists. Only
-- rows whose bit changes are written: excluded is in every covering index. @ids is a JSON array of listen ids.

-- name: SetExcludedByEntity :exec
UPDATE listens SET excluded = excluded | 2
WHERE listens.id IN (SELECT value FROM json_each(@ids)) AND (excluded & 2) = 0 AND (
  EXISTS (SELECT 1 FROM tracks t WHERE t.id = listens.track_id AND t.visibility = 2)
  OR EXISTS (SELECT 1 FROM releases r WHERE r.id = listens.release_id AND r.visibility = 2)
  OR EXISTS (SELECT 1 FROM credit_artists ca JOIN artists a ON a.id = ca.artist_id
             WHERE ca.credit_id = listens.credit_id AND a.visibility = 2));

-- name: ClearExcludedByEntity :exec
UPDATE listens SET excluded = excluded & 1
WHERE listens.id IN (SELECT value FROM json_each(@ids)) AND (excluded & 2) = 2 AND NOT (
  EXISTS (SELECT 1 FROM tracks t WHERE t.id = listens.track_id AND t.visibility = 2)
  OR EXISTS (SELECT 1 FROM releases r WHERE r.id = listens.release_id AND r.visibility = 2)
  OR EXISTS (SELECT 1 FROM credit_artists ca JOIN artists a ON a.id = ca.artist_id
             WHERE ca.credit_id = listens.credit_id AND a.visibility = 2));

-- name: ReleaseInputs :many
SELECT DISTINCT artist_name, artist_names, track_name, release_name, release_artist_name, mb_artists
FROM listens
WHERE account_id IN (SELECT id FROM accounts) AND release_id = ?
ORDER BY artist_name, artist_names, track_name, release_name, release_artist_name, mb_artists;

-- name: ListenTimes :many
SELECT id, listened_at, local_ts FROM listens WHERE id > ? ORDER BY id LIMIT ?;

-- name: SetLocalTS :exec
UPDATE listens SET local_ts = ? WHERE id = ?;

-- name: DeleteListen :one
DELETE FROM listens WHERE id = ? RETURNING track_id, release_id, credit_id;
