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
