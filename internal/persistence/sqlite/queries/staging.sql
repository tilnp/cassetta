-- name: StageListen :exec
INSERT INTO staging_listens (run_id, listened_at, recording_msid, inserted_at, artist_name, track_name, release_name,
  release_artist_name, artist_names, release_group_mbid, duration_ms, recording_mbid, release_mbid, caa_release_mbid,
  artist_mbids, mb_artists)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (run_id, listened_at, recording_msid) DO UPDATE SET
  inserted_at = excluded.inserted_at, artist_name = excluded.artist_name, track_name = excluded.track_name,
  release_name = excluded.release_name, release_artist_name = excluded.release_artist_name,
  artist_names = excluded.artist_names, release_group_mbid = excluded.release_group_mbid,
  duration_ms = excluded.duration_ms, recording_mbid = excluded.recording_mbid, release_mbid = excluded.release_mbid,
  caa_release_mbid = excluded.caa_release_mbid, artist_mbids = excluded.artist_mbids, mb_artists = excluded.mb_artists;

-- name: StagedListens :many
SELECT listened_at, recording_msid, inserted_at, artist_name, track_name, release_name, release_artist_name,
  artist_names, release_group_mbid, duration_ms, recording_mbid, release_mbid, caa_release_mbid, artist_mbids,
  mb_artists
FROM staging_listens
-- listened_at >= after_ts starts the unique index's range at the cursor; the OR skips what came before it.
WHERE run_id = sqlc.arg(run_id) AND listened_at >= sqlc.arg(after_ts)
  AND (listened_at > sqlc.arg(after_ts) OR recording_msid > sqlc.arg(after_msid))
ORDER BY listened_at, recording_msid LIMIT sqlc.arg(lim);

-- name: ClearStaging :exec
DELETE FROM staging_listens WHERE run_id = ?;

-- name: ClearStaleStaging :execrows
DELETE FROM staging_listens WHERE run_id NOT IN (SELECT id FROM sync_runs WHERE status = 'running');

-- name: RangeCounts :one
SELECT COUNT(*) AS in_range,
  CAST(COALESCE(SUM(NOT EXISTS (
    SELECT 1 FROM staging_listens s
    WHERE s.run_id = sqlc.arg(run_id) AND s.listened_at = l.listened_at AND s.recording_msid = l.recording_msid
  )), 0) AS INTEGER) AS unstaged
FROM listens l
WHERE l.account_id = sqlc.arg(account_id) AND l.listened_at >= sqlc.arg(from_ts) AND l.listened_at < sqlc.arg(to_ts);

-- name: VanishedListens :many
SELECT l.id FROM listens l
WHERE l.account_id = sqlc.arg(account_id) AND l.listened_at >= sqlc.arg(from_ts) AND l.listened_at < sqlc.arg(to_ts)
  AND NOT EXISTS (
    SELECT 1 FROM staging_listens s
    WHERE s.run_id = sqlc.arg(run_id) AND s.listened_at = l.listened_at AND s.recording_msid = l.recording_msid
  )
ORDER BY l.id;
