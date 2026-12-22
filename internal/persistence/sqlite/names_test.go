package sqlite_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// TestWinningSpelling: the most listens win, over every account; a tie goes to the spelling heard first, then to the
// bytewise smallest (ADR-0010).
func TestWinningSpelling(t *testing.T) {
	db := catalogFixture(t) // listens 1 (account 1, t=100) and 2 (account 2, t=100) of track 1, release 1, credit 1
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`UPDATE listens SET release_name = 'R', release_artist_name = 'A, B'`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'a', 1, 'a')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 1, 'a')`,
		`INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, release_name,
		   release_artist_name, origin, local_ts, track_id, release_id, credit_id) VALUES
		   (1, 50, 'm', 'a', 'T', 'r', 'a', 'api', 50, 1, 1, 2),
		   (1, 60, 'm', 'a', 't', 'r', 'a • c', 'api', 60, 1, 1, 2),
		   (1, 70, 'm', 'a', 't', NULL, NULL, 'api', 70, 1, NULL, 2)`,
		`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (2, 1, 'X', 0)`,
		// Bytewise É (c3 89) comes before é (c3 a9) and ê (c3 aa).
		`INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts, track_id,
		   credit_id) VALUES (1, 80, 'x', 'a', char(234), 'api', 80, 2, 2), (1, 80, 'y', 'a', char(201), 'api', 80, 2, 2),
		   (1, 80, 'z', 'a', char(233), 'api', 80, 2, 2)`)
	inTx(t, s, func(tx persistence.Tx) {
		for _, c := range []struct {
			kind persistence.Kind
			id   int64
			want string // "" for none
		}{
			{persistence.KindTrack, 1, "T"},      // T 3 listens, t 2
			{persistence.KindRelease, 1, "r"},    // R 2 listens from 100, r 2 from 50
			{persistence.KindArtist, 1, "a"},     // A 2 listens, a 3
			{persistence.KindArtist, 2, "B"},     // B 2 listens
			{persistence.KindTrack, 2, "\u00c9"}, // three spellings, one listen each, at the same second
			{persistence.KindTrack, 99, ""},
			{persistence.KindRelease, 99, ""},
			{persistence.KindArtist, 99, ""},
		} {
			name, found, err := tx.WinningSpelling(t.Context(), c.kind, c.id)
			if err != nil || name != c.want || found != (c.want != "") {
				t.Errorf("%s %d: %q, %v, %v; want %q", c.kind, c.id, name, found, err, c.want)
			}
		}
		// "A, B" gives A 2 listens from 100, "a" gives a 2 from 50; a blank string names nobody.
		for id, want := range map[int64]string{1: "a", 2: ""} {
			name, found, err := tx.WinningAlbumArtist(t.Context(), id, credits.DefaultRules())
			if err != nil || name != want || found != (want != "") {
				t.Errorf("album artist %d: %q, %v, %v; want %q", id, name, found, err, want)
			}
		}
		if _, _, err := tx.WinningSpelling(t.Context(), "label", 1); err == nil {
			t.Error("an unknown kind was accepted")
		}
		for _, k := range []persistence.Kind{persistence.KindArtist, persistence.KindTrack, persistence.KindRelease} {
			for _, want := range []bool{true, false} { // the second time it is that name already
				if changed, err := tx.SetDisplayName(t.Context(), k, 1, "New"); err != nil || changed != want {
					t.Fatalf("%s: changed %v, %v; want %v", k, changed, err, want)
				}
			}
		}
	})
	exec(t, db, `UPDATE tracks SET title_locked = 1, title = 'Locked'`)
	inTx(t, s, func(tx persistence.Tx) {
		if changed, err := tx.SetDisplayName(t.Context(), persistence.KindTrack, 1, "Other"); err != nil || changed {
			t.Fatalf("a locked title: changed %v, %v", changed, err)
		}
	})
	got := queryStrings(t, db, `SELECT (SELECT name FROM artists WHERE id = 1) || (SELECT title FROM releases WHERE id = 1) ||
		(SELECT title FROM tracks WHERE id = 1)`)
	if want := []string{"NewNewLocked"}; !slices.Equal(got, want) {
		t.Fatalf("names %q, want %q", got, want)
	}
}

// TestArtistIsCredited: credited means a credit with listens, as WinningSpelling counts it; an orphan credit (before the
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

// sqlcArg is an argument sqlc names.
var sqlcArg = regexp.MustCompile(`sqlc\.arg\(\w+\)`)

// No name query reads all of an account's listens for one entity. A new database has no planner statistics until its
// first import ends, and without them SQLite would lead with the listens, so each name cost more with every listen
// stored (A7).
func TestNameQueriesLeadWithTheEntity(t *testing.T) {
	queries, err := os.ReadFile("queries/names.sql")
	if err != nil {
		t.Fatal(err)
	}
	db := catalogFixture(t)
	checked := 0
	for _, q := range strings.Split(string(queries), "-- name: ")[1:] {
		name, query, _ := strings.Cut(q, "\n")
		query, _, _ = strings.Cut(query, ";")
		if !strings.Contains(query, "listens") {
			continue
		}
		checked++
		query = sqlcArg.ReplaceAllString(query, "?")
		args := make([]any, strings.Count(query, "?"))
		for i := range args {
			args[i] = 1
		}
		for _, step := range planSteps(t, db, query, args...) {
			if strings.HasPrefix(step, "SCAN l") || strings.HasSuffix(step, "(account_id=?)") {
				t.Errorf("%s reads every listen: %s", name, step)
			}
			if step == "SCAN r" {
				t.Errorf("%s reads every release: %s", name, step)
			}
		}
	}
	if checked != 5 {
		t.Fatalf("checked %d queries, want 5", checked)
	}
}

// planSteps lists the steps of a query's plan.
func planSteps(t *testing.T, db *sqlite.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.Write.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var steps []string
	for rows.Next() {
		var id, parent, unused int
		var step string
		if err := rows.Scan(&id, &parent, &unused, &step); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, step)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return steps
}
