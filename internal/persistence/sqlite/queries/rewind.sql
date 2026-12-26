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
