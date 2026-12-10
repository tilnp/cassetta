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

// TopTracks ranks the range's tracks by plays.
func (s *Store) TopTracks(ctx context.Context, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	rows, err := s.read.TopTracks(ctx, sqlcgen.TopTracksParams{
		AccountID: r.AccountID, Start: r.Start, End: r.End, Lim: int64(p.Limit), Off: int64(p.Offset),
	})
	if err != nil {
		return persistence.Chart{}, fmt.Errorf("sqlite: top tracks: %w", err)
	}
	// One row per credited artist of each entry, in page order, then credit order.
	c := persistence.Chart{Entries: []persistence.ChartEntry{}}
	for _, row := range rows {
		if n := len(c.Entries); n == 0 || c.Entries[n-1].ID != row.ID {
			c.Entries = append(c.Entries, persistence.ChartEntry{
				Rank: row.Position, ID: row.ID, Name: row.Title, Plays: row.Plays, DurationMS: row.Ms,
				ArtistID: row.ArtistID, ArtistName: row.ArtistName, Credit: []persistence.CreditedArtist{},
			})
		}
		if row.CreditArtistID.Valid {
			e := &c.Entries[len(c.Entries)-1]
			e.Credit = append(e.Credit, persistence.CreditedArtist{
				ID: row.CreditArtistID.Int64, Name: row.CreditArtistName.String, Hidden: row.CreditArtistVisibility.Int64 != 0,
			})
		}
		c.Total = row.Total
	}
	if len(rows) == 0 && p.Offset > 0 {
		if c.Total, err = s.read.CountTopTracks(ctx, sqlcgen.CountTopTracksParams{
			AccountID: r.AccountID, Start: r.Start, End: r.End,
		}); err != nil {
			return persistence.Chart{}, fmt.Errorf("sqlite: count top tracks: %w", err)
		}
	}
	return c, nil
}

// TopReleases ranks the range's releases by plays.
func (s *Store) TopReleases(ctx context.Context, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	rows, err := s.read.TopReleases(ctx, sqlcgen.TopReleasesParams{
		AccountID: r.AccountID, Start: r.Start, End: r.End, Lim: int64(p.Limit), Off: int64(p.Offset),
	})
	if err != nil {
		return persistence.Chart{}, fmt.Errorf("sqlite: top releases: %w", err)
	}
	c := persistence.Chart{Entries: make([]persistence.ChartEntry, len(rows))}
	for i, row := range rows {
		c.Entries[i] = persistence.ChartEntry{
			Rank: row.Position, ID: row.ID, Name: row.Title, Plays: row.Plays, DurationMS: row.Ms,
			ArtistID: row.ArtistID, ArtistName: row.ArtistName, Compilation: row.IsCompilation == 1,
		}
		c.Total = row.Total
	}
	if len(rows) == 0 && p.Offset > 0 {
		if c.Total, err = s.read.CountTopReleases(ctx, sqlcgen.CountTopReleasesParams{
			AccountID: r.AccountID, Start: r.Start, End: r.End,
		}); err != nil {
			return persistence.Chart{}, fmt.Errorf("sqlite: count top releases: %w", err)
		}
	}
	return c, nil
}

// Heatmap counts the range's listens per local day.
func (s *Store) Heatmap(ctx context.Context, r persistence.StatsRange) ([]persistence.DayCount, error) {
	rows, err := s.read.Heatmap(ctx, sqlcgen.HeatmapParams{AccountID: r.AccountID, Start: r.Start, End: r.End})
	if err != nil {
		return nil, fmt.Errorf("sqlite: heatmap: %w", err)
	}
	out := make([]persistence.DayCount, len(rows))
	for i, row := range rows {
		out[i] = persistence.DayCount{Day: row.Day, Plays: row.Plays, DurationMS: row.Ms}
	}
	return out, nil
}

// Totals sums the range's plays and listening time and counts its distinct artists, releases and tracks.
func (s *Store) Totals(ctx context.Context, r persistence.StatsRange) (persistence.Totals, error) {
	row, err := s.read.Totals(ctx, sqlcgen.TotalsParams{AccountID: r.AccountID, Start: r.Start, End: r.End})
	if err != nil {
		return persistence.Totals{}, fmt.Errorf("sqlite: totals: %w", err)
	}
	return persistence.Totals{
		Plays: row.Plays, DurationMS: row.Ms,
		All:   persistence.Distinct{Artists: row.Artists, Releases: row.Releases, Tracks: row.Tracks},
		Shown: persistence.Distinct{Artists: row.ShownArtists, Releases: row.ShownReleases, Tracks: row.ShownTracks},
	}, nil
}
