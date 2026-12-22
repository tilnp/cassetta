package ingest

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// peakHeap runs fn and returns the most live heap it held, in bytes: the heap is read right after a garbage
// collection, every few milliseconds, so garbage doesn't count, whenever the collector would have run. A peak between two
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
			case <-time.After(10 * time.Millisecond): // a collection holds fn up
			}
		}
	}()
	fn()
	close(stop)
	return <-done
}

// heapTolerance is how far apart the peaks of a small and an eight times larger input may be and still count as flat:
// far over the noise (well under 1 MiB), far under what the larger input would add in memory (9 KiB a row).
const heapTolerance = 3 << 20

// flatHeap fails unless work's peak heap is the same on rows rows of about 9 KiB each and on eight times as many. seed
// fills a new database with the rows, outside the measurement.
func flatHeap(t *testing.T, rows int, seed func(t *testing.T, f fixture, rows int), work func(t *testing.T, f fixture)) {
	t.Helper()
	peak := func(rows int) uint64 {
		f := newFixture(t)
		seed(t, f, rows)
		return peakHeap(func() { work(t, f) })
	}
	small, large := peak(rows), peak(8*rows)
	t.Logf("peak heap: %d KiB with %d rows, %d KiB with %d", small>>10, rows, large>>10, 8*rows)
	if large > small+heapTolerance {
		t.Fatalf("the peak heap grows with the rows: %d KiB with %d, %d KiB with %d", small>>10, rows, large>>10, 8*rows)
	}
}

// longName is an SQL expression: a name of about 9 KiB, another one for every n. Its letters take four bytes each, so
// that the credit split, whose work is per letter, stays fast under -race.
const longName = `printf('%06d ', n) || replace(hex(zeroblob(1125)), '0', char(66304))`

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
		rows int
		seed func(*testing.T, fixture, int)
		next listen.Raw // spells the entity another way, which makes a batch recount it
	}{
		"track":   {200, seedColumn("track_name"), withRelease(rawListen(10_000, "next", "A", "t"), "R", "V")},
		"release": {200, seedColumn("release_name"), withRelease(rawListen(10_000, "next", "A", "T"), "r", "V")},
		"artist": {200, func(t *testing.T, f fixture, rows int) {
			f.ingest(t, 1, listen.OriginExport, first)
			sqlExec(t, f.db, fmt.Sprintf(`WITH RECURSIVE c(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM c WHERE n < %d)
				INSERT INTO credits (id, raw_name, primary_artist_id, display_name)
				SELECT 100 + n, 'raw ' || n, primary_artist_id, display_name FROM c, credits WHERE id = 1`, rows),
				`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name)
				 SELECT c.id, 0, c.primary_artist_id, `+longName+` FROM (SELECT id, id - 100 AS n, primary_artist_id FROM credits WHERE id > 100) c`)
			copies(t, f.db, rows, map[string]string{"credit_id": "100 + n"})
		}, withRelease(rawListen(10_000, "next", "a", "T"), "R", "V")},
		// Fewer: the credit split is slow under -race.
		"album artist": {100, seedColumn("release_artist_name"), withRelease(rawListen(10_000, "next", "A", "T"), "R", "v")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			flatHeap(t, c.rows, c.seed, func(t *testing.T, f fixture) { f.ingest(t, 1, listen.OriginExport, c.next) })
		})
	}
}

// Recomputing a release's compilation flag reads its listens' inputs one at a time (A7).
func TestRecomputingACompilationUsesFlatMemory(t *testing.T) {
	first := withRelease(rawListen(1, "first", "A", "T"), "R", "V")
	flatHeap(t, 100, func(t *testing.T, f fixture, rows int) {
		f.ingest(t, 1, listen.OriginAPI, first)
		// Blank, each of another length: the cheapest distinct input to resolve.
		copies(t, f.db, rows, map[string]string{
			"release_artist_name": "substr(replace(hex(zeroblob(1500)), '0', char(12288)), 1, 3000 - n)",
		})
	}, func(t *testing.T, f fixture) {
		remapped := first
		remapped.Mapping.RecordingMBID = mbidRec
		if res := f.ingest(t, 1, listen.OriginAPI, remapped); res.Updated != 1 {
			t.Errorf("Result = %+v, want 1 updated", res)
		}
	})
}

// manyArtists are listens that each credit 1,000 artists of their own, in about 8 KiB; name formats an artist's number.
func manyArtists(listens int, name string) []listen.Raw {
	out := make([]listen.Raw, listens)
	for i := range out {
		artists := make([]string, 1000)
		for j := range artists {
			artists[j] = fmt.Sprintf(name, i*1000+j)
		}
		out[i] = rawListen(int64(i+1), name, strings.Join(artists, ", "), "T")
	}
	return out
}

// flatHeapOfArtists is flatHeap for listens of manyArtists: 5 of them, then 50. The caches are lowered to 2,000 entries.
func flatHeapOfArtists(t *testing.T, seed, work func(t *testing.T, f fixture, listens int)) {
	t.Helper()
	peak := func(listens int) uint64 {
		f := newFixture(t)
		f.svc.maxCached = 2000
		seed(t, f, listens)
		return peakHeap(func() { work(t, f, listens) })
	}
	small, large := peak(5), peak(50)
	t.Logf("peak heap: %d KiB with 5 listens, %d KiB with 50", small>>10, large>>10)
	if large > small+heapTolerance {
		t.Fatalf("the peak heap grows with the artists: %d KiB with 5,000, %d KiB with 50,000", small>>10, large>>10)
	}
}

// A batch's caches don't grow with the artists its listens credit: one name of 10 KiB can list over a thousand, so the
// bytes of a batch don't bound them. Both spellings: the second also queues every artist.
func TestABatchOfManyArtistsUsesFlatMemory(t *testing.T) {
	flatHeapOfArtists(t, func(*testing.T, fixture, int) {}, func(t *testing.T, f fixture, listens int) {
		for _, name := range []string{"a%d", "A%d"} {
			if _, err := f.svc.IngestBatch(t.Context(), 1, listen.OriginExport, manyArtists(listens, name)); err != nil {
				t.Error(err)
			}
		}
		wantCounts(t, f, listens*1000, listens*1000)
	})
}

// Nor does what a removal has to clean up and to queue.
func TestRemovingManyArtistsUsesFlatMemory(t *testing.T) {
	flatHeapOfArtists(t, func(t *testing.T, f fixture, listens int) {
		f.ingest(t, 1, listen.OriginExport, manyArtists(listens, "a%d")...)
	}, func(t *testing.T, f fixture, listens int) {
		ids := make([]int64, listens)
		for i := range ids {
			ids[i] = int64(i + 1)
		}
		if err := f.store.Write(t.Context(), func(tx persistence.Tx) error {
			n, err := f.svc.RemoveTx(t.Context(), tx, ids)
			if n != listens {
				t.Errorf("removed %d, want %d", n, listens)
			}
			return err
		}); err != nil {
			t.Error(err)
		}
		wantCounts(t, f, 0, listens*1000+listens) // their tracks too
	})
}

// wantCounts checks how many artists are stored and how many values are queued.
func wantCounts(t *testing.T, f fixture, artists, queued int) {
	t.Helper()
	got := sqlStrings(t, f.db, "SELECT (SELECT COUNT(*) FROM artists) || ' ' || (SELECT COUNT(*) FROM stale_entities)")
	if want := fmt.Sprintf("%d %d", artists, queued); got[0] != want {
		t.Errorf("artists and queued values: %s, want %s", got[0], want)
	}
}
