package sqlite_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// topTracksFixture: catalogFixture's account 1 has one listen of track 1 (credit 1: artists A, B); credit 2 (A
// alone) is not yet heard.
func topTracksFixture(t *testing.T) (*sqlite.DB, *sqlite.Store) {
	t.Helper()
	db := catalogFixture(t)
	exec(t, db,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'A', 1, 'A')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 1, 'A')`,
	)
	return db, sqlite.NewStore(db, sqlite.EmbeddedMigrations())
}

var allOfAccount1 = persistence.StatsRange{AccountID: 1, Start: 0, End: 1 << 40}

// Each step's failure is returned wrapped with its step, never as a partial chart.
func TestTopTracksErrorPaths(t *testing.T) {
	for name, tc := range map[string]struct {
		page      persistence.Page
		cancelNow bool // before BeginTx, else after the rank query
		step      string
	}{
		"begin":              {persistence.Page{Limit: 10}, true, "sqlite: top tracks: "},
		"credit vote":        {persistence.Page{Limit: 10}, false, "sqlite: top track credits: "},
		"past the end count": {persistence.Page{Limit: 10, Offset: 5}, false, "sqlite: count top tracks: "},
	} {
		t.Run(name, func(t *testing.T) {
			_, s := topTracksFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.cancelNow {
				cancel()
			} else {
				sqlite.SetAfterRank(s, func(context.Context) { cancel() })
			}
			c, err := s.TopTracks(ctx, allOfAccount1, tc.page)
			if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), tc.step) {
				t.Fatalf("err %v, want %q wrapping context.Canceled", err, tc.step)
			}
			if len(c.Entries) != 0 || c.Total != 0 {
				t.Fatalf("a partial chart with the error: %+v", c)
			}
		})
	}
}

// The rank and the credit vote read one snapshot: a write between them changes neither the page nor its credit, and
// the next call sees it.
func TestTopTracksOneSnapshot(t *testing.T) {
	db, s := topTracksFixture(t)
	sqlite.SetAfterRank(s, func(context.Context) {
		exec(t, db, `INSERT INTO listens (id, account_id, listened_at, recording_msid, artist_name, track_name, origin,
		   local_ts, track_id, release_id, credit_id) VALUES
		   (3, 1, 200, 'm', 'A', 'T', 'api', 200, 1, 1, 2),
		   (4, 1, 300, 'm', 'A', 'T', 'api', 300, 1, 1, 2)`)
	})
	credit := func(c persistence.Chart) []string {
		var names []string
		for _, a := range c.Entries[0].Credit {
			names = append(names, a.Name)
		}
		return names
	}
	c, err := s.TopTracks(t.Context(), allOfAccount1, persistence.Page{Limit: 10})
	if err != nil || len(c.Entries) != 1 || c.Entries[0].Plays != 1 || strings.Join(credit(c), ",") != "A,B" {
		t.Fatalf("during the write: %+v, %v; want 1 play credited A,B", c, err)
	}
	sqlite.SetAfterRank(s, nil)
	c, err = s.TopTracks(t.Context(), allOfAccount1, persistence.Page{Limit: 10})
	if err != nil || len(c.Entries) != 1 || c.Entries[0].Plays != 3 || strings.Join(credit(c), ",") != "A" {
		t.Fatalf("after the write: %+v, %v; want 3 plays credited A", c, err)
	}
}
