package stats

import (
	"container/list"
	"context"
	"sync"
	"unsafe" // Sizeof only

	"github.com/tilnp/cassetta/internal/persistence"
)

// DefaultCacheSize bounds the result cache: entries, each a chart page, a heatmap or totals.
const DefaultCacheSize = 1024

// DefaultCacheBytes bounds the memory of those results (sizeOf).
const DefaultCacheBytes = 32 << 20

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
	bytes int64 // sizeOf(value)
}

// sizeOf is about how much memory a result takes, and the entry that keeps it: its slices and strings. ok is false for a
// type it doesn't know, which is then not kept.
func sizeOf(value any) (bytes int64, ok bool) {
	const entry = 512 // the entry, its key, its place in the list and the map, and a value without slices
	size := entry
	switch v := value.(type) {
	case persistence.Totals:
	case []persistence.DayCount:
		size += cap(v) * int(unsafe.Sizeof(persistence.DayCount{}))
	case persistence.Chart:
		size += cap(v.Entries) * int(unsafe.Sizeof(persistence.ChartEntry{}))
		for _, e := range v.Entries {
			size += len(e.Name) + len(e.ArtistName) + len(e.CoverMBID) + cap(e.Credit)*int(unsafe.Sizeof(persistence.CreditedArtist{}))
			for _, a := range e.Credit {
				size += len(a.Name)
			}
		}
	default:
		return 0, false
	}
	return int64(size), true
}

// cache holds results of one db_generation (ADR-0013): a newer generation drops them, so any stats-changing write,
// also one by another process (a CLI rebuild), invalidates them. The generation only grows (a restore continues from
// the replaced database's), so an older one is a request that read it before a write: it misses and stores nothing,
// leaving the newer results, such as the totals just warmed, in place. At most size entries of maxBytes together; the
// least recently used goes first, and a result larger than maxBytes isn't kept. Values are shared: callers never modify
// them.
type cache struct {
	mu       sync.Mutex
	gen      int64
	size     int
	maxBytes int64
	bytes    int64      // of all entries
	order    *list.List // front: most recently used
	items    map[cacheKey]*list.Element
}

func newCache(size int, maxBytes int64) *cache {
	return &cache{size: size, maxBytes: maxBytes, order: list.New(), items: map[cacheKey]*list.Element{}}
}

// at moves the cache to a newer generation gen, dropping everything. Callers hold mu and pass gen >= c.gen.
func (c *cache) at(gen int64) {
	if gen > c.gen {
		c.gen = gen
		c.bytes = 0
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
	bytes, ok := sizeOf(v)
	if !ok || bytes > c.maxBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen < c.gen {
		return
	}
	c.at(gen)
	if e, ok := c.items[k]; ok {
		c.drop(e)
	}
	c.items[k] = c.order.PushFront(cacheEntry{key: k, value: v, bytes: bytes})
	c.bytes += bytes
	for c.order.Len() > c.size || c.bytes > c.maxBytes {
		c.drop(c.order.Back())
	}
}

// drop removes an entry. Callers hold mu.
func (c *cache) drop(e *list.Element) {
	old := c.order.Remove(e).(cacheEntry)
	delete(c.items, old.key)
	c.bytes -= old.bytes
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
