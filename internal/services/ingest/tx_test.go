package ingest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// IngestTx runs a batch inside the caller's transaction: a full sync's swap ingests many batches in one, and a
// failure after them leaves nothing (ADR-0017).
func TestIngestTxRollsBackWithTheCallersTransaction(t *testing.T) {
	f := newFixture(t)
	boom := errors.New("boom")
	var first, second Result
	err := f.store.Write(t.Context(), func(tx persistence.Tx) error {
		var err error
		if first, err = f.svc.IngestTx(t.Context(), tx, 1, listen.OriginAPI, []listen.Raw{rawListen(100, "a", "A", "T")}); err != nil {
			return err
		}
		if second, err = f.svc.IngestTx(t.Context(), tx, 1, listen.OriginAPI, []listen.Raw{
			rawListen(100, "a", "A", "T"), rawListen(200, "b", "B", "U"),
		}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if first.Inserted != 1 || second.Inserted != 1 || second.Duplicates != 1 {
		t.Fatalf("results %+v, %+v: the second batch sees the first", first, second)
	}
	for _, table := range []string{"listens", "artists", "tracks", "credits", "artist_keys"} {
		if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM "+table); n[0] != "0" {
			t.Fatalf("%s has %s rows after the rollback", table, n[0])
		}
	}
	if gen, err := f.store.DBGeneration(t.Context()); err != nil || gen != 0 {
		t.Fatalf("db_generation %d, %v: a rolled-back batch bumped it", gen, err)
	}
}

// Committed, the same batches store what IngestBatch would.
func TestIngestTxCommits(t *testing.T) {
	f := newFixture(t)
	if err := f.store.Write(t.Context(), func(tx persistence.Tx) error {
		_, err := f.svc.IngestTx(t.Context(), tx, 1, listen.OriginAPI, []listen.Raw{rawListen(100, "a", "A", "T")})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM listens"); n[0] != "1" {
		t.Fatalf("%s listens", n[0])
	}
	if gen, _ := f.store.DBGeneration(t.Context()); gen != 1 {
		t.Fatalf("db_generation %d, want 1", gen)
	}
}

// creditsTx answers CreditArtists from memory.
type creditsTx struct {
	persistence.Tx
	credits map[int64][]persistence.CreditArtist
}

func (c creditsTx) CreditArtists(_ context.Context, id int64) ([]persistence.CreditArtist, error) {
	return c.credits[id], nil
}

// A re-map between two huge credits, which LB's own list can make (it isn't part of the listen limit), compares them in
// linear time: the swap of one listen must not hold the writer, and a shutdown, for minutes (A7).
func TestMovedBetweenHugeCredits(t *testing.T) {
	const n = 100_000
	tx := creditsTx{credits: map[int64][]persistence.CreditArtist{}}
	for i := range int64(n) {
		name := fmt.Sprint("Artist ", i)
		tx.credits[1] = append(tx.credits[1], persistence.CreditArtist{ArtistID: i, CreditedName: name})
		if i%2 == 1 { // spelled differently in the new credit
			name = fmt.Sprint("ARTIST ", i)
		}
		tx.credits[2] = append(tx.credits[2], persistence.CreditArtist{ArtistID: i, CreditedName: name})
	}
	slices.Reverse(tx.credits[2])
	b := &batchRun{ctx: t.Context(), tx: tx, stale: map[persistence.Stale]bool{}}
	start := time.Now()
	if err := b.moved(persistence.Resolution{TrackID: 1, CreditID: 1}, persistence.Resolution{TrackID: 1, CreditID: 2}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
	if len(b.stale) != n/2 || !b.stale[persistence.Stale{What: persistence.StaleArtistName, ID: 1}] {
		t.Fatalf("%d names queued, want the %d spelled differently", len(b.stale), n/2)
	}
}
