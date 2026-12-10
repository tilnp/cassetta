package stats

import "testing"

// A request that read the generation before a write misses without dropping what the newer generation stored: the
// totals warmed after a sync survive a slow dashboard read that began before it.
func TestCacheStaleGetKeepsNewerEntries(t *testing.T) {
	c := newCache(8)
	k := cacheKey{op: "totals", account: 1}
	c.put(2, k, "warm at 2")
	if _, ok := c.get(1, k); ok {
		t.Fatal("a read at generation 1 hit an entry of generation 2")
	}
	if v, ok := c.get(2, k); !ok || v != "warm at 2" {
		t.Fatalf("generation 2 after a stale read: %v, %v", v, ok)
	}
	c.put(1, k, "stale")
	if v, _ := c.get(2, k); v != "warm at 2" {
		t.Fatalf("a stale put replaced the entry: %v", v)
	}
}
