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
// artist, the release's album artist), Compilation a release's flag; both unused in top artists. Credit is a track's
// credit with the most counted plays in the range (a tie: the one heard first, then by identity), every credited
// artist in order, hidden ones included (the caller filters for guests, ADR-0012); nil in top artists and releases.
// CoverMBID is the release MBID of its cover, "" without one (ADR-0022): never sent to a client, since looked up at
// MusicBrainz it could name a hidden artist.
type ChartEntry struct {
	Rank        int64
	ID          int64
	Name        string
	Plays       int64
	DurationMS  int64
	ArtistID    int64
	ArtistName  string
	Compilation bool
	Credit      []CreditedArtist
	CoverMBID   string
}

// CreditedArtist is a credited artist as a chart shows it: its id, display name and whether it is anything but
// shown (hidden or excluded, ADR-0012).
type CreditedArtist struct {
	ID     int64
	Name   string
	Hidden bool
}

// Chart is a page of a top list and how many entries the whole list has.
type Chart struct {
	Entries []ChartEntry
	Total   int64
}

// ChartReader ranks a range's entities. Charts leave out hidden entities and tracks and releases filed under a hidden
// artist (ADR-0012); a hidden entity's listens still count for the others. Ties are ordered by name, then id.
type ChartReader interface {
	// TopArtists ranks artists by plays, a play counting for every credited artist (ADR-0008).
	TopArtists(ctx context.Context, r StatsRange, p Page) (Chart, error)
	// TopTracks ranks tracks (a song across releases, ADR-0009) by plays.
	TopTracks(ctx context.Context, r StatsRange, p Page) (Chart, error)
	// TopReleases ranks releases by plays; listens without a release don't count.
	TopReleases(ctx context.Context, r StatsRange, p Page) (Chart, error)
}

// StatsReader answers statistics on the read pool (ADR-0013: live GROUP BY over the covering indexes).
type StatsReader interface {
	ChartReader
	// Heatmap is one entry per local day with counted listens, in day order. Hidden entities' listens count.
	Heatmap(ctx context.Context, r StatsRange) ([]DayCount, error)
	// Totals is the range's plays, listening time and distinct entities, counted both ways.
	Totals(ctx context.Context, r StatsRange) (Totals, error)
}

// Totals are a range's plays, listening time (the sum of duration_ms, an unknown one counting 0) and distinct
// artists, releases and tracks with a counted listen: All of them (the admin's counts), and Shown, those the charts
// show (a guest's counts, which never reveal a hidden entity, ADR-0012). An artist in several credits counts once.
type Totals struct {
	Plays      int64
	DurationMS int64
	All, Shown Distinct
}

// Distinct counts entities.
type Distinct struct {
	Artists, Releases, Tracks int64
}

// DayCount is a local day's (timeframe.DayOf) plays and listening time.
type DayCount struct {
	Day        int64
	Plays      int64
	DurationMS int64
}
