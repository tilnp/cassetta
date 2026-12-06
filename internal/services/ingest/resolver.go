// Package ingest stores listens from an import or a sync (ADR-0006, ADR-0017): it validates and resolves them,
// finds or creates their catalog entities and inserts them, all through one path, IngestBatch.
package ingest

import (
	"context"
	"time"

	"github.com/tilnp/cassetta/internal/domain/resolve"
	"github.com/tilnp/cassetta/internal/persistence"
)

// resolver finds or creates the catalog entities of one batch's resolved listens inside its transaction
// (ADR-0007): an entity is found by its match key, else created with the spelling that brought the key. Lookups are
// cached for the batch; the cache dies with the transaction, so a rollback leaves nothing stale.
type resolver struct {
	ctx     context.Context
	tx      persistence.Tx
	now     time.Time
	artists map[string]persistence.Entity // by artist key
}

func newResolver(ctx context.Context, tx persistence.Tx, now time.Time) *resolver {
	return &resolver{ctx: ctx, tx: tx, now: now, artists: map[string]persistence.Entity{}}
}

// artist is the artist that a's key belongs to, created when no artist has it.
func (r *resolver) artist(a resolve.Artist) (persistence.Entity, error) {
	if e, ok := r.artists[a.Key]; ok {
		return e, nil
	}
	e, found, err := r.tx.ArtistByKey(r.ctx, a.Key)
	if err != nil {
		return persistence.Entity{}, err
	}
	if !found {
		if e, err = r.tx.CreateArtist(r.ctx, a.Key, a.Name, r.now); err != nil {
			return persistence.Entity{}, err
		}
	}
	r.artists[a.Key] = e
	return e, nil
}
