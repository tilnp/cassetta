package rewind

import (
	"runtime"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// What a scan says it takes is about what it takes: the bound on it is a bound on the memory.
func TestScansKnowTheirSize(t *testing.T) {
	const n = 60_000
	heap := func() int {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int(m.HeapAlloc) //nolint:gosec // far below 2^63
	}
	cat := Catalog{Credits: map[int64][]int64{}}
	for i := range int64(n) {
		cat.Credits[i] = []int64{i}
	}
	for name, scan := range map[string]interface {
		Add(p Play)
		Size() int
	}{"history": NewHistoryScan(cat), "all time": NewPeriodScan(cat, timeframe.AllTime), "week": NewPeriodScan(cat, timeframe.Week)} {
		before := heap()
		for i := range int64(n) { // everything different: tracks, albums, credits and artists
			scan.Add(Play{At: 1_700_000_000 + i, Track: i, Release: i + 1, Credit: i})
		}
		took := heap() - before
		if size := scan.Size(); size < took*2/3 || size > took*2 {
			t.Errorf("%s: says %d bytes, takes %d", name, size, took)
		}
		runtime.KeepAlive(scan)
	}
	runtime.KeepAlive(cat)
}
