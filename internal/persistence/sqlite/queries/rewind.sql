-- name: RewindCredits :many
SELECT credit_id, artist_id FROM credit_artists ORDER BY credit_id, position;

-- name: HiddenArtistIDs :many
SELECT id FROM artists WHERE visibility <> 0;

-- name: HiddenReleaseIDs :many
-- A release filed under a hidden artist is hidden with it (ADR-0012).
SELECT r.id FROM releases r JOIN artists a ON a.id = r.artist_id WHERE r.visibility <> 0 OR a.visibility <> 0;

-- name: HiddenTrackIDs :many
SELECT t.id FROM tracks t JOIN artists a ON a.id = t.artist_id WHERE t.visibility <> 0 OR a.visibility <> 0;

-- name: ArtistsByID :many
SELECT id, name FROM artists WHERE id IN (sqlc.slice('ids'));

-- name: ReleasesByID :many
SELECT r.id, r.title, r.is_compilation, r.artist_id, a.name AS artist_name
FROM releases r JOIN artists a ON a.id = r.artist_id
WHERE r.id IN (sqlc.slice('ids'));

-- name: TracksByID :many
SELECT t.id, t.title, t.artist_id, a.name AS artist_name
FROM tracks t JOIN artists a ON a.id = t.artist_id
WHERE t.id IN (sqlc.slice('ids'));
