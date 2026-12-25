package sqlite_test

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// ADR-0022: a chart's entries carry the MBID of their cover, "" without one; a track's or an artist's never from an album
// that is hidden, or filed under a hidden artist, as it is when the chart is read.
func TestChartsCarryCovers(t *testing.T) {
	db, listen := coverCatalog(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	for i := range int64(3) {
		listen(1, 100+i, 1, 1, coverA, 0)
	}
	listen(1, 200, 2, 3, coverB, 0) // release 3 is filed under the hidden artist 2
	listen(1, 300, 2, 4, "", 0)
	exec(t, db,
		`INSERT INTO release_covers (release_id, mbid) VALUES (1, '`+coverA+`'), (3, '`+coverB+`')`,
		`INSERT INTO track_covers (track_id, release_id) VALUES (1, 1), (2, 3)`,
		`INSERT INTO artist_covers (artist_id, release_id) VALUES (1, 1)`)
	charts := func() []string {
		t.Helper()
		var out []string
		all, page := persistence.StatsRange{AccountID: 1, Start: math.MinInt64, End: math.MaxInt64}, persistence.Page{Limit: 10}
		for _, top := range []func() (persistence.Chart, error){
			func() (persistence.Chart, error) { return s.TopArtists(t.Context(), all, page) },
			func() (persistence.Chart, error) { return s.TopReleases(t.Context(), all, page) },
			func() (persistence.Chart, error) { return s.TopTracks(t.Context(), all, page) },
		} {
			c, err := top()
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range c.Entries {
				out = append(out, fmt.Sprintf("%s %s", e.Name, e.CoverMBID))
			}
		}
		return out
	}
	equal(t, "charts", charts(), []string{"A " + coverA, "R1 " + coverA, "R4 ", "T1 " + coverA, "T2 "})

	exec(t, db, `UPDATE releases SET visibility = 1 WHERE id = 1`) // before the covers are computed again
	equal(t, "with the album hidden", charts(), []string{"A ", "R4 ", "T1 ", "T2 "})
}

// ADR-0022: one entity's cover and whether a guest may see the entity: hidden is the entity's own visibility or that of the
// artist it is filed under. A track or an artist has none while the album it is from is hidden.
func TestCoverOf(t *testing.T) {
	db, _ := coverCatalog(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	exec(t, db,
		`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (3, 2, 'T3', 0)`, // filed under the hidden artist 2
		`INSERT INTO release_covers (release_id, mbid) VALUES (1, '`+coverA+`'), (2, '`+coverB+`'), (3, '`+coverB+`')`,
		`INSERT INTO track_covers (track_id, release_id) VALUES (1, 1), (2, 2), (3, 1)`,
		`INSERT INTO artist_covers (artist_id, release_id) VALUES (1, 1), (2, 1)`)
	of := func(kind persistence.Kind, id int64) string {
		t.Helper()
		c, err := s.CoverOf(t.Context(), kind, id)
		if errors.Is(err, errs.ErrNotFound) {
			return "none"
		}
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%s hidden=%v", c.MBID, c.Hidden)
	}
	release, track, artist := persistence.KindRelease, persistence.KindTrack, persistence.KindArtist
	for _, tc := range []struct {
		kind persistence.Kind
		id   int64
		want string
	}{
		{release, 1, coverA + " hidden=false"},
		{release, 2, coverB + " hidden=true"},
		{release, 3, coverB + " hidden=true"}, // its album artist is hidden
		{release, 4, "none"},
		{release, 99, "none"},
		{track, 1, coverA + " hidden=false"},
		{track, 2, "none"}, // from the hidden release 2
		{track, 3, coverA + " hidden=true"},
		{artist, 1, coverA + " hidden=false"},
		{artist, 2, coverA + " hidden=true"},
	} {
		if got := of(tc.kind, tc.id); got != tc.want {
			t.Errorf("%s %d: %s, want %s", tc.kind, tc.id, got, tc.want)
		}
	}
	exec(t, db, `UPDATE tracks SET visibility = 2 WHERE id = 1`)
	if got, want := of(track, 1), coverA+" hidden=true"; got != want {
		t.Errorf("an excluded track: %s, want %s", got, want)
	}
	exec(t, db, `UPDATE artists SET visibility = 1 WHERE id = 1`)
	if got := of(track, 3) + ", " + of(artist, 2); got != "none, none" {
		t.Errorf("from an album whose artist is hidden now: %s", got)
	}
	if _, err := s.CoverOf(t.Context(), "genre", 1); err == nil || errors.Is(err, errs.ErrNotFound) {
		t.Errorf("an unknown kind: %v", err)
	}
}
