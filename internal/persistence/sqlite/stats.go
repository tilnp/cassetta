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
	return topArtists(ctx, s.read, r, p)
}

func topArtists(ctx context.Context, q *sqlcgen.Queries, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	rows, err := q.TopArtists(ctx, sqlcgen.TopArtistsParams{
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
		if c.Total, err = q.CountTopArtists(ctx, sqlcgen.CountTopArtistsParams{
			AccountID: r.AccountID, Start: r.Start, End: r.End,
		}); err != nil {
			return persistence.Chart{}, fmt.Errorf("sqlite: count top artists: %w", err)
		}
	}
	if err := attachCovers(ctx, q, persistence.KindArtist, c.Entries); err != nil {
		return persistence.Chart{}, err
	}
	return c, nil
}

// TopTracks ranks the range's tracks by plays, then votes the credit of the page's tracks only (ADR-0012
// amendment). Both read one snapshot, so a write between them can't give an entry a credit of other data.
func (s *Store) TopTracks(ctx context.Context, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	tx, err := s.db.Read.BeginTx(ctx, nil)
	if err != nil {
		return persistence.Chart{}, fmt.Errorf("sqlite: top tracks: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // read-only: nothing to keep
	return topTracks(ctx, s.read.WithTx(tx), r, p, s.afterRank)
}

// topTracks reads both of TopTracks' queries through q, a transaction's; afterRank, if any, runs between them (tests).
func topTracks(ctx context.Context, q *sqlcgen.Queries, r persistence.StatsRange, p persistence.Page, afterRank func(context.Context)) (persistence.Chart, error) {
	rows, err := q.TopTracks(ctx, sqlcgen.TopTracksParams{
		AccountID: r.AccountID, Start: r.Start, End: r.End, Lim: int64(p.Limit), Off: int64(p.Offset),
	})
	if err != nil {
		return persistence.Chart{}, fmt.Errorf("sqlite: top tracks: %w", err)
	}
	if afterRank != nil {
		afterRank(ctx)
	}
	c := persistence.Chart{Entries: make([]persistence.ChartEntry, len(rows))}
	at := make(map[int64]int, len(rows)) // a track's entry
	ids := make([]int64, len(rows))
	for i, row := range rows {
		c.Entries[i] = persistence.ChartEntry{
			Rank: row.Position, ID: row.ID, Name: row.Title, Plays: row.Plays, DurationMS: row.Ms,
			ArtistID: row.ArtistID, ArtistName: row.ArtistName, Credit: []persistence.CreditedArtist{},
		}
		at[row.ID], ids[i] = i, row.ID
		c.Total = row.Total
	}
	if len(rows) == 0 {
		if p.Offset > 0 { // past the end: the page's count came with no row
			if c.Total, err = q.CountTopTracks(ctx, sqlcgen.CountTopTracksParams{
				AccountID: r.AccountID, Start: r.Start, End: r.End,
			}); err != nil {
				return persistence.Chart{}, fmt.Errorf("sqlite: count top tracks: %w", err)
			}
		}
		return c, nil
	}
	credits, err := q.TopTrackCredits(ctx, sqlcgen.TopTrackCreditsParams{ // numbered parameters: sqlc names them by column
		AccountID: r.AccountID, LocalTs: r.Start, LocalTs_2: r.End, Ids: ids,
	})
	if err != nil {
		return persistence.Chart{}, fmt.Errorf("sqlite: top track credits: %w", err)
	}
	if err := attachCredits(c.Entries, at, credits); err != nil {
		return persistence.Chart{}, err
	}
	if err := attachCovers(ctx, q, persistence.KindTrack, c.Entries); err != nil {
		return persistence.Chart{}, err
	}
	return c, nil
}

// attachCredits appends each credit row, in credit order per track, to its track's entry (at: a track's entry). A
// row for a track that isn't on the page is an error: attached anywhere, it would show its artists as another
// track's credit.
func attachCredits(entries []persistence.ChartEntry, at map[int64]int, rows []sqlcgen.TopTrackCreditsRow) error {
	for _, row := range rows {
		i, ok := at[row.TrackID]
		if !ok {
			return fmt.Errorf("sqlite: top track credits: track %d is not on the page", row.TrackID)
		}
		entries[i].Credit = append(entries[i].Credit, persistence.CreditedArtist{
			ID: row.ArtistID, Name: row.ArtistName, Hidden: row.ArtistVisibility != 0,
		})
	}
	return nil
}

// TopReleases ranks the range's releases by plays.
func (s *Store) TopReleases(ctx context.Context, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	return topReleases(ctx, s.read, r, p)
}

func topReleases(ctx context.Context, q *sqlcgen.Queries, r persistence.StatsRange, p persistence.Page) (persistence.Chart, error) {
	rows, err := q.TopReleases(ctx, sqlcgen.TopReleasesParams{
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
		if c.Total, err = q.CountTopReleases(ctx, sqlcgen.CountTopReleasesParams{
			AccountID: r.AccountID, Start: r.Start, End: r.End,
		}); err != nil {
			return persistence.Chart{}, fmt.Errorf("sqlite: count top releases: %w", err)
		}
	}
	if err := attachCovers(ctx, q, persistence.KindRelease, c.Entries); err != nil {
		return persistence.Chart{}, err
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
