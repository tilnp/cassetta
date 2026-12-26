package persistence

import (
	"context"

	"github.com/tilnp/cassetta/internal/domain/rewind"
)

// RewindStore reads what Rewind is computed from (ADR-0033), on the read pool.
type RewindStore interface {
	// RewindSnapshot runs fn in one read-only snapshot: nothing written meanwhile shows, so the ids of a scan name what they
	// named when it read them.
	RewindSnapshot(ctx context.Context, fn func(RewindTx) error) error
}

// RewindTx reads a snapshot.
type RewindTx interface {
	GenerationReader
	ChartReader
	// Catalog is every credit's artists, and the hidden entities (ADR-0012); rewind.ErrTooLarge if it takes more than about
	// maxBytes of memory.
	Catalog(ctx context.Context, maxBytes int) (rewind.Catalog, error)
	// Describe is what a top list says of each of the entities, hidden ones too, without rank, plays and time: a track's credit is
	// the one with the most plays in the range, where it must have been heard. An id that isn't there is an error.
	Describe(ctx context.Context, kind Kind, r StatsRange, ids []int64) (map[int64]ChartEntry, error)
	// EachPlay calls fn with each of the range's counted listens in the order they were heard: by local_ts, then
	// listened_at, then recording_msid (ADR-0033). It keeps none of them; fn's error ends it and is returned as it is.
	EachPlay(ctx context.Context, r StatsRange, fn func(rewind.Play) error) error
}
