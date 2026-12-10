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
-- listens_track covers the grouping. A track is charted unless it or its primary artist is hidden (ADR-0012). No
-- window runs over every track (it sorted the whole chart twice, ADR-0013, M7): the page is the first rows by plays,
-- then title, then id, and each row's rank is derived from it. A page row with the page's top plays
-- shares the rank of every track with those plays: 1 + the tracks with more (ahead). Any other row's rank is the
-- offset + its RANK within the page, because the first track with its plays is on the page. Its credit comes from
-- TopTrackCredits, for this page's tracks only.
WITH per_track AS (
  SELECT pl.track_id, COUNT(*) AS plays, COALESCE(SUM(pl.duration_ms), 0) AS ms
  FROM listens pl
  WHERE pl.account_id = @account_id AND pl.local_ts >= @start AND pl.local_ts < @end AND pl.excluded = 0
  GROUP BY pl.track_id
), shown AS (
  SELECT p.track_id AS id, p.plays, p.ms, t.title, t.artist_id
  FROM per_track p
  JOIN tracks t ON t.id = p.track_id
  JOIN artists a ON a.id = t.artist_id
  WHERE t.visibility = 0 AND a.visibility = 0
  LIMIT -1 -- no limit: keeps SQLite from flattening shown into each of its three uses
), page AS (
  SELECT s.id, s.title, s.artist_id, s.plays, s.ms FROM shown s
  ORDER BY s.plays DESC, s.title, s.id
  LIMIT @lim OFFSET @off
), bounds AS (
  SELECT MAX(pg.plays) AS top,
         (SELECT COUNT(*) FROM shown s WHERE s.plays > (SELECT MAX(p2.plays) FROM page p2)) AS ahead,
         (SELECT COUNT(*) FROM shown) AS total
  FROM page pg
)
SELECT pg.id, pg.title, pg.artist_id, a.name AS artist_name, CAST(pg.plays AS INTEGER) AS plays,
       CAST(pg.ms AS INTEGER) AS ms,
       CAST(CASE WHEN pg.plays = b.top THEN b.ahead + 1
                 ELSE CAST(@off AS INTEGER) + RANK() OVER (ORDER BY pg.plays DESC) END AS INTEGER) AS position,
       CAST(b.total AS INTEGER) AS total
FROM page pg
JOIN artists a ON a.id = pg.artist_id
CROSS JOIN bounds b
ORDER BY pg.plays DESC, pg.title, pg.id;

-- name: TopTrackCredits :many
-- The credit of each of a page's tracks, one row per credited artist in credit order, hidden ones included (the
-- service filters for guests): the credit with the most plays of the track in the range, then the one heard first
-- there, then the credit's identity in byte order, never its id, which a rebuild doesn't keep (ADR-0028). credit_id
-- follows track_id in listens_track (migration 00003), so a track's plays group per credit in index order and a
-- credit's first listen in the range is one seek. The parameters are numbered (?1 the account, ?2 the start, ?3 the
-- end): sqlc doesn't rewrite a named one inside a subquery of an ORDER BY, and binding them in a CTE instead cost
-- 9 ms at 1M.
WITH voted AS (
  SELECT t.id AS track_id,
         (SELECT v.credit_id
          FROM (SELECT l.credit_id, COUNT(*) AS plays
                FROM listens l
                WHERE l.account_id = ?1 AND l.track_id = t.id AND l.local_ts >= ?2
                  AND l.local_ts < ?3 AND l.excluded = 0
                GROUP BY l.credit_id) v
          JOIN credits c ON c.id = v.credit_id
          ORDER BY v.plays DESC,
                   (SELECT MIN(f.local_ts) FROM listens f
                    WHERE f.account_id = ?1 AND f.track_id = t.id AND f.credit_id = v.credit_id
                      AND f.local_ts >= ?2 AND f.local_ts < ?3 AND f.excluded = 0),
                   c.raw_name, c.artist_names, c.mb_artists, c.title_feats
          LIMIT 1) AS credit_id
  FROM tracks t
  WHERE t.id IN (sqlc.slice('ids'))
)
SELECT vt.track_id, ca.artist_id, ar.name AS artist_name, ar.visibility AS artist_visibility
FROM voted vt
JOIN credit_artists ca ON ca.credit_id = vt.credit_id
JOIN artists ar ON ar.id = ca.artist_id
ORDER BY vt.track_id, ca.position;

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
