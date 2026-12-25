package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// The candidates and the current covers, one row each: entity, MBID, release, plays, first heard, hidden, current. ?1 is
// the account. Not sqlc queries: those collect every row in memory, and a crafted export can hold millions of tracks
// (ADR-0018). SQLite's sorts spill to disk.
var coverRows = map[persistence.Kind]string{
	// 36 is an MBID's length: anything else isn't worth grouping.
	persistence.KindRelease: `
		SELECT release_id, caa_release_mbid, release_id, COUNT(*), MIN(local_ts), 0, 0
		FROM listens
		WHERE account_id = ?1 AND excluded = 0 AND release_id IS NOT NULL AND length(caa_release_mbid) = 36
		GROUP BY release_id, caa_release_mbid
		UNION ALL
		SELECT release_id, mbid, release_id, 0, 0, 0, 1 FROM release_covers
		ORDER BY 1`,
	// The index has every column; after ANALYZE SQLite would choose one that hasn't (ADR-0013).
	persistence.KindTrack: `
		SELECT p.track_id, c.mbid, p.release_id, p.plays, p.first, r.visibility != 0 OR a.visibility != 0, 0
		FROM (
		  SELECT track_id, release_id, COUNT(*) AS plays, MIN(local_ts) AS first
		  FROM listens INDEXED BY listens_stats
		  WHERE account_id = ?1 AND excluded = 0 AND release_id IS NOT NULL
		  GROUP BY track_id, release_id
		) p
		JOIN release_covers c ON c.release_id = p.release_id
		JOIN releases r ON r.id = p.release_id
		JOIN artists a ON a.id = r.artist_id
		UNION ALL
		SELECT t.track_id, c.mbid, t.release_id, 0, 0, 0, 1
		FROM track_covers t JOIN release_covers c ON c.release_id = t.release_id
		ORDER BY 1`,
	persistence.KindArtist: `
		SELECT r.artist_id, c.mbid, p.release_id, p.plays, p.first, r.visibility != 0 OR a.visibility != 0, 0
		FROM (
		  SELECT release_id, COUNT(*) AS plays, MIN(local_ts) AS first
		  FROM listens
		  WHERE account_id = ?1 AND excluded = 0 AND release_id IS NOT NULL
		  GROUP BY release_id
		) p
		JOIN release_covers c ON c.release_id = p.release_id
		JOIN releases r ON r.id = p.release_id
		JOIN artists a ON a.id = r.artist_id
		UNION ALL
		SELECT t.artist_id, c.mbid, t.release_id, 0, 0, 0, 1
		FROM artist_covers t JOIN release_covers c ON c.release_id = t.release_id
		ORDER BY 1`,
}

// EachCover streams the rows of one query on the read pool, a snapshot of its own (WAL).
func (s *Store) EachCover(ctx context.Context, kind persistence.Kind, accountID int64, fn func(persistence.CoverRow) error) error {
	query, ok := coverRows[kind]
	if !ok {
		return fmt.Errorf("sqlite: covers of an unknown kind %q", kind)
	}
	rows, err := s.db.Read.QueryContext(ctx, query, accountID)
	if err != nil {
		return wrap("covers", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var r persistence.CoverRow
		if err := rows.Scan(&r.EntityID, &r.MBID, &r.ReleaseID, &r.Plays, &r.FirstHeard, &r.Hidden, &r.Current); err != nil {
			return wrap("covers", err)
		}
		if err := fn(r); err != nil {
			return err
		}
	}
	return wrap("covers", rows.Err())
}

// ReplaceCovers stores the changes in one transaction.
func (s *Store) ReplaceCovers(ctx context.Context, kind persistence.Kind, changes []persistence.CoverChange) error {
	if len(changes) == 0 {
		return nil
	}
	return s.write(ctx, func(t *Tx) error {
		for _, c := range changes {
			if err := t.setCover(ctx, kind, c); err != nil {
				return wrap("replace covers", err)
			}
		}
		t.StatsChanged()
		return nil
	})
}

func (t *Tx) setCover(ctx context.Context, kind persistence.Kind, c persistence.CoverChange) error {
	switch kind {
	case persistence.KindRelease:
		if c.MBID == "" {
			return t.q.DeleteReleaseCover(ctx, c.EntityID)
		}
		return t.q.SetReleaseCover(ctx, sqlcgen.SetReleaseCoverParams{ReleaseID: c.EntityID, Mbid: c.MBID})
	case persistence.KindTrack:
		if c.ReleaseID == 0 {
			return t.q.DeleteTrackCover(ctx, c.EntityID)
		}
		return t.q.SetTrackCover(ctx, sqlcgen.SetTrackCoverParams{TrackID: c.EntityID, ReleaseID: c.ReleaseID})
	case persistence.KindArtist:
		if c.ReleaseID == 0 {
			return t.q.DeleteArtistCover(ctx, c.EntityID)
		}
		return t.q.SetArtistCover(ctx, sqlcgen.SetArtistCoverParams{ArtistID: c.EntityID, ReleaseID: c.ReleaseID})
	}
	return fmt.Errorf("an unknown kind %q", kind)
}

// attachCovers gives a chart page's entries their covers (ChartEntry.CoverMBID), read after the ranking, for the page only.
func attachCovers(ctx context.Context, q *sqlcgen.Queries, kind persistence.Kind, entries []persistence.ChartEntry) error {
	if len(entries) == 0 {
		return nil
	}
	ids := make([]int64, len(entries))
	for i, e := range entries {
		ids[i] = e.ID
	}
	mbids := make(map[int64]string, len(entries))
	var err error
	switch kind {
	case persistence.KindRelease:
		var rows []sqlcgen.ReleaseCoversOfRow
		rows, err = q.ReleaseCoversOf(ctx, ids)
		for _, r := range rows {
			mbids[r.ID] = r.Mbid
		}
	case persistence.KindTrack:
		var rows []sqlcgen.TrackCoversOfRow
		rows, err = q.TrackCoversOf(ctx, ids)
		for _, r := range rows {
			mbids[r.ID] = r.Mbid
		}
	case persistence.KindArtist:
		var rows []sqlcgen.ArtistCoversOfRow
		rows, err = q.ArtistCoversOf(ctx, ids)
		for _, r := range rows {
			mbids[r.ID] = r.Mbid
		}
	}
	for i, e := range entries {
		entries[i].CoverMBID = mbids[e.ID]
	}
	return wrap("covers of a chart", err)
}

// CoverOf reads one entity's cover by primary key.
func (s *Store) CoverOf(ctx context.Context, kind persistence.Kind, id int64) (c persistence.EntityCover, err error) {
	q := sqlcgen.New(s.db.Read)
	switch kind {
	case persistence.KindRelease:
		var r sqlcgen.ReleaseCoverRow
		r, err = q.ReleaseCover(ctx, id)
		c = persistence.EntityCover{MBID: r.Mbid, Hidden: r.Hidden}
	case persistence.KindTrack:
		var r sqlcgen.TrackCoverRow
		r, err = q.TrackCover(ctx, id)
		c = persistence.EntityCover{MBID: r.Mbid, Hidden: r.Hidden}
	case persistence.KindArtist:
		var r sqlcgen.ArtistCoverRow
		r, err = q.ArtistCover(ctx, id)
		c = persistence.EntityCover{MBID: r.Mbid, Hidden: r.Hidden}
	default:
		return c, fmt.Errorf("sqlite: the cover of an unknown kind %q", kind)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return c, fmt.Errorf("sqlite: cover: %w", errs.ErrNotFound)
	}
	return c, wrap("cover", err)
}
