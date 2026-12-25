-- ADR-0022: which cover belongs to what. What they are chosen from is read in covers.go, row by row.

-- name: SetReleaseCover :exec
-- An update, not a replacement: that would delete the row, and the covers of tracks and artists with it (CASCADE).
INSERT INTO release_covers (release_id, mbid) VALUES (@release_id, @mbid)
ON CONFLICT (release_id) DO UPDATE SET mbid = excluded.mbid;

-- name: DeleteReleaseCover :exec
DELETE FROM release_covers WHERE release_id = @release_id;

-- name: SetTrackCover :exec
INSERT INTO track_covers (track_id, release_id) VALUES (@track_id, @release_id)
ON CONFLICT (track_id) DO UPDATE SET release_id = excluded.release_id;

-- name: DeleteTrackCover :exec
DELETE FROM track_covers WHERE track_id = @track_id;

-- name: SetArtistCover :exec
INSERT INTO artist_covers (artist_id, release_id) VALUES (@artist_id, @release_id)
ON CONFLICT (artist_id) DO UPDATE SET release_id = excluded.release_id;

-- name: DeleteArtistCover :exec
DELETE FROM artist_covers WHERE artist_id = @artist_id;

-- A chart page's covers. The source album's visibility is read as it is now: the covers are computed after it changes.

-- name: ReleaseCoversOf :many
SELECT release_id AS id, mbid FROM release_covers WHERE release_id IN (sqlc.slice('ids'));

-- name: TrackCoversOf :many
SELECT t.track_id AS id, c.mbid
FROM track_covers t
JOIN release_covers c ON c.release_id = t.release_id
JOIN releases r ON r.id = t.release_id
JOIN artists a ON a.id = r.artist_id
WHERE t.track_id IN (sqlc.slice('ids')) AND r.visibility = 0 AND a.visibility = 0;

-- name: ArtistCoversOf :many
SELECT t.artist_id AS id, c.mbid
FROM artist_covers t
JOIN release_covers c ON c.release_id = t.release_id
JOIN releases r ON r.id = t.release_id
JOIN artists a ON a.id = r.artist_id
WHERE t.artist_id IN (sqlc.slice('ids')) AND r.visibility = 0 AND a.visibility = 0;

-- One entity's cover, for the address that asks for it: from the same albums as in a chart. hidden is whether the entity,
-- or the artist it is filed under, is hidden or excluded as it is now.

-- name: ReleaseCover :one
SELECT c.mbid, CAST(r.visibility != 0 OR a.visibility != 0 AS BOOLEAN) AS hidden
FROM release_covers c
JOIN releases r ON r.id = c.release_id
JOIN artists a ON a.id = r.artist_id
WHERE c.release_id = @id;

-- name: TrackCover :one
SELECT c.mbid, CAST(x.visibility != 0 OR xa.visibility != 0 AS BOOLEAN) AS hidden
FROM track_covers t
JOIN release_covers c ON c.release_id = t.release_id
JOIN releases r ON r.id = t.release_id
JOIN artists a ON a.id = r.artist_id
JOIN tracks x ON x.id = t.track_id
JOIN artists xa ON xa.id = x.artist_id
WHERE t.track_id = @id AND r.visibility = 0 AND a.visibility = 0;

-- name: ArtistCover :one
SELECT c.mbid, CAST(x.visibility != 0 AS BOOLEAN) AS hidden
FROM artist_covers t
JOIN release_covers c ON c.release_id = t.release_id
JOIN releases r ON r.id = t.release_id
JOIN artists a ON a.id = r.artist_id
JOIN artists x ON x.id = t.artist_id
WHERE t.artist_id = @id AND r.visibility = 0 AND a.visibility = 0;
