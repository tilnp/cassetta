package persistence

import "context"

// StaleWhat is a derived value of a catalog entity, as stored in stale_entities.what: the column it is stored in.
type StaleWhat string

// Values recounted from an entity's listens (ADR-0010: display names; ADR-0009: the compilation flag).
const (
	StaleArtistName  StaleWhat = "artist_name"
	StaleTrackTitle  StaleWhat = "track_title"
	StaleRelease     StaleWhat = "release_title"
	StaleCompilation StaleWhat = "is_compilation"
)

// Stale is one derived value that may no longer follow from the listens.
type Stale struct {
	What StaleWhat
	ID   int64 // the artist, track or release
}

// StaleTx is the queue of the derived values to recount (stale_entities): a write that may have changed one queues it
// in its own transaction, so a crash loses none, and ingest's Recount drains it.
type StaleTx interface {
	// QueueStale queues values; one that is queued already stays queued once.
	QueueStale(ctx context.Context, values []Stale) error
	// NextStale lists up to limit queued values after after, in a fixed order; the zero Stale starts at the first.
	NextStale(ctx context.Context, after Stale, limit int) ([]Stale, error)
	// DropStale takes a value off the queue.
	DropStale(ctx context.Context, value Stale) error
}
