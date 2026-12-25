package stats

import (
	"context"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

// Results are the computed statistics this process keeps, and the reads that compute more of them (ADR-0013). Rewind keeps
// its parts here too (ADR-0033), so one bound holds for all of them.
type Results struct {
	store    persistence.GenerationReader
	stopping context.Context // see Options
	cache    *cache
	reads    sharedReads
}

// Results are the service's, for Rewind.
func (s *Service) Results() *Results { return s.results }

// Key names a result that isn't one of this package's: what it is, and what it was read for. Results of a role, or of a
// moment, must not be kept under one.
type Key struct {
	Op                  string
	Account, Start, End int64
}

// Sized is a result that knows about how much memory its slices and strings take, in bytes.
type Sized interface {
	Size() int
}

// Cached is read's result for k: kept from before while the database's generation is the same, else from a read that every
// request for k at that generation shares. Results are shared: callers never modify them. A read runs under a context of its
// own, which ends when its last caller has left.
func Cached[T Sized](ctx context.Context, r *Results, k Key, read func(context.Context) (T, error)) (T, error) {
	return cached(ctx, r, cacheKey{op: k.Op, account: k.Account, start: k.Start, end: k.End}, read)
}

// Answer runs a request's read under a context that ends when it may go on no longer: after AnswerLimit or once the server is
// told to stop (errs.ErrUnavailable both), or when the client hangs up.
func Answer[T any](ctx context.Context, r *Results, read func(context.Context) (T, error)) (T, error) {
	return answer(ctx, r, read)
}

// cached is read's result for k, from the cache when it holds one for the database's current generation, else from a read
// that every request for k at that generation shares.
func cached[T any](ctx context.Context, r *Results, k cacheKey, read func(context.Context) (T, error)) (T, error) {
	var zero T
	gen, err := r.store.DBGeneration(ctx)
	if err != nil {
		return zero, err
	}
	if v, ok := r.cache.get(gen, k); ok {
		return v.(T), nil // the key's op fixes the type
	}
	v, err := r.reads.do(ctx, readKey{gen, k}, func(ctx context.Context) (any, error) {
		if v, ok := r.cache.get(gen, k); ok { // stored by a read that ended since
			return v, nil
		}
		v, err := read(ctx)
		if err == nil && !k.uncached {
			r.cache.put(gen, k, v)
		}
		return v, err
	})
	if err != nil {
		return zero, err
	}
	return v.(T), nil
}

// answer is Answer. A query that is ended while it runs fails with an error of SQLite's own, so once the context has ended its
// error counts.
func answer[T any](ctx context.Context, r *Results, read func(context.Context) (T, error)) (T, error) {
	var out T
	err := boundwait.Do(ctx, r.stopping, AnswerLimit, func(ctx context.Context) (err error) {
		if out, err = read(ctx); err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	})
	if err != nil {
		var none T
		return none, err
	}
	return out, nil
}
