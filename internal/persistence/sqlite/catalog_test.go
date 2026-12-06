package sqlite_test

import (
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var now = time.Unix(1_700_000_000, 0)

// inTx runs fn in one write transaction of a fresh migrated store and fails the test on an error.
func inTx(t *testing.T, s *sqlite.Store, fn func(tx persistence.Tx)) {
	t.Helper()
	if err := s.Write(t.Context(), func(tx persistence.Tx) error { fn(tx); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestArtistByKey(t *testing.T) {
	s := migratedStore(t)
	inTx(t, s, func(tx persistence.Tx) {
		if _, found, err := tx.ArtistByKey(t.Context(), "björk"); err != nil || found {
			t.Fatalf("ArtistByKey on an empty catalog: found %v, err %v", found, err)
		}
		a, err := tx.CreateArtist(t.Context(), "björk", "Björk", now)
		if err != nil || a.ID == 0 || a.Name != "Björk" || a.Locked {
			t.Fatalf("CreateArtist = %+v, %v", a, err)
		}
		got, found, err := tx.ArtistByKey(t.Context(), "björk")
		if err != nil || !found || got != a {
			t.Fatalf("ArtistByKey = %+v %v %v, want %+v", got, found, err, a)
		}
		if _, err := tx.CreateArtist(t.Context(), "björk", "BJÖRK", now); err == nil {
			t.Fatal("a second artist with a taken key was created")
		}
	})
}
