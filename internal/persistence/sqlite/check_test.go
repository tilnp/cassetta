package sqlite_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.Checker = (*sqlite.Store)(nil)

func violations(t *testing.T, db *sqlite.DB) map[string][]int64 {
	t.Helper()
	var got map[string][]int64
	if err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).Check(t.Context(), func(tx persistence.CheckTx) error {
		var err error
		got, err = tx.Violations(t.Context())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return got
}

// TestViolations: the clean fixture breaks no invariant; each broken one is reported by name with its row ids
// (docs/schema.md, Invariants).
func TestViolations(t *testing.T) {
	// Covers for the release, the track and the artist, as they should be.
	covers := []string{
		`INSERT INTO release_covers (release_id, mbid) VALUES (1, '` + coverMBID + `')`,
		`INSERT INTO track_covers (track_id, release_id) VALUES (1, 1)`,
		`INSERT INTO artist_covers (artist_id, release_id) VALUES (1, 1)`,
	}
	clean := catalogFixture(t)
	exec(t, clean, covers...)
	if got := violations(t, clean); len(got) != 0 {
		t.Fatalf("the clean fixture: %v", got)
	}
	listen := func(credit, track string) string {
		return `INSERT INTO listens (id, account_id, listened_at, recording_msid, artist_name, track_name, origin,
		   local_ts, track_id, credit_id) VALUES (9, 1, 300, 'm', 'A', 'T', 'api', 300, ` + track + `, ` + credit + `)`
	}
	cases := map[string]struct {
		stmts []string
		want  map[string][]int64
	}{
		"a dangling reference": {
			[]string{"PRAGMA foreign_keys = OFF", listen("1", "99"), "PRAGMA foreign_keys = ON"},
			map[string][]int64{"foreign_key:listens": {9}},
		},
		"a row with two dangling references, listed once": {
			[]string{"PRAGMA foreign_keys = OFF", listen("98", "99"), "PRAGMA foreign_keys = ON"},
			map[string][]int64{"foreign_key:listens": {9}},
		},
		"dangling references of a table without rowids: no ids to give": {
			[]string{
				"PRAGMA foreign_keys = OFF",
				`INSERT INTO artist_keys (key, artist_id) VALUES ('ghost', 97), ('ghost 2', 96)`,
				"PRAGMA foreign_keys = ON",
			},
			map[string][]int64{"foreign_key:artist_keys": {}},
		},
		"a credit without artists": {
			[]string{
				`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'x', 1, 'x')`,
				listen("2", "1"),
			},
			map[string][]int64{"credit_without_artists": {2}, "credit_primary": {2}},
		},
		"a primary artist not at position 0": {
			[]string{"UPDATE credits SET primary_artist_id = 2"},
			map[string][]int64{"credit_primary": {1}},
		},
		"an MBID of a missing entity": {
			[]string{`INSERT INTO entity_mbids (kind, entity_id, mbid) VALUES ('track', 99, 'x'), ('artist', 98, 'x'),
			   ('release', 97, 'x'), ('track', 1, 'x')`},
			map[string][]int64{"mbid_orphan:track": {99}, "mbid_orphan:artist": {98}, "mbid_orphan:release": {97}},
		},
		"orphaned entities": {
			[]string{
				`INSERT INTO artists (id, name, created_at) VALUES (3, 'C', 0), (4, 'D', 0), (5, 'E', 0)`,
				`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (2, 1, 'U', 0)`,
				`INSERT INTO releases (id, artist_id, title, created_at) VALUES (2, 1, 'S', 0)`,
				`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (2, 'D', 4, 'D')`,
				`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 4, 'D')`,
				`INSERT INTO track_keys (scope_artist_id, key, track_id) VALUES (5, 'x', 1)`, // a key scope: used
			},
			map[string][]int64{"orphan_track": {2}, "orphan_release": {2}, "orphan_credit": {2}, "orphan_artist": {3}},
		},
		"a used entity of a dormant account only": {
			[]string{"DELETE FROM listens WHERE account_id = 1"},
			map[string][]int64{},
		},
		"excluded bit 2 not set": {
			[]string{"UPDATE tracks SET visibility = 2"},
			map[string][]int64{"excluded_bit": {1, 2}},
		},
		"excluded bit 2 left set": {
			[]string{"UPDATE listens SET excluded = 3 WHERE id = 1", "UPDATE listens SET excluded = 1 WHERE id = 2"},
			map[string][]int64{"excluded_bit": {1}},
		},
		"excluded through a credited artist": {
			[]string{"UPDATE artists SET visibility = 2 WHERE id = 2", "UPDATE listens SET excluded = 2 WHERE id = 2"},
			map[string][]int64{"excluded_bit": {1}},
		},
		"covers from a hidden album": {
			append(slices.Clone(covers), "UPDATE releases SET visibility = 1"),
			map[string][]int64{"cover_hidden_album:track": {1}, "cover_hidden_album:artist": {1}},
		},
		"covers from an album filed under a hidden artist": {
			append(slices.Clone(covers), "UPDATE artists SET visibility = 1 WHERE id = 1"),
			map[string][]int64{"cover_hidden_album:track": {1}, "cover_hidden_album:artist": {1}},
		},
		"covers whose MBID isn't canonical": {
			[]string{
				`INSERT INTO releases (id, artist_id, title, created_at) VALUES (2, 1, 'S', 0), (3, 1, 'U', 0), (4, 1, 'V', 0),
				   (5, 1, 'W', 0)`,
				`UPDATE listens SET release_id = 2 WHERE id = 2`,
				`INSERT INTO release_keys (scope_artist_id, key, release_id) VALUES (1, 's', 2)`,
				`INSERT INTO release_covers (release_id, mbid) VALUES (1, '../../etc/passwd'),
				   (2, 'AAAAAAAA-0000-4000-8000-000000000001'), (3, 'aaaaaaaa00004000800000000000000000-01'),
				   (4, 'aaaaaaaa-0000-4000-8000-0000000000-1'), (5, '` + coverMBID + `')`,
			},
			map[string][]int64{"cover_mbid": {1, 2, 3, 4}, "orphan_release": {3, 4, 5}},
		},
		"two current accounts": {
			[]string{"DROP INDEX accounts_one_current", "UPDATE accounts SET is_current = 1"},
			map[string][]int64{"current_account": {1, 2}},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			db := catalogFixture(t)
			exec(t, db, c.stmts...)
			got := violations(t, db)
			if !maps.EqualFunc(got, c.want, slices.Equal) {
				t.Fatalf("%v, want %v", got, c.want)
			}
		})
	}
}

