package ingest

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/check"
)

// listenIDs are the ids of the stored listens with these msids.
func listenIDs(t *testing.T, f fixture, msids ...string) []int64 {
	t.Helper()
	ids := sqlStrings(t, f.db, "SELECT id FROM listens WHERE recording_msid IN ('"+strings.Join(msids, "','")+"') ORDER BY id")
	if len(ids) != len(msids) {
		t.Fatalf("%d listens for %d msids", len(ids), len(msids))
	}
	out := make([]int64, len(ids))
	for i, s := range ids {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = id
	}
	return out
}

func (f fixture) remove(t *testing.T, ids ...int64) (int, error) {
	t.Helper()
	var n int
	err := f.store.Write(t.Context(), func(tx persistence.Tx) error {
		var err error
		n, err = f.svc.RemoveTx(t.Context(), tx, ids)
		return err
	})
	return n, err
}

// TestRemoveTx: removing listens deletes what only they used (with keys and MBIDs), queues the display names
// and compilation flags they counted for, drops the MBIDs no listen carries any more, and leaves no invariant violation (ADR-0017).
func TestRemoveTx(t *testing.T) {
	t.Run("cleaned up once", func(t *testing.T) { testRemoveTx(t, maxCachedEntries) })
	t.Run("cleaned up after every listen", func(t *testing.T) { testRemoveTx(t, 1) })
}

func testRemoveTx(t *testing.T, maxCached int) {
	t.Helper()
	f := newFixture(t)
	f.svc.maxCached = maxCached
	mapped := rawListen(3, "c", "RÖYKSOPP", "EPLE")
	mapped.Mapping.RecordingMBID = mbidRec
	f.ingest(t, 1, listen.OriginExport,
		rawListen(1, "a", "Röyksopp", "Eple"), rawListen(2, "b", "Röyksopp", "Eple"),
		mapped, rawListen(4, "d", "RÖYKSOPP", "EPLE"), rawListen(5, "e", "RÖYKSOPP", "EPLE"),
		rawListen(6, "f", "Solo", "Only"),
		vaListen(7, "g", true), vaListen(8, "h", false))
	if got, want := names(t, f), []string{
		"artist A", "artist RÖYKSOPP", "artist Solo", "artist VA", "release Mix", "track EPLE", "track Only", "track T",
	}; !slices.Equal(got, want) {
		t.Fatalf("before: %q, want %q", got, want)
	}
	gen, _ := f.store.DBGeneration(t.Context())

	n, err := f.remove(t, listenIDs(t, f, "c", "d", "f", "g")...)
	if err != nil || n != 4 {
		t.Fatalf("removed %d, %v", n, err)
	}
	if after, _ := f.store.DBGeneration(t.Context()); after != gen+1 {
		t.Fatalf("db_generation %d → %d, want one bump", gen, after)
	}
	if err := f.svc.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, want := names(t, f), []string{
		"artist A", "artist Röyksopp", "artist VA", "release Mix", "track Eple", "track T",
	}; !slices.Equal(got, want) {
		t.Fatalf("after: %q, want %q (Solo gone, Röyksopp 2 plays to 1)", got, want)
	}
	if got := compilation(t, f); !slices.Equal(got, []string{"Mix 0"}) {
		t.Fatalf("compilation %q: the only Various Artists listen is gone", got)
	}
	if got := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM entity_mbids"); got[0] != "0" {
		t.Fatalf("%s MBIDs left: no listen carries one", got[0])
	}
	if got := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM artist_keys WHERE key LIKE '%solo%'"); got[0] != "0" {
		t.Fatalf("Solo's key stays")
	}
	if v, err := check.Run(t.Context(), f.store); err != nil || len(v) > 0 {
		t.Fatalf("violations %+v, %v", v, err)
	}
}

// Removing nothing changes nothing, not even db_generation.
func TestRemoveTxNothing(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, rawListen(1, "a", "A", "T"))
	gen, _ := f.store.DBGeneration(t.Context())
	if n, err := f.remove(t); err != nil || n != 0 {
		t.Fatalf("removed %d, %v", n, err)
	}
	if after, _ := f.store.DBGeneration(t.Context()); after != gen {
		t.Fatalf("db_generation %d → %d", gen, after)
	}
}

// An id that names no listen fails the call, so the caller's transaction rolls back whatever it removed.
func TestRemoveTxUnknownListen(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, rawListen(1, "a", "A", "T"))
	ids := listenIDs(t, f, "a")
	if _, err := f.remove(t, ids[0], ids[0]+100); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if got := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM listens"); got[0] != "1" {
		t.Fatalf("%s listens: the failed call removed one", got[0])
	}
}
