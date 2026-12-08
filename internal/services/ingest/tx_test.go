package ingest

import (
	"errors"
	"testing"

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
