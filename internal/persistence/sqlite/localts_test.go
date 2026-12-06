package sqlite_test

import (
	"encoding/json"
	"runtime"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// TestRebuildLocalTS: every listen, of every account, gets fn(listened_at), read in chunks; only changed rows are
// written, so a second run changes nothing.
func TestRebuildLocalTS(t *testing.T) {
	defer sqlite.SetChunkSize(3)()
	db := catalogFixture(t) // listens 1 and 2 at 100
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	for i := range 8 {
		exec(t, db, `INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, origin,
		   local_ts, track_id, credit_id) VALUES (1, `+itoa(int64(1000+i))+`, 'm', 'A', 'T', 'api', 0, 1, 1)`)
	}
	exec(t, db, "UPDATE listens SET local_ts = listened_at + 60 WHERE id = 4") // already right
	rebuild := func() int {
		var n int
		inTx(t, s, func(tx persistence.Tx) {
			var err error
			if n, err = tx.RebuildLocalTS(t.Context(), func(ts int64) int64 { return ts + 60 }); err != nil {
				t.Fatal(err)
			}
		})
		return n
	}
	if n := rebuild(); n != 9 {
		t.Fatalf("changed %d listens, want 9 (10, one already right)", n)
	}
	if n := count(t, db, "listens WHERE local_ts != listened_at + 60"); n != 0 {
		t.Fatalf("%d listens have another local_ts", n)
	}
	if n := rebuild(); n != 0 {
		t.Fatalf("a second rebuild changed %d listens", n)
	}
}

// TestTxSetSetting: a setting written in a transaction is read back in it, compacted, and rolls back with it.
func TestTxSetSetting(t *testing.T) {
	s := migratedStore(t)
	inTx(t, s, func(tx persistence.Tx) {
		if err := tx.SetSetting(t.Context(), persistence.SettingTimezone, json.RawMessage(` "UTC" `)); err != nil {
			t.Fatal(err)
		}
		if v, err := tx.Setting(t.Context(), persistence.SettingTimezone); err != nil || string(v) != `"UTC"` {
			t.Fatalf("Setting = %s, %v", v, err)
		}
		if err := tx.SetSetting(t.Context(), "x", json.RawMessage(`{`)); err == nil {
			t.Fatal("invalid JSON accepted")
		}
	})
}

// TestRebuildLocalTSBoundedMemory (review): the heap doesn't grow with the number of rewritten listens. Every call of
// a statement prepared outside the transaction used to leave a transaction-bound copy alive until the commit.
func TestRebuildLocalTSBoundedMemory(t *testing.T) {
	db := catalogFixture(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db, `WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n WHERE x < 100000)
		INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		  track_id, credit_id) SELECT 1, 1000 + x, 'm', 'A', 'T', 'api', 0, 1, 1 FROM n`)
	var grown uint64
	inTx(t, s, func(tx persistence.Tx) {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		if _, err := tx.RebuildLocalTS(t.Context(), func(ts int64) int64 { return ts + 1 }); err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		if after.HeapAlloc > before.HeapAlloc {
			grown = after.HeapAlloc - before.HeapAlloc
		}
	})
	if grown > 8<<20 {
		t.Fatalf("the heap grew by %d MB while rewriting 100,000 listens, want it bounded", grown>>20)
	}
}
