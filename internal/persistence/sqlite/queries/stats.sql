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

-- name: TopTracks :many
-- listens_track covers the grouping. A track is charted unless it or its primary artist is hidden (ADR-0012).
WITH per_track AS (
  SELECT track_id, COUNT(*) AS plays, COALESCE(SUM(duration_ms), 0) AS ms
  FROM listens
  WHERE account_id = @account_id AND local_ts >= @start AND local_ts < @end AND excluded = 0
  GROUP BY track_id
), ranked AS (
  SELECT t.id, t.title, t.artist_id, a.name AS artist_name, CAST(p.plays AS INTEGER) AS plays,
         CAST(p.ms AS INTEGER) AS ms,
         CAST(RANK() OVER (ORDER BY p.plays DESC) AS INTEGER) AS position, COUNT(*) OVER () AS total
  FROM per_track p
  JOIN tracks t ON t.id = p.track_id
  JOIN artists a ON a.id = t.artist_id
  WHERE t.visibility = 0 AND a.visibility = 0
)
SELECT id, title, artist_id, artist_name, plays, ms, position, total FROM ranked
ORDER BY position, title, id
LIMIT @lim OFFSET @off;

-- name: CountTopTracks :one
WITH per_track AS (
  SELECT DISTINCT track_id
  FROM listens
  WHERE account_id = @account_id AND local_ts >= @start AND local_ts < @end AND excluded = 0
)
SELECT COUNT(*)
FROM per_track p
JOIN tracks t ON t.id = p.track_id
JOIN artists a ON a.id = t.artist_id
WHERE t.visibility = 0 AND a.visibility = 0;

-- name: TopReleases :many
-- listens_release covers the grouping; listens without a release don't count. A release is charted unless it or
-- its album artist is hidden (ADR-0012).
WITH per_release AS (
  SELECT release_id, COUNT(*) AS plays, COALESCE(SUM(duration_ms), 0) AS ms
  FROM listens
  WHERE account_id = @account_id AND release_id IS NOT NULL AND local_ts >= @start AND local_ts < @end
    AND excluded = 0
  GROUP BY release_id
), ranked AS (
  SELECT r.id, r.title, r.artist_id, a.name AS artist_name, r.is_compilation, CAST(p.plays AS INTEGER) AS plays,
         CAST(p.ms AS INTEGER) AS ms,
         CAST(RANK() OVER (ORDER BY p.plays DESC) AS INTEGER) AS position, COUNT(*) OVER () AS total
  FROM per_release p
  JOIN releases r ON r.id = p.release_id
  JOIN artists a ON a.id = r.artist_id
  WHERE r.visibility = 0 AND a.visibility = 0
)
SELECT id, title, artist_id, artist_name, is_compilation, plays, ms, position, total FROM ranked
ORDER BY position, title, id
LIMIT @lim OFFSET @off;

-- name: CountTopReleases :one
WITH per_release AS (
  SELECT DISTINCT release_id
  FROM listens
  WHERE account_id = @account_id AND release_id IS NOT NULL AND local_ts >= @start AND local_ts < @end
    AND excluded = 0
)
SELECT COUNT(*)
FROM per_release p
JOIN releases r ON r.id = p.release_id
JOIN artists a ON a.id = r.artist_id
WHERE r.visibility = 0 AND a.visibility = 0;

-- name: Heatmap :many
-- One row per local day with counted listens. The day floors (timeframe.DayOf): local_ts is negative in 1970-01-01's
-- first hours west of UTC, and SQLite's / truncates toward zero. listens_stats covers the range scan.
SELECT CAST(CASE WHEN local_ts >= 0 THEN local_ts / 86400 ELSE (local_ts - 86399) / 86400 END AS INTEGER) AS day,
       COUNT(*) AS plays, CAST(COALESCE(SUM(duration_ms), 0) AS INTEGER) AS ms
FROM listens
WHERE account_id = @account_id AND local_ts >= @start AND local_ts < @end AND excluded = 0
GROUP BY day
ORDER BY day;

-- name: Totals :one
-- Plays and listening time over listens_stats; each distinct count groups over its covering index first, then counts
-- every entity (the admin's count) and the charted ones (a guest's: not hidden, nor filed under a hidden artist,
-- ADR-0012). Excluded entities have no counted listens (excluded bit 2).
WITH base AS (
  SELECT COUNT(*) AS plays, COALESCE(SUM(duration_ms), 0) AS ms
  FROM listens l
  WHERE l.account_id = @account_id AND l.local_ts >= @start AND l.local_ts < @end AND l.excluded = 0
), tr AS (
  SELECT COUNT(*) AS all_n, COALESCE(SUM(t.visibility = 0 AND a.visibility = 0), 0) AS shown_n
  FROM (
    SELECT l.track_id FROM listens l
    WHERE l.account_id = @account_id AND l.local_ts >= @start AND l.local_ts < @end AND l.excluded = 0
    GROUP BY l.track_id
  ) p
  JOIN tracks t ON t.id = p.track_id
  JOIN artists a ON a.id = t.artist_id
), re AS (
  SELECT COUNT(*) AS all_n, COALESCE(SUM(r.visibility = 0 AND a.visibility = 0), 0) AS shown_n
  FROM (
    SELECT l.release_id FROM listens l
    WHERE l.account_id = @account_id AND l.release_id IS NOT NULL AND l.local_ts >= @start AND l.local_ts < @end
      AND l.excluded = 0
    GROUP BY l.release_id
  ) p
  JOIN releases r ON r.id = p.release_id
  JOIN artists a ON a.id = r.artist_id
), ar AS (
  SELECT COUNT(DISTINCT ca.artist_id) AS all_n,
         COUNT(DISTINCT CASE WHEN a.visibility = 0 THEN ca.artist_id END) AS shown_n
  FROM (
    SELECT l.credit_id FROM listens l
    WHERE l.account_id = @account_id AND l.local_ts >= @start AND l.local_ts < @end AND l.excluded = 0
    GROUP BY l.credit_id
  ) p
  JOIN credit_artists ca ON ca.credit_id = p.credit_id
  JOIN artists a ON a.id = ca.artist_id
)
SELECT CAST(base.plays AS INTEGER) AS plays, CAST(base.ms AS INTEGER) AS ms,
       CAST(ar.all_n AS INTEGER) AS artists, CAST(ar.shown_n AS INTEGER) AS shown_artists,
       CAST(re.all_n AS INTEGER) AS releases, CAST(re.shown_n AS INTEGER) AS shown_releases,
       CAST(tr.all_n AS INTEGER) AS tracks, CAST(tr.shown_n AS INTEGER) AS shown_tracks
FROM base, tr, re, ar;
