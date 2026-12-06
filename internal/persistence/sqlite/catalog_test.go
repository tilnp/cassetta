package sqlite_test

import (
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/resolve"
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

func TestCredits(t *testing.T) {
	db := migrated(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	id := resolve.CreditIdentity{RawName: "A, B", ArtistNames: `["A","B"]`, MBArtists: "", TitleFeats: ""}
	inTx(t, s, func(tx persistence.Tx) {
		if _, found, err := tx.CreditByIdentity(t.Context(), id); err != nil || found {
			t.Fatalf("CreditByIdentity on an empty catalog: found %v, err %v", found, err)
		}
		a, _ := tx.CreateArtist(t.Context(), "a", "A", now)
		b, _ := tx.CreateArtist(t.Context(), "b", "B", now)
		c, err := tx.CreateCredit(t.Context(), persistence.NewCredit{
			Identity: id, DisplayName: "A, B", MBMatch: "none",
			Artists: []persistence.CreditArtist{{ArtistID: a.ID, CreditedName: "A", MBID: "mbid-a"}, {ArtistID: b.ID, CreditedName: "B"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		got, found, err := tx.CreditByIdentity(t.Context(), id)
		if err != nil || !found || got != c {
			t.Fatalf("CreditByIdentity = %d %v %v, want %d", got, found, err, c)
		}
		other := id
		other.TitleFeats = `["C"]`
		if _, found, _ := tx.CreditByIdentity(t.Context(), other); found {
			t.Fatal("another identity found the credit")
		}
		if _, err := tx.CreateCredit(t.Context(), persistence.NewCredit{
			Identity: id, DisplayName: "A", MBMatch: "none", Artists: []persistence.CreditArtist{{ArtistID: a.ID, CreditedName: "A"}},
		}); err == nil {
			t.Fatal("a second credit with the same identity was created")
		}
		if _, err := tx.CreateCredit(t.Context(), persistence.NewCredit{Identity: other, DisplayName: "", MBMatch: "none"}); err == nil {
			t.Fatal("a credit without artists was created")
		}
	})
	got := queryStrings(t, db, `SELECT c.primary_artist_id || ' ' || c.display_name || ' ' || c.mb_match || ' ' ||
		ca.position || ' ' || ca.artist_id || ' ' || ca.credited_name || ' ' || coalesce(ca.mbid, '-')
		FROM credits c JOIN credit_artists ca ON ca.credit_id = c.id ORDER BY ca.position`)
	want := []string{"1 A, B none 0 1 A mbid-a", "1 A, B none 1 2 B -"}
	if !slices.Equal(got, want) {
		t.Fatalf("credit rows:\n got %q\nwant %q", got, want)
	}
}
