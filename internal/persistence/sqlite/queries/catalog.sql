-- name: ArtistByKey :one
SELECT a.id, a.name, a.name_locked
FROM artist_keys k JOIN artists a ON a.id = k.artist_id
WHERE k.key = ?;

-- name: CreateArtist :one
INSERT INTO artists (name, created_at) VALUES (?, ?) RETURNING id;

-- name: AddArtistKey :exec
INSERT INTO artist_keys (key, artist_id) VALUES (?, ?);

-- name: CreditByIdentity :one
SELECT id FROM credits
WHERE raw_name = ? AND artist_names = ? AND mb_artists = ? AND title_feats = ?;

-- name: CreateCredit :one
INSERT INTO credits (raw_name, artist_names, mb_artists, title_feats, primary_artist_id, display_name, mb_match)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: AddCreditArtist :exec
INSERT INTO credit_artists (credit_id, position, artist_id, credited_name, mbid) VALUES (?, ?, ?, ?, ?);
