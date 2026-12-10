-- name: TopArtists :many
-- Per credit first (listens_credit covers it), then the credited artists: a play counts for each (ADR-0008).
WITH per_credit AS (
  SELECT credit_id, COUNT(*) AS plays, COALESCE(SUM(duration_ms), 0) AS ms
  FROM listens
  WHERE account_id = @account_id AND local_ts >= @start AND local_ts < @end AND excluded = 0
  GROUP BY credit_id
), per_artist AS (
  SELECT ca.artist_id, SUM(pc.plays) AS plays, SUM(pc.ms) AS ms
  FROM per_credit pc JOIN credit_artists ca ON ca.credit_id = pc.credit_id
  GROUP BY ca.artist_id
), ranked AS (
  SELECT a.id, a.name, CAST(p.plays AS INTEGER) AS plays, CAST(p.ms AS INTEGER) AS ms,
         CAST(RANK() OVER (ORDER BY p.plays DESC) AS INTEGER) AS position, COUNT(*) OVER () AS total
  FROM per_artist p JOIN artists a ON a.id = p.artist_id
  WHERE a.visibility = 0
)
SELECT id, name, plays, ms, position, total FROM ranked
ORDER BY position, name, id
LIMIT @lim OFFSET @off;

-- name: CountTopArtists :one
-- The chart's length, for a page past its end.
WITH per_credit AS (
  SELECT DISTINCT credit_id
  FROM listens
  WHERE account_id = @account_id AND local_ts >= @start AND local_ts < @end AND excluded = 0
)
SELECT COUNT(DISTINCT ca.artist_id)
FROM per_credit pc
JOIN credit_artists ca ON ca.credit_id = pc.credit_id
JOIN artists a ON a.id = ca.artist_id
WHERE a.visibility = 0;
