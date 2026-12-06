-- name: ArtistByKey :one
SELECT a.id, a.name, a.name_locked
FROM artist_keys k JOIN artists a ON a.id = k.artist_id
WHERE k.key = ?;

-- name: CreateArtist :one
INSERT INTO artists (name, created_at) VALUES (?, ?) RETURNING id;

-- name: AddArtistKey :exec
INSERT INTO artist_keys (key, artist_id) VALUES (?, ?);
