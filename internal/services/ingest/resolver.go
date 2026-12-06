// Package ingest stores listens from an import or a sync (ADR-0006, ADR-0017): it validates and resolves them,
// finds or creates their catalog entities and inserts them, all through one path, IngestBatch.
package ingest

import (
	"context"
	"strings"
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
	credits map[resolve.CreditIdentity]int64
}

func newResolver(ctx context.Context, tx persistence.Tx, now time.Time) *resolver {
	return &resolver{
		ctx: ctx, tx: tx, now: now,
		artists: map[string]persistence.Entity{},
		credits: map[resolve.CreditIdentity]int64{},
	}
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

// credit is the credit of res's identity (ADR-0008), created with its artists when no credit has it. After a
// merge two credited names can belong to one artist: it keeps one row, at its first position.
func (r *resolver) credit(res resolve.Resolved) (int64, error) {
	if id, ok := r.credits[res.Credit]; ok {
		return id, nil
	}
	id, found, err := r.tx.CreditByIdentity(r.ctx, res.Credit)
	if err != nil {
		return 0, err
	}
	if !found {
		c := persistence.NewCredit{Identity: res.Credit, MBMatch: res.MBMatch.String()}
		seen := map[int64]bool{}
		names := make([]string, 0, len(res.Artists))
		for _, a := range res.Artists {
			e, err := r.artist(a)
			if err != nil {
				return 0, err
			}
			if seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			c.Artists = append(c.Artists, persistence.CreditArtist{ArtistID: e.ID, CreditedName: a.Name, MBID: a.MBID})
			names = append(names, a.Name)
		}
		c.DisplayName = strings.Join(names, ", ")
		if id, err = r.tx.CreateCredit(r.ctx, c); err != nil {
			return 0, err
		}
	}
	r.credits[res.Credit] = id
	return id, nil
}
