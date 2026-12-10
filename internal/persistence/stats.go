package persistence

import "context"

// StatsRange is what a statistic reads: an account's listens with Start ≤ local_ts < End (ADR-0014) that count
// (excluded = 0, ADR-0012).
type StatsRange struct {
	AccountID  int64
	Start, End int64
}

// Page is a slice of a chart: at most Limit entries after the first Offset.
type Page struct {
	Limit, Offset int
}

// ChartEntry is one entry of a top list: its rank (RANK() OVER plays, so ties share one), the entity, its plays
// and listening time. ArtistID and ArtistName are the artist a track or release is filed under (the track's primary
// artist, the release's album artist), Compilation a release's flag; both unused in top artists.
type ChartEntry struct {
	Rank        int64
	ID          int64
	Name        string
	Plays       int64
	DurationMS  int64
	ArtistID    int64
	ArtistName  string
	Compilation bool
}

// Chart is a page of a top list and how many entries the whole list has.
type Chart struct {
	Entries []ChartEntry
	Total   int64
}

// StatsReader answers statistics on the read pool (ADR-0013: live GROUP BY over the covering indexes). Charts leave
// out hidden entities and tracks and releases filed under a hidden artist (ADR-0012); a hidden entity's listens
// still count for the others. Ties are ordered by name, then id.
type StatsReader interface {
	// TopArtists ranks artists by plays, a play counting for every credited artist (ADR-0008).
	TopArtists(ctx context.Context, r StatsRange, p Page) (Chart, error)
	// TopTracks ranks tracks (a song across releases, ADR-0009) by plays.
	TopTracks(ctx context.Context, r StatsRange, p Page) (Chart, error)
	// TopReleases ranks releases by plays; listens without a release don't count.
	TopReleases(ctx context.Context, r StatsRange, p Page) (Chart, error)
	// Heatmap is one entry per local day with counted listens, in day order. Hidden entities' listens count.
	Heatmap(ctx context.Context, r StatsRange) ([]DayCount, error)
}

// DayCount is a local day's (timeframe.DayOf) plays and listening time.
type DayCount struct {
	Day        int64
	Plays      int64
	DurationMS int64
}
