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

// The result needs memory of its own, for the best duo, and a period's parts keep their top artists, every equal of the tenth: the
// scan counts both before they are taken.
func TestScansCountWhatTheResultNeeds(t *testing.T) {
	cat := Catalog{Credits: map[int64][]int64{}}
	many := NewPeriodScan(cat, timeframe.Week)
	for id := range int64(50_000) { // different credits of the same thousand artists
		for i := range int64(maxDuoArtists) {
			cat.Credits[id] = append(cat.Credits[id], (id*7+i*(1+id%5))%1000)
		}
		many.Add(Play{At: 1_700_000_000 + id, Track: 1, Credit: id})
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := many.Result(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if took, size := int(after.TotalAlloc-before.TotalAlloc), many.Size(); took > size { //nolint:gosec // far below 2^63
		t.Errorf("the duo took %d bytes, the scan said %d for everything", took, size)
	}

	const artists, years = 1000, 50
	all := make([]int64, artists)
	for i := range all {
		all[i] = int64(i) + 1
	}
	equals := NewPeriodScan(Catalog{Credits: map[int64][]int64{1: all}}, timeframe.AllTime)
	for y := range int64(years) {
		equals.Add(Play{At: y * 366 * timeframe.SecondsPerDay, Track: 1, Credit: 1})
	}
	if size := equals.Size(); size < 8*artists*(years-1) {
		t.Errorf("%d bytes, without the %d artists of each year", size, artists)
	}
}

// A history's result is what the scan holds, not a copy of it: gaps can be most of what an import made for it takes.
func TestHistoryResultCopiesNothing(t *testing.T) {
	const artists, visits = 1000, 60
	all := make([]int64, artists)
	for i := range all {
		all[i] = int64(i) + 1
	}
	scan := NewHistoryScan(Catalog{Credits: map[int64][]int64{1: all}})
	for i := range int64(playsBefore + visits) { // each after the tenth is a return after half a year
		scan.Add(Play{At: i * 200 * timeframe.SecondsPerDay, Track: 1, Credit: 1})
	}
	size := scan.Size()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	h := scan.Result()
	runtime.ReadMemStats(&after)
	if want := artists * (visits - playsAfter + 1); len(h.Gaps) != want { // the last ones aren't followed by enough plays
		t.Errorf("%d gaps, want %d", len(h.Gaps), want)
	}
	if took := int(after.TotalAlloc - before.TotalAlloc); took > size/20 { //nolint:gosec // far below 2^63
		t.Errorf("the result took %d bytes more, the scan %d", took, size)
	}
}
