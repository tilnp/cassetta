package sqlite_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

func TestSpellings(t *testing.T) {
	db := catalogFixture(t) // listens 1 (account 1, t=100) and 2 (account 2, t=100) of track 1, release 1, credit 1
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`UPDATE listens SET release_name = 'R', release_artist_name = 'A, B'`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'a', 1, 'a')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 1, 'a')`,
		`INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, release_name,
		   release_artist_name, origin, local_ts, track_id, release_id, credit_id) VALUES
		   (1, 50, 'm', 'a', 'T', 'r', 'a', 'api', 50, 1, 1, 2),
		   (1, 60, 'm', 'a', 't', 'r', NULL, 'api', 60, 1, 1, 2),
		   (1, 70, 'm', 'a', 't', NULL, NULL, 'api', 70, 1, NULL, 2)`)
	str := func(sp []persistence.Spelling) []string {
		var out []string
		for _, x := range sp {
			out = append(out, x.Name+":"+itoa(x.Plays)+"@"+itoa(x.FirstHeard))
		}
		slices.Sort(out)
		return out
	}
	inTx(t, s, func(tx persistence.Tx) {
		for _, c := range []struct {
			kind persistence.Kind
			id   int64
			want []string
		}{
			{persistence.KindTrack, 1, []string{"T:3@50", "t:2@60"}},
			{persistence.KindRelease, 1, []string{"R:2@100", "r:2@50"}},
			{persistence.KindArtist, 1, []string{"A:2@100", "a:3@50"}},
			{persistence.KindArtist, 2, []string{"B:2@100"}},
			{persistence.KindTrack, 99, nil},
		} {
			sp, err := tx.Spellings(t.Context(), c.kind, c.id)
			if err != nil || !slices.Equal(str(sp), c.want) {
				t.Errorf("%s %d: %q, %v; want %q", c.kind, c.id, str(sp), err, c.want)
			}
		}
		sp, err := tx.AlbumArtistSpellings(t.Context(), 1)
		if want := []string{"A, B:2@100", "a:1@50"}; err != nil || !slices.Equal(str(sp), want) {
			t.Errorf("album artist spellings %q, %v; want %q", str(sp), err, want)
		}
		if _, err := tx.Spellings(t.Context(), "label", 1); err == nil {
			t.Error("an unknown kind was accepted")
		}
		for _, k := range []persistence.Kind{persistence.KindArtist, persistence.KindTrack, persistence.KindRelease} {
			if err := tx.SetDisplayName(t.Context(), k, 1, "New"); err != nil {
				t.Fatal(err)
			}
		}
	})
	exec(t, db, `UPDATE tracks SET title_locked = 1, title = 'Locked'`)
	inTx(t, s, func(tx persistence.Tx) {
		if err := tx.SetDisplayName(t.Context(), persistence.KindTrack, 1, "Other"); err != nil {
			t.Fatal(err)
		}
	})
	got := queryStrings(t, db, `SELECT (SELECT name FROM artists WHERE id = 1) || (SELECT title FROM releases WHERE id = 1) ||
		(SELECT title FROM tracks WHERE id = 1)`)
	if want := []string{"NewNewLocked"}; !slices.Equal(got, want) {
		t.Fatalf("names %q, want %q", got, want)
	}
}

// TestArtistIsCredited: credited means a credit with listens, as Spellings counts it; an orphan credit (before the
// cleanup) doesn't count.
func TestArtistIsCredited(t *testing.T) {
	db := catalogFixture(t) // credit 1 credits artists 1 and 2 and has listens
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`INSERT INTO artists (id, name, created_at) VALUES (3, 'C', 0), (4, 'D', 0)`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'C', 3, 'C')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 3, 'C')`)
	inTx(t, s, func(tx persistence.Tx) {
		for id, want := range map[int64]bool{1: true, 2: true, 3: false, 4: false} {
			if got, err := tx.ArtistIsCredited(t.Context(), id); err != nil || got != want {
				t.Errorf("artist %d: %v, %v; want %v", id, got, err, want)
			}
		}
	})
}

func TestCreditArtistsAndReleaseArtist(t *testing.T) {
	db := catalogFixture(t) // credit 1: artists 1 'A', 2 'B'; release 1 by artist 1
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	inTx(t, s, func(tx persistence.Tx) {
		got, err := tx.CreditArtists(t.Context(), 1)
		want := []persistence.CreditArtist{{ArtistID: 1, CreditedName: "A"}, {ArtistID: 2, CreditedName: "B"}}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("CreditArtists = %+v, %v; want %+v", got, err, want)
		}
		if id, err := tx.ReleaseArtist(t.Context(), 1); err != nil || id != 1 {
			t.Errorf("ReleaseArtist = %d, %v", id, err)
		}
		if _, err := tx.ReleaseArtist(t.Context(), 99); err == nil {
			t.Error("ReleaseArtist of a missing release: no error")
		}
	})
}
