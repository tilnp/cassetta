package stats

import (
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
)

// A request that read the generation before a write misses without dropping what the newer generation stored: the
// totals warmed after a sync survive a slow dashboard read that began before it.
func TestCacheStaleGetKeepsNewerEntries(t *testing.T) {
	c := newCache(8, DefaultCacheBytes)
	k, warm := cacheKey{op: "totals", account: 1}, persistence.Totals{Plays: 2}
	c.put(2, k, warm)
	if _, ok := c.get(1, k); ok {
		t.Fatal("a read at generation 1 hit an entry of generation 2")
	}
	if v, ok := c.get(2, k); !ok || v != warm {
		t.Fatalf("generation 2 after a stale read: %v, %v", v, ok)
	}
	c.put(1, k, persistence.Totals{Plays: 1})
	if v, _ := c.get(2, k); v != warm {
		t.Fatalf("a stale put replaced the entry: %v", v)
	}
}

// heapNow is the memory in use after a collection.
func heapNow() int64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) //nolint:gosec // far below 2^63
}

// The cache keeps a bounded amount of memory, however long its entries are: twenty years of days, or names and credits of
// the longest kind (ADR-0013).
func TestCacheIsBoundedInBytes(t *testing.T) {
	long := func(i int) string { return strings.Repeat("n", 10_000) + strconv.Itoa(i) }
	for name, value := range map[string]func(i int) any{
		"heatmaps": func(int) any { return make([]persistence.DayCount, 20*365) },
		"charts": func(i int) any {
			c := persistence.Chart{Entries: make([]persistence.ChartEntry, 20)}
			for j := range c.Entries {
				c.Entries[j] = persistence.ChartEntry{Name: long(i), ArtistName: long(i), Credit: []persistence.CreditedArtist{{Name: long(i)}}}
			}
			return c
		},
		"credits": func(int) any {
			return persistence.Chart{Entries: []persistence.ChartEntry{{Credit: make([]persistence.CreditedArtist, 5_000)}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCache(DefaultCacheSize, DefaultCacheBytes)
			before := heapNow()
			for i := range DefaultCacheSize {
				c.put(1, cacheKey{op: name, start: int64(i)}, value(i))
			}
			if kept := heapNow() - before; kept > DefaultCacheBytes*5/4 {
				t.Errorf("the cache keeps %d MiB in %d entries, want about %d at most", kept>>20, len(c.items), DefaultCacheBytes>>20)
			} else if kept < DefaultCacheBytes/2 {
				t.Errorf("the cache keeps only %d MiB in %d entries", kept>>20, len(c.items))
			}
			if _, ok := c.get(1, cacheKey{op: name, start: DefaultCacheSize - 1}); !ok {
				t.Error("the newest entry is gone")
			}
		})
	}
}

// A result larger than the whole bound isn't kept and pushes nothing out; an entry that is replaced or dropped with its
// generation gives its bytes back.
func TestCacheBytesAreCounted(t *testing.T) {
	small, large := make([]persistence.DayCount, 100), make([]persistence.DayCount, 10_000)
	one, _ := sizeOf(small)
	c := newCache(DefaultCacheSize, 2*one)
	a, b, d := cacheKey{op: "a"}, cacheKey{op: "b"}, cacheKey{op: "d"}
	kept := func(k cacheKey) bool { _, ok := c.items[k]; return ok }

	c.put(1, a, small)
	c.put(1, b, large)
	if !kept(a) || kept(b) {
		t.Errorf("after a result over the bound: a kept %v, the large one %v", kept(a), kept(b))
	}
	for range 5 {
		c.put(1, a, small)
	}
	c.put(1, b, small)
	if !kept(a) || !kept(b) || c.bytes != 2*one {
		t.Errorf("two entries that fit: kept %v and %v, %d bytes, want %d", kept(a), kept(b), c.bytes, 2*one)
	}
	c.put(1, d, small)
	if kept(a) || !kept(b) || !kept(d) {
		t.Errorf("the third: kept %v, %v, %v; want the least recently used gone", kept(a), kept(b), kept(d))
	}
	c.put(2, a, small)
	if len(c.items) != 1 || c.bytes != one {
		t.Errorf("a new generation: %d entries of %d bytes, want 1 of %d", len(c.items), c.bytes, one)
	}
	c.put(2, b, "unknown")
	if kept(b) {
		t.Error("a result of an unknown size is kept")
	}
}

// A chart's covers count towards the bound (ADR-0013, ADR-0022).
func TestCacheCountsTheCovers(t *testing.T) {
	const mbid = "aaaaaaaa-0000-4000-8000-000000000001"
	without, _ := sizeOf(persistence.Chart{Entries: make([]persistence.ChartEntry, 1)})
	with, _ := sizeOf(persistence.Chart{Entries: []persistence.ChartEntry{{CoverMBID: mbid}}})
	if with-without != int64(len(mbid)) {
		t.Fatalf("a cover counts %d bytes, want %d", with-without, len(mbid))
	}
}
