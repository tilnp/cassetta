package sqlite

import (
	"context"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// QueueStale queues derived values to recount.
func (t *Tx) QueueStale(ctx context.Context, values []persistence.Stale) error {
	for _, v := range values {
		if err := t.q.QueueStale(ctx, sqlcgen.QueueStaleParams{What: string(v.What), EntityID: v.ID}); err != nil {
			return wrap("queue a stale value", err)
		}
	}
	return nil
}

// NextStale lists queued values after after.
func (t *Tx) NextStale(ctx context.Context, after persistence.Stale, limit int) ([]persistence.Stale, error) {
	rows, err := t.q.NextStale(ctx, sqlcgen.NextStaleParams{
		AfterWhat: string(after.What), AfterID: after.ID, Max: int64(limit),
	})
	if err != nil {
		return nil, wrap("next stale values", err)
	}
	out := make([]persistence.Stale, len(rows))
	for i, r := range rows {
		out[i] = persistence.Stale{What: persistence.StaleWhat(r.What), ID: r.EntityID}
	}
	return out, nil
}

// DropStale takes a value off the queue.
func (t *Tx) DropStale(ctx context.Context, value persistence.Stale) error {
	return wrap("drop a stale value", t.q.DropStale(ctx, sqlcgen.DropStaleParams{What: string(value.What), EntityID: value.ID}))
}
