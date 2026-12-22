-- A name is an entity's winning spelling (ADR-0010): the most played, then the one heard first, then the bytewise
-- smallest (BINARY, as Go compares strings). One row comes back, and the sort is in a temp file, not in memory
-- (ADR-0018): an entity can have hundreds of thousands of spellings. Spellings count the listens of every account:
-- account_id IN (SELECT id FROM accounts) lets the per-entity index lead. CROSS JOIN fixes the join order (SQLite's
-- documented use of it): without planner statistics, so during a database's first import, SQLite would lead with every
-- listen of the account.

-- name: WinningTrackSpelling :one
SELECT track_name AS spelling
FROM listens
WHERE account_id IN (SELECT id FROM accounts) AND track_id = ?
GROUP BY track_name
ORDER BY count(*) DESC, min(listened_at), track_name
LIMIT 1;

-- name: WinningReleaseSpelling :one
SELECT CAST(release_name AS TEXT) AS spelling
FROM listens
WHERE account_id IN (SELECT id FROM accounts) AND release_id = ? AND release_name IS NOT NULL
GROUP BY release_name
ORDER BY count(*) DESC, min(listened_at), release_name
LIMIT 1;

-- name: WinningCreditedName :one
SELECT ca.credited_name AS spelling
FROM credit_artists ca
CROSS JOIN listens l ON l.account_id IN (SELECT id FROM accounts) AND l.credit_id = ca.credit_id
WHERE ca.artist_id = ?
GROUP BY ca.credited_name
ORDER BY count(*) DESC, min(l.listened_at), ca.credited_name
LIMIT 1;

-- The album artist's names are what the credit split makes of the release artist strings (cassetta_album_artist, the Go
-- split itself). It is slow on long strings, so it runs once per distinct one: LIMIT -1 (no limit) keeps SQLite from
-- merging the subquery into the outer query, which would call it again for each use of name.

-- name: WinningAlbumArtist :one
SELECT CAST(named.name AS TEXT) AS spelling
FROM (
  SELECT cassetta_album_artist(strings.raw, CAST(sqlc.arg(rules) AS TEXT)) AS name, strings.plays, strings.first_heard
  FROM (
    SELECT l.release_artist_name AS raw, count(*) AS plays, min(l.listened_at) AS first_heard
    FROM releases r
    CROSS JOIN listens l ON l.account_id IN (SELECT id FROM accounts) AND l.release_id = r.id
    WHERE r.artist_id = sqlc.arg(artist_id) AND l.release_artist_name IS NOT NULL
    GROUP BY l.release_artist_name
  ) AS strings
  LIMIT -1
) AS named
WHERE named.name IS NOT NULL
GROUP BY named.name
ORDER BY sum(named.plays) DESC, min(named.first_heard), named.name
LIMIT 1;

-- name: ArtistIsCredited :one
SELECT EXISTS (
  SELECT 1 FROM credit_artists ca
  CROSS JOIN listens l ON l.account_id IN (SELECT id FROM accounts) AND l.credit_id = ca.credit_id
  WHERE ca.artist_id = ?
);

-- name: SetArtistName :execrows
UPDATE artists SET name = sqlc.arg(name) WHERE id = sqlc.arg(id) AND name_locked = 0 AND name != sqlc.arg(name);

-- name: SetTrackTitle :execrows
UPDATE tracks SET title = sqlc.arg(title) WHERE id = sqlc.arg(id) AND title_locked = 0 AND title != sqlc.arg(title);

-- name: SetReleaseTitle :execrows
UPDATE releases SET title = sqlc.arg(title) WHERE id = sqlc.arg(id) AND title_locked = 0 AND title != sqlc.arg(title);

-- name: CreditArtistNames :many
SELECT artist_id, credited_name FROM credit_artists WHERE credit_id = ? ORDER BY position;

-- name: ReleaseArtist :one
SELECT artist_id FROM releases WHERE id = ?;
