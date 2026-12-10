package sqlite

import (
	"context"
	"fmt"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Statistics are live GROUP BY queries on the read pool over the covering indexes (ADR-0013), queries/stats.sql. A
// range is [start, end) of local_ts (ADR-0014); only listens with excluded = 0 count (ADR-0012).

// TopArtists ranks the range's artists by plays.
func (s *Store) TopArtists(ctx context.Context, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	rows, err := s.read.TopArtists(ctx, sqlcgen.TopArtistsParams{
		AccountID: r.AccountID, Start: r.Start, End: r.End, Lim: int64(p.Limit), Off: int64(p.Offset),
	})
	if err != nil {
		return persistence.Chart{}, fmt.Errorf("sqlite: top artists: %w", err)
	}
	c := persistence.Chart{Entries: make([]persistence.ChartEntry, len(rows))}
	for i, row := range rows {
		c.Entries[i] = persistence.ChartEntry{
			Rank: row.Position, ID: row.ID, Name: row.Name, Plays: row.Plays, DurationMS: row.Ms,
		}
		c.Total = row.Total
	}
	if len(rows) == 0 && p.Offset > 0 { // past the end: the window's count came with no row
		if c.Total, err = s.read.CountTopArtists(ctx, sqlcgen.CountTopArtistsParams{
			AccountID: r.AccountID, Start: r.Start, End: r.End,
		}); err != nil {
			return persistence.Chart{}, fmt.Errorf("sqlite: count top artists: %w", err)
		}
	}
	return c, nil
}