// TestCheckIterators: the Go-checked columns are read in id order, every row once, across chunks.
func TestCheckIterators(t *testing.T) {
	defer sqlite.SetChunkSize(1)()
	db := catalogFixture(t)
	exec(t, db, `UPDATE credits SET artist_names = '["A"]', title_feats = '["F"]'`,
		`INSERT INTO credits (id, raw_name, mb_artists, primary_artist_id, display_name) VALUES (2, 'B', '[]', 2, 'B')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (2, 0, 2, 'B')`)
	var credits, listens []string
	if err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).Check(t.Context(), func(tx persistence.CheckTx) error {
		if err := tx.EachCreditJSON(t.Context(), func(id int64, names, mb, feats string) error {
			credits = append(credits, itoa(id)+" "+names+" "+mb+" "+feats)
			return nil
		}); err != nil {
			return err
		}
		return tx.EachListenTime(t.Context(), func(id, ts, local int64) error {
			listens = append(listens, itoa(id)+" "+itoa(ts)+" "+itoa(local))
			return nil
		})
	}); err != nil {
		t.Fatal(err)
	}
	if want := []string{`1 ["A"]  ["F"]`, `2  [] `}; !slices.Equal(credits, want) {
		t.Errorf("credits %q, want %q", credits, want)
	}
	if want := []string{"1 100 100", "2 100 100"}; !slices.Equal(listens, want) {
		t.Errorf("listens %q, want %q", listens, want)
	}
}
