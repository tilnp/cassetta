package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// RewindSnapshot runs fn in one read transaction on the read pool: in WAL mode its snapshot holds until it ends.
func (s *Store) RewindSnapshot(ctx context.Context, fn func(persistence.RewindTx) error) error {
	tx, err := s.db.Read.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: rewind: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // read-only: nothing to keep
	return fn(&rewindTx{tx: tx, q: s.read.WithTx(tx)})
}

type rewindTx struct {
	tx *sql.Tx
	q  *sqlcgen.Queries
}

// DBGeneration is the generation of the data the snapshot shows.
func (r *rewindTx) DBGeneration(ctx context.Context) (int64, error) { return dbGeneration(ctx, r.q) }

// TopArtists ranks the range's artists by plays.
func (r *rewindTx) TopArtists(ctx context.Context, sr persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	return topArtists(ctx, r.q, sr, p)
}

// TopTracks ranks the range's tracks by plays.
func (r *rewindTx) TopTracks(ctx context.Context, sr persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	return topTracks(ctx, r.q, sr, p, nil)
}

// TopReleases ranks the range's releases by plays.
func (r *rewindTx) TopReleases(ctx context.Context, sr persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	return topReleases(ctx, r.q, sr, p)
}

// Catalog is every credit's artists, and the hidden entities.
func (r *rewindTx) Catalog(ctx context.Context) (rewind.Catalog, error) {
	rows, err := r.q.RewindCredits(ctx)
	if err != nil {
		return rewind.Catalog{}, fmt.Errorf("sqlite: rewind: credits: %w", err)
	}
	cat := rewind.Catalog{Credits: make(map[int64][]int64, len(rows))}
	for _, row := range rows {
		cat.Credits[row.CreditID] = append(cat.Credits[row.CreditID], row.ArtistID)
	}
	for _, h := range []struct {
		set  *map[int64]struct{}
		read func(context.Context) ([]int64, error)
	}{
		{&cat.HiddenArtists, r.q.HiddenArtistIDs},
		{&cat.HiddenReleases, r.q.HiddenReleaseIDs},
		{&cat.HiddenTracks, r.q.HiddenTrackIDs},
	} {
		ids, err := h.read(ctx)
		if err != nil {
			return rewind.Catalog{}, fmt.Errorf("sqlite: rewind: hidden entities: %w", err)
		}
		*h.set = make(map[int64]struct{}, len(ids))
		for _, id := range ids {
			(*h.set)[id] = struct{}{}
		}
	}
	return cat, nil
}

// eachPlay is written here and not in queries/: sqlc's code would read every row into a slice. listens_stats gives the order by
// local_ts, so only listens at the same local second are sorted.
const eachPlay = `SELECT local_ts, track_id, coalesce(release_id, 0), credit_id, coalesce(duration_ms, 0)
FROM listens INDEXED BY listens_stats
WHERE account_id = ? AND local_ts >= ? AND local_ts < ? AND excluded = 0
ORDER BY local_ts, listened_at, recording_msid`

// EachPlay calls fn with the range's counted listens in the order they were heard.
func (r *rewindTx) EachPlay(ctx context.Context, sr persistence.StatsRange, fn func(rewind.Play) error) error {
	rows, err := r.tx.QueryContext(ctx, eachPlay, sr.AccountID, sr.Start, sr.End)
	if err != nil {
		return fmt.Errorf("sqlite: rewind: listens: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var p rewind.Play
		if err := rows.Scan(&p.At, &p.Track, &p.Release, &p.Credit, &p.DurationMS); err != nil {
			return fmt.Errorf("sqlite: rewind: listens: %w", err)
		}
		if err := fn(p); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite: rewind: listens: %w", err)
	}
	return nil
}
