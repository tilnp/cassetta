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

-- name: TrackByKey :one
SELECT t.id, t.title, t.title_locked
FROM track_keys k JOIN tracks t ON t.id = k.track_id
WHERE k.scope_artist_id = ? AND k.key = ?;

-- name: CreateTrack :one
INSERT INTO tracks (artist_id, title, created_at) VALUES (?, ?, ?) RETURNING id;

-- name: AddTrackKey :exec
INSERT INTO track_keys (scope_artist_id, key, track_id) VALUES (?, ?, ?);

-- name: ReleaseByKey :one
SELECT r.id, r.title, r.title_locked, r.is_compilation
FROM release_keys k JOIN releases r ON r.id = k.release_id
WHERE k.scope_artist_id = ? AND k.key = ?;

-- name: CreateRelease :one
INSERT INTO releases (artist_id, title, is_compilation, created_at) VALUES (?, ?, ?, ?) RETURNING id;

-- name: AddReleaseKey :exec
INSERT INTO release_keys (scope_artist_id, key, release_id) VALUES (?, ?, ?);

-- name: SetCompilation :execrows
UPDATE releases SET is_compilation = sqlc.arg(is_compilation)
WHERE id = sqlc.arg(id) AND is_compilation != sqlc.arg(is_compilation);

-- name: AddMBID :exec
INSERT INTO entity_mbids (kind, entity_id, mbid) VALUES (?, ?, ?)
ON CONFLICT (kind, entity_id, mbid) DO NOTHING;
