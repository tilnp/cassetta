package persistence

import "context"

// NamesTx reads the spellings that decide display names and stores the chosen name (ADR-0010: the most-played
// raw spelling, or an admin rename).
type NamesTx interface {
	// Spellings lists an entity's spellings over the listens of every account: a track's track_name, a release's
	// release_name, an artist's credited names (credit_artists.credited_name, each counted once per listen of
	// its credit).
	Spellings(ctx context.Context, kind Kind, id int64) ([]Spelling, error)
	// AlbumArtistSpellings lists the release_artist_name strings of the listens of an artist's releases, raw:
	// the caller splits them into the album artist's name.
	AlbumArtistSpellings(ctx context.Context, artistID int64) ([]Spelling, error)
	// CreditArtists lists a credit's artists with their credited names, in order (MBID left empty).
	CreditArtists(ctx context.Context, creditID int64) ([]CreditArtist, error)
	// ReleaseArtist is a release's album artist.
	ReleaseArtist(ctx context.Context, releaseID int64) (int64, error)
	// ArtistIsCredited reports whether a credit of the artist has listens: then Spellings names it.
	ArtistIsCredited(ctx context.Context, artistID int64) (bool, error)
	// SetDisplayName sets an entity's display name unless the admin locked it.
	SetDisplayName(ctx context.Context, kind Kind, id int64, name string) error
}

// Spelling is one spelling of an entity's name with its plays and the time of its first listen.
type Spelling struct {
	Name       string
	Plays      int64
	FirstHeard int64 // the lowest listened_at
}
