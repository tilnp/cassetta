package stats

import (
	"container/list"
	"context"
	"sync"
)

// DefaultCacheSize bounds the result cache: entries, each a chart page, a heatmap or totals.
const DefaultCacheSize = 1024

// cacheKey names a stored result: the operation, the account, the local_ts range and, for a chart, the page.
// Results don't depend on the role (totals hold both ways of counting) nor on the clock (a rolling preset's range
// moves with it, and today is applied after the read).
type cacheKey struct {
	op         string
	account    int64
	start, end int64
	limit, off int
	uncached   bool // a range that moves every second (the last 24 hours): never stored, only shared while it is read
}

type cacheEntry struct {
	key   cacheKey
	value any
}

// cache holds results of one db_generation (ADR-0013): a newer generation drops them, so any stats-changing write,
// also one by another process (a CLI rebuild), invalidates them. The generation only grows (a restore continues from
// the replaced database's), so an older one is a request that read it before a write: it misses and stores nothing,
// leaving the newer results, such as the totals just warmed, in place. At most size entries; the least recently used
// goes first. Values are shared: callers never modify them.
type cache struct {
	mu    sync.Mutex
	gen   int64
	size  int
	order *list.List // front: most recently used
	items map[cacheKey]*list.Element
}

func newCache(size int) *cache {
	return &cache{size: size, order: list.New(), items: map[cacheKey]*list.Element{}}
}

// at moves the cache to a newer generation gen, dropping everything. Callers hold mu and pass gen >= c.gen.
func (c *cache) at(gen int64) {
	if gen > c.gen {
		c.gen = gen
		c.order.Init()
		clear(c.items)
	}
}

func (c *cache) get(gen int64, k cacheKey) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen < c.gen {
		return nil, false
	}
	c.at(gen)
	e, ok := c.items[k]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(e)
	return e.Value.(cacheEntry).value, true
}

// put stores a result read at generation gen (read before the result, so the result is at least that new). A
// result of an older generation than the cache's is not stored.
func (c *cache) put(gen int64, k cacheKey, v any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen < c.gen {
		return
	}
	c.at(gen)
	if e, ok := c.items[k]; ok {
		e.Value = cacheEntry{key: k, value: v}
		c.order.MoveToFront(e)
		return
	}
	c.items[k] = c.order.PushFront(cacheEntry{key: k, value: v})
	for c.order.Len() > c.size {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.items, last.Value.(cacheEntry).key)
	}
}

// cached is read's result for k, from the cache when it holds one for the database's current generation, else from a read
// that every request for k at that generation shares.
func cached[T any](ctx context.Context, s *Service, k cacheKey, read func(context.Context) (T, error)) (T, error) {
	var zero T
	gen, err := s.store.DBGeneration(ctx)
	if err != nil {
		return zero, err
	}
	if v, ok := s.cache.get(gen, k); ok {
		return v.(T), nil // the key's op fixes the type
	}
	v, err := s.reads.do(ctx, readKey{gen, k}, func(ctx context.Context) (any, error) {
		if v, ok := s.cache.get(gen, k); ok { // stored by a read that ended since
			return v, nil
		}
		v, err := read(ctx)
		if err == nil && !k.uncached {
			s.cache.put(gen, k, v)
		}
		return v, err
	})
	if err != nil {
		return zero, err
	}
	return v.(T), nil
}
