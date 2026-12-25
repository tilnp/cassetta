package sqlite_test

import (
	"fmt"
	"math"
	"testing"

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
