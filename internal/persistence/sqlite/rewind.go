package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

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

// The catalog's queries are written here and not in queries/: sqlc's code would read every row into a slice.
const (
	rewindCredits = "SELECT credit_id, artist_id FROM credit_artists ORDER BY credit_id, position"
	// A release or a track filed under a hidden artist is hidden with it (ADR-0012).
	hiddenArtists  = "SELECT id, 0 FROM artists WHERE visibility <> 0"
	hiddenReleases = "SELECT r.id, 0 FROM releases r JOIN artists a ON a.id = r.artist_id WHERE r.visibility <> 0 OR a.visibility <> 0"
	hiddenTracks   = "SELECT t.id, 0 FROM tracks t JOIN artists a ON a.id = t.artist_id WHERE t.visibility <> 0 OR a.visibility <> 0"
)

// About how much memory a credit and a hidden entity take in the catalog's maps, and an artist in a credit's list.
const (
	bytesPerCredit = 64
	bytesPerHidden = 24
	bytesPerArtist = 8
)

// Catalog is every credit's artists, and the hidden entities.
func (r *rewindTx) Catalog(ctx context.Context, maxBytes int) (rewind.Catalog, error) {
	size := 0
	takes := func(n int) error {
		if size += n; size > maxBytes {
			return rewind.ErrTooLarge
		}
		return nil
	}
	cat := rewind.Catalog{Credits: map[int64][]int64{}}
	// The artists of many credits share an array: most credits have one or two, too few for one each.
	var array, artists []int64
	var credit int64
	keep := func() error {
		if len(artists) == 0 {
			return nil
		}
		var unused int
		if cap(array)-len(array) < len(artists) {
			unused = cap(array) - len(array)
			array = make([]int64, 0, max(1024, len(artists)))
		}
		n := len(array)
		array = append(array, artists...)
		cat.Credits[credit] = array[n:len(array):len(array)]
		artists = artists[:0]
		return takes(bytesPerArtist * unused)
	}
	if err := r.eachPair(ctx, rewindCredits, func(id, artist int64) error {
		n := bytesPerArtist
		if id != credit {
			if err := keep(); err != nil {
				return err
			}
			credit = id
			n += bytesPerCredit
		}
		artists = append(artists, artist)
		return takes(n)
	}); err != nil {
		return rewind.Catalog{}, fmt.Errorf("sqlite: rewind: credits: %w", err)
	}
	if err := keep(); err != nil {
		return rewind.Catalog{}, fmt.Errorf("sqlite: rewind: credits: %w", err)
	}
	for query, set := range map[string]*map[int64]struct{}{
		hiddenArtists: &cat.HiddenArtists, hiddenReleases: &cat.HiddenReleases, hiddenTracks: &cat.HiddenTracks,
	} {
		*set = map[int64]struct{}{}
		if err := r.eachPair(ctx, query, func(id, _ int64) error {
			(*set)[id] = struct{}{}
			return takes(bytesPerHidden)
		}); err != nil {
			return rewind.Catalog{}, fmt.Errorf("sqlite: rewind: hidden entities: %w", err)
		}
	}
	cat.Bytes = size
	return cat, nil
}

// eachPair calls fn with each row of a query for two numbers; fn's error ends it.
func (r *rewindTx) eachPair(ctx context.Context, query string, fn func(a, b int64) error) error {
	rows, err := r.tx.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var a, b int64
		if err := rows.Scan(&a, &b); err != nil {
			return err
		}
		if err := fn(a, b); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Describe is what a top list says of each of the entities. They are read in chunks: a statement has a limited number of variables.
func (r *rewindTx) Describe(ctx context.Context, kind persistence.Kind, sr persistence.StatsRange, ids []int64) (map[int64]persistence.ChartEntry, error) {
	out := make(map[int64]persistence.ChartEntry, len(ids))
	for chunk := range slices.Chunk(ids, int(chunkSize)) {
		entries, err := r.described(ctx, kind, sr, chunk)
		if err != nil {
			return nil, fmt.Errorf("sqlite: rewind: describe: %w", err)
		}
		for _, e := range entries {
			out[e.ID] = e
		}
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			return nil, fmt.Errorf("sqlite: rewind: describe: no %s %d", kind, id)
		}
	}
	return out, nil
}

func (r *rewindTx) described(ctx context.Context, kind persistence.Kind, sr persistence.StatsRange, ids []int64) ([]persistence.ChartEntry, error) {
	entries, err := r.entries(ctx, kind, ids)
	if err != nil {
		return nil, err
	}
	if kind == persistence.KindTrack {
		at := make(map[int64]int, len(entries))
		for i, e := range entries {
			at[e.ID] = i
		}
		credits, err := r.q.TopTrackCredits(ctx, sqlcgen.TopTrackCreditsParams{AccountID: sr.AccountID, LocalTs: sr.Start, LocalTs_2: sr.End, Ids: ids})
		if err != nil {
			return nil, fmt.Errorf("credits: %w", err)
		}
		if err := attachCredits(entries, at, credits); err != nil {
			return nil, err
		}
	}
	return entries, attachCovers(ctx, r.q, kind, entries)
}

// entries are the entities' names, with the artist a track or a release is filed under.
func (r *rewindTx) entries(ctx context.Context, kind persistence.Kind, ids []int64) (out []persistence.ChartEntry, err error) {
	switch kind {
	case persistence.KindArtist:
		var rows []sqlcgen.ArtistsByIDRow
		rows, err = r.q.ArtistsByID(ctx, ids)
		for _, row := range rows {
			out = append(out, persistence.ChartEntry{ID: row.ID, Name: row.Name})
		}
	case persistence.KindRelease:
		var rows []sqlcgen.ReleasesByIDRow
		rows, err = r.q.ReleasesByID(ctx, ids)
		for _, row := range rows {
			out = append(out, persistence.ChartEntry{
				ID: row.ID, Name: row.Title, ArtistID: row.ArtistID, ArtistName: row.ArtistName, Compilation: row.IsCompilation == 1,
			})
		}
	case persistence.KindTrack:
		var rows []sqlcgen.TracksByIDRow
		rows, err = r.q.TracksByID(ctx, ids)
		for _, row := range rows {
			out = append(out, persistence.ChartEntry{
				ID: row.ID, Name: row.Title, ArtistID: row.ArtistID, ArtistName: row.ArtistName, Credit: []persistence.CreditedArtist{},
			})
		}
	default:
		err = fmt.Errorf("an unknown kind %q", kind)
	}
	return out, err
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
