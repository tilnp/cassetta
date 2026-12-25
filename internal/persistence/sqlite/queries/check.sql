-- The invariants SQL checks by itself (docs/schema.md, Invariants), for `cassetta check`. Each lists the offending
-- ids. Set-based where a column has no index (tracks.artist_id, releases.artist_id, credits.primary_artist_id), so
-- no check probes a table once per row of another.

-- name: CreditsWithoutArtists :many
SELECT id FROM credits c WHERE NOT EXISTS (SELECT 1 FROM credit_artists ca WHERE ca.credit_id = c.id) ORDER BY id;

-- name: CreditPrimaryMismatches :many
SELECT id FROM credits c WHERE NOT EXISTS (
  SELECT 1 FROM credit_artists ca WHERE ca.credit_id = c.id AND ca.position = 0 AND ca.artist_id = c.primary_artist_id
) ORDER BY id;

-- name: MBIDOrphans :many
SELECT DISTINCT kind, entity_id FROM entity_mbids m WHERE NOT (
     (kind = 'artist' AND EXISTS (SELECT 1 FROM artists a WHERE a.id = m.entity_id))
  OR (kind = 'track' AND EXISTS (SELECT 1 FROM tracks t WHERE t.id = m.entity_id))
  OR (kind = 'release' AND EXISTS (SELECT 1 FROM releases r WHERE r.id = m.entity_id))
) ORDER BY kind, entity_id;

-- name: OrphanTracks :many
SELECT id FROM tracks t WHERE NOT EXISTS (
  SELECT 1 FROM listens l WHERE l.account_id IN (SELECT id FROM accounts) AND l.track_id = t.id
) ORDER BY id;

-- name: OrphanReleases :many
SELECT id FROM releases r WHERE NOT EXISTS (
  SELECT 1 FROM listens l WHERE l.account_id IN (SELECT id FROM accounts) AND l.release_id = r.id
) ORDER BY id;

-- name: OrphanCredits :many
SELECT id FROM credits c WHERE NOT EXISTS (
  SELECT 1 FROM listens l WHERE l.account_id IN (SELECT id FROM accounts) AND l.credit_id = c.id
) ORDER BY id;

-- name: OrphanArtists :many
SELECT id FROM artists
EXCEPT SELECT artist_id FROM credit_artists
EXCEPT SELECT primary_artist_id FROM credits
EXCEPT SELECT artist_id FROM tracks
EXCEPT SELECT artist_id FROM releases
EXCEPT SELECT scope_artist_id FROM track_keys
EXCEPT SELECT scope_artist_id FROM release_keys
ORDER BY 1;

-- Bit 2 of excluded against the visibility of the listen's track, release and credited artists (ADR-0012).
-- name: ExcludedMismatches :many
SELECT id FROM listens l WHERE ((l.excluded & 2) = 2) != (
     EXISTS (SELECT 1 FROM tracks t WHERE t.id = l.track_id AND t.visibility = 2)
  OR EXISTS (SELECT 1 FROM releases r WHERE r.id = l.release_id AND r.visibility = 2)
  OR EXISTS (SELECT 1 FROM credit_artists ca JOIN artists a ON a.id = ca.artist_id
             WHERE ca.credit_id = l.credit_id AND a.visibility = 2)
) ORDER BY id;

-- name: CurrentAccountsIfMany :many
SELECT id FROM accounts WHERE is_current = 1 AND (SELECT count(*) FROM accounts WHERE is_current = 1) > 1
ORDER BY id;

-- name: CoversWithoutAnMBID :many
-- Anything but a lowercase UUID with its four dashes (domain/mbid.Valid): it goes into a URL and a file name (ADR-0022).
SELECT release_id FROM release_covers WHERE length(mbid) != 36 OR mbid GLOB '*[^-0-9a-f]*'
  OR substr(mbid, 9, 1) || substr(mbid, 14, 1) || substr(mbid, 19, 1) || substr(mbid, 24, 1) != '----'
  OR length(replace(mbid, '-', '')) != 32
ORDER BY release_id;

-- name: TrackCoversFromHiddenAlbums :many
-- A track's or an artist's cover never comes from an album that is hidden or excluded, or filed under an artist who is.
SELECT c.track_id FROM track_covers c JOIN releases r ON r.id = c.release_id JOIN artists a ON a.id = r.artist_id
WHERE r.visibility != 0 OR a.visibility != 0 ORDER BY c.track_id;

-- name: ArtistCoversFromHiddenAlbums :many
SELECT c.artist_id FROM artist_covers c JOIN releases r ON r.id = c.release_id JOIN artists a ON a.id = r.artist_id
WHERE r.visibility != 0 OR a.visibility != 0 ORDER BY c.artist_id;

-- name: CreditJSON :many
SELECT id, artist_names, mb_artists, title_feats FROM credits WHERE id > ? ORDER BY id LIMIT ?;
