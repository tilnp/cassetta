package ingest

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// peakHeap runs fn and returns the most live heap it held, in bytes: the heap is read right after a garbage
// collection, over and over, so garbage doesn't count, whenever the collector would have run. A peak between two
// reads can be missed, which hides growth but never invents any. Not for parallel tests.
func peakHeap(fn func()) uint64 {
	stop, done := make(chan struct{}), make(chan uint64)
	go func() {
		var peak uint64
		for {
			var m runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&m)
			peak = max(peak, m.HeapAlloc)
			select {
			case <-stop:
				done <- peak
				return
			default:
			}
		}
	}()
	fn()
	close(stop)
	return <-done
}

// heapTolerance is how far apart the peaks of a small and an eight times larger input may be and still count as flat:
// far over the noise, far under what the larger input takes in memory (about 28 MiB).
const heapTolerance = 8 << 20

// flatHeap fails unless work's peak heap is the same on 400 rows and on 3,200 of about 9 KiB each. seed fills a new
// database with the rows, outside the measurement.
func flatHeap(t *testing.T, seed func(t *testing.T, f fixture, rows int), work func(t *testing.T, f fixture)) {
	t.Helper()
	peak := func(rows int) uint64 {
		f := newFixture(t)
		seed(t, f, rows)
		return peakHeap(func() { work(t, f) })
	}
	small, large := peak(400), peak(3200)
	t.Logf("peak heap: %d KiB with 400 rows, %d KiB with 3,200", small>>10, large>>10)
	if large > small+heapTolerance {
		t.Fatalf("the peak heap grows with the rows: %d KiB with 400, %d KiB with 3,200", small>>10, large>>10)
	}
}

// longName is an SQL expression: a name of about 9 KiB, another one for every n.
const longName = `printf('%06d ', n) || substr(hex(zeroblob(4500)), 1, 9000)`

// copies inserts rows copies of listen 1, each a second later than the last, with the columns in set changed: SQL
// expressions over n, the copy's number.
func copies(t *testing.T, db *sqlite.DB, rows int, set map[string]string) {
	t.Helper()
	cols, values := "", ""
	for _, c := range sqlStrings(t, db, "SELECT name FROM pragma_table_info('listens') WHERE name != 'id'") {
		v, ok := set[c]
		switch {
		case ok:
		case c == "listened_at", c == "local_ts":
			v = c + " + n"
		default:
			v = c
		}
		cols, values = cols+", "+c, values+", "+v
	}
	sqlExec(t, db, fmt.Sprintf(`WITH RECURSIVE c(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM c WHERE n < %d)
		INSERT INTO listens (%s) SELECT %s FROM c, listens WHERE id = 1`, rows, cols[2:], values[2:]))
}

// Recounting an entity's name holds none of its other spellings in memory, however many there are (A7): the largest
// export the limits allow holds 400,000 listens of one track, each spelled its own way in 10 KiB.
func TestRecountingANameUsesFlatMemory(t *testing.T) {
	first := withRelease(rawListen(1, "first", "A", "T"), "R", "V")
	seedColumn := func(column string) func(*testing.T, fixture, int) {
		return func(t *testing.T, f fixture, rows int) {
			f.ingest(t, 1, listen.OriginExport, first)
			copies(t, f.db, rows, map[string]string{column: longName})
		}
	}
	cases := map[string]struct {
		seed func(*testing.T, fixture, int)
		next listen.Raw // spells the entity another way, which makes a batch recount it
	}{
		"track":   {seedColumn("track_name"), withRelease(rawListen(10_000, "next", "A", "t"), "R", "V")},
		"release": {seedColumn("release_name"), withRelease(rawListen(10_000, "next", "A", "T"), "r", "V")},
		"artist": {func(t *testing.T, f fixture, rows int) {
			f.ingest(t, 1, listen.OriginExport, first)
			sqlExec(t, f.db, fmt.Sprintf(`WITH RECURSIVE c(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM c WHERE n < %d)
				INSERT INTO credits (id, raw_name, primary_artist_id, display_name)
				SELECT 100 + n, 'raw ' || n, primary_artist_id, display_name FROM c, credits WHERE id = 1`, rows),
				`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name)
				 SELECT c.id, 0, c.primary_artist_id, `+longName+` FROM (SELECT id, id - 100 AS n, primary_artist_id FROM credits WHERE id > 100) c`)
			copies(t, f.db, rows, map[string]string{"credit_id": "100 + n"})
		}, withRelease(rawListen(10_000, "next", "a", "T"), "R", "V")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			flatHeap(t, c.seed, func(t *testing.T, f fixture) { f.ingest(t, 1, listen.OriginExport, c.next) })
		})
	}
}
