package persistence

import "context"

// CoverCandidate is a cover an album, a track or an artist could have (ADR-0022): for an album a release MBID some of its
// counted listens name, for a track or an artist one of their albums with its cover.
type CoverCandidate struct {
	MBID       string // the cover's release MBID, as stored: not checked
	ReleaseID  int64  // the album the cover is from
	Plays      int64  // the entity's counted listens with it
	FirstHeard int64  // the earliest local_ts among them
	Hidden     bool   // the album or its album artist is hidden or excluded; false for an album's own cover
}

// CoverRow is a candidate of an entity or, when Current, the cover it has now (Plays, FirstHeard and Hidden unset).
type CoverRow struct {
	EntityID int64
	Current  bool
	CoverCandidate
}

// CoverChange gives an entity another cover: a release an MBID, a track or an artist the release it is from. Without
// either, the entity has no cover any more.
type CoverChange struct {
	EntityID  int64
	MBID      string // of a release
	ReleaseID int64  // of a track or an artist; the release must have a cover
}

// EntityCover is the cover an entity has now.
type EntityCover struct {
	MBID   string // the cover's release MBID; never sent to anyone (ADR-0012)
	Hidden bool   // the entity or the artist it is filed under is hidden or excluded: not for guests
}

// CoverStore holds which cover belongs to what (ADR-0022).
type CoverStore interface {
	// EachCover calls fn with every candidate the account's counted listens give the entities of a kind, and with every
	// cover they have now, in the order of the entities; one entity's rows come in any order. Tracks and artists choose
	// among the releases that have a cover now. Rows are read as fn takes them, so memory doesn't grow with the
	// listens. fn may write through the store: it sees what was stored when the call began.
	EachCover(ctx context.Context, kind Kind, accountID int64, fn func(CoverRow) error) error
	// ReplaceCovers stores the changes in one transaction and bumps db_generation, since charts carry covers
	// (ADR-0013). None: it does nothing. A release that loses its cover takes it from the tracks and artists too.
	ReplaceCovers(ctx context.Context, kind Kind, changes []CoverChange) error
	// CoverOf returns an entity's cover; errs.ErrNotFound when it has none, or when the album it is from is hidden or
	// excluded now.
	CoverOf(ctx context.Context, kind Kind, id int64) (EntityCover, error)
}
