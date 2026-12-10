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
-- One scan of listens_track groups the range's plays per track and credit in index order (credit_id follows
-- track_id), then per track: its plays and time, and its credit, the one with the most plays (a tie: the lowest id,
-- the credit first created). The vote is one MAX over plays * 2^32 - credit_id, so more plays win, then the lower id;
-- exact while a track has fewer than 2^31 plays in the range and credit ids stay below 2^32 (one listener's history
-- is orders of magnitude below both). A track is charted unless it or its primary artist is hidden (ADR-0012). Each
-- entry of the page comes with one row per credited artist in credit order, hidden ones included (the service
-- filters for guests).
WITH per_credit AS (
  SELECT pl.track_id, pl.credit_id, COUNT(*) AS plays, COALESCE(SUM(pl.duration_ms), 0) AS ms
  FROM listens pl
  WHERE pl.account_id = @account_id AND pl.local_ts >= @start AND pl.local_ts < @end AND pl.excluded = 0
  GROUP BY pl.track_id, pl.credit_id
), per_track AS (
  SELECT pc.track_id, SUM(pc.plays) AS plays, SUM(pc.ms) AS ms,
         MAX(pc.plays) * 4294967296 - MAX(pc.plays * 4294967296 - pc.credit_id) AS credit_id
  FROM per_credit pc
  GROUP BY pc.track_id
), ranked AS (
  SELECT t.id, t.title, t.artist_id, a.name AS artist_name, p.credit_id, CAST(p.plays AS INTEGER) AS plays,
         CAST(p.ms AS INTEGER) AS ms,
         CAST(RANK() OVER (ORDER BY p.plays DESC) AS INTEGER) AS position, COUNT(*) OVER () AS total
  FROM per_track p
  JOIN tracks t ON t.id = p.track_id
  JOIN artists a ON a.id = t.artist_id
  WHERE t.visibility = 0 AND a.visibility = 0
), page AS (
  SELECT id, title, artist_id, artist_name, credit_id, plays, ms, position, total FROM ranked
  ORDER BY position, title, id
  LIMIT @lim OFFSET @off
)
SELECT pg.id, pg.title, pg.artist_id, pg.artist_name, pg.plays, pg.ms, pg.position, pg.total,
       ca.artist_id AS credit_artist_id, cr.name AS credit_artist_name, cr.visibility AS credit_artist_visibility
FROM page pg
LEFT JOIN credit_artists ca ON ca.credit_id = pg.credit_id
LEFT JOIN artists cr ON cr.id = ca.artist_id
ORDER BY pg.position, pg.title, pg.id, ca.position;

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
-- One row per local day with counted listens. A GROUP BY on the day sorts every listen in the range (over budget at
-- 1M, ADR-0013), so the query walks the days instead: from the range's first listen, each step seeks the first
-- listen of a later day, so a gap of years costs one seek, then counts each day's slice of listens_stats in index
-- order. The day floors (timeframe.DayOf): local_ts is negative in 1970-01-01's first hours west of UTC, and SQLite's
-- % keeps the dividend's sign, so a day starts at ts - ((ts % 86400) + 86400) % 86400.
WITH RECURSIVE firsts AS (
    SELECT MIN(f.local_ts) AS ts FROM listens f
    WHERE f.account_id = @account_id AND f.local_ts >= @start AND f.local_ts < @end
    UNION ALL
    SELECT (SELECT MIN(n.local_ts) FROM listens n
            WHERE n.account_id = @account_id
              AND n.local_ts >= firsts.ts - ((firsts.ts % 86400) + 86400) % 86400 + 86400 AND n.local_ts < @end)
    FROM firsts WHERE firsts.ts IS NOT NULL
),
days AS (
    SELECT firsts.ts - ((firsts.ts % 86400) + 86400) % 86400 AS s FROM firsts WHERE firsts.ts IS NOT NULL
),
counted AS (
    SELECT days.s,
           (SELECT COUNT(*) FROM listens c
            WHERE c.account_id = @account_id AND c.local_ts >= MAX(@start, days.s) AND c.local_ts < MIN(@end, days.s + 86400)
              AND c.excluded = 0) AS plays,
           (SELECT COALESCE(SUM(d.duration_ms), 0) FROM listens d
            WHERE d.account_id = @account_id AND d.local_ts >= MAX(@start, days.s) AND d.local_ts < MIN(@end, days.s + 86400)
              AND d.excluded = 0) AS ms
    FROM days
)
SELECT CAST(counted.s / 86400 AS INTEGER) AS day, CAST(counted.plays AS INTEGER) AS plays, CAST(counted.ms AS INTEGER) AS ms
FROM counted
WHERE counted.plays > 0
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
