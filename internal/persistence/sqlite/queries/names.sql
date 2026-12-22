-- A name is an entity's winning spelling (ADR-0010): the most played, then the one heard first, then the bytewise
-- smallest (BINARY, as Go compares strings). One row comes back, and the sort is in a temp file, not in memory
-- (ADR-0018): an entity can have hundreds of thousands of spellings. Spellings count the listens of every account:
-- account_id IN (SELECT id FROM accounts) lets the per-entity index lead.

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
JOIN listens l ON l.account_id IN (SELECT id FROM accounts) AND l.credit_id = ca.credit_id
WHERE ca.artist_id = ?
GROUP BY ca.credited_name
ORDER BY count(*) DESC, min(l.listened_at), ca.credited_name
LIMIT 1;

-- name: AlbumArtistSpellings :many
SELECT CAST(l.release_artist_name AS TEXT) AS spelling, count(*) AS plays,
       CAST(min(l.listened_at) AS INTEGER) AS first_heard
FROM releases r
JOIN listens l ON l.account_id IN (SELECT id FROM accounts) AND l.release_id = r.id
WHERE r.artist_id = ? AND l.release_artist_name IS NOT NULL
GROUP BY l.release_artist_name;

-- name: ArtistIsCredited :one
SELECT EXISTS (
  SELECT 1 FROM credit_artists ca
  JOIN listens l ON l.account_id IN (SELECT id FROM accounts) AND l.credit_id = ca.credit_id
  WHERE ca.artist_id = ?
);

-- name: SetArtistName :exec
UPDATE artists SET name = sqlc.arg(name) WHERE id = sqlc.arg(id) AND name_locked = 0 AND name != sqlc.arg(name);

-- name: SetTrackTitle :exec
UPDATE tracks SET title = sqlc.arg(title) WHERE id = sqlc.arg(id) AND title_locked = 0 AND title != sqlc.arg(title);

-- name: SetReleaseTitle :exec
UPDATE releases SET title = sqlc.arg(title) WHERE id = sqlc.arg(id) AND title_locked = 0 AND title != sqlc.arg(title);

-- name: CreditArtistNames :many
SELECT artist_id, credited_name FROM credit_artists WHERE credit_id = ? ORDER BY position;

-- name: ReleaseArtist :one
SELECT artist_id FROM releases WHERE id = ?;
