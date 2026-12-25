package sqlite_test

import (
	"strconv"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// exec runs statements on the writer and fails the test on an error.
func exec(t *testing.T, db *sqlite.DB, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := db.Write.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// count returns SELECT count(*) FROM table.
func count(t *testing.T, db *sqlite.DB, table string) int {
	t.Helper()
	var n int
	if err := db.Read.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// catalogFixture: accounts 1 (current) and 2; artist 1 with a track, a release and a credit; one listen per account;
// a sync run with a staged listen and an import job for account 1.
func catalogFixture(t *testing.T) *sqlite.DB {
	t.Helper()
	db := migrated(t)
	fillCatalog(t, db)
	return db
}

// fillCatalog inserts catalogFixture's rows.
func fillCatalog(t *testing.T, db *sqlite.DB) {
	t.Helper()
	exec(t, db,
		`INSERT INTO accounts (id, lb_username, created_at, is_current) VALUES (1, 'a', 0, 1), (2, 'b', 0, 0)`,
		`INSERT INTO artists (id, name, created_at) VALUES (1, 'A', 0), (2, 'B', 0)`,
		`INSERT INTO artist_keys (key, artist_id) VALUES ('a', 1), ('b', 2)`,
		`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (1, 1, 'T', 0)`,
		`INSERT INTO track_keys (scope_artist_id, key, track_id) VALUES (1, 't', 1)`,
		`INSERT INTO releases (id, artist_id, title, created_at) VALUES (1, 1, 'R', 0)`,
		`INSERT INTO release_keys (scope_artist_id, key, release_id) VALUES (1, 'r', 1)`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (1, 'A, B', 1, 'A, B')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (1, 0, 1, 'A'), (1, 1, 2, 'B')`,
		`INSERT INTO listens (id, account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		   track_id, release_id, credit_id) VALUES
		   (1, 1, 100, 'm', 'A, B', 'T', 'export', 100, 1, 1, 1),
		   (2, 2, 100, 'm', 'A, B', 'T', 'api', 100, 1, 1, 1)`,
		`INSERT INTO sync_runs (id, account_id, mode, status, started_at) VALUES (1, 1, 'full', 'running', 0)`,
		`INSERT INTO staging_listens (run_id, listened_at, recording_msid, artist_name, track_name)
		   VALUES (1, 100, 'm', 'A', 'T')`,
		`INSERT INTO import_jobs (account_id, status, created_at) VALUES (1, 'ok', 0)`,
	)
}

func TestOneCurrentAccount(t *testing.T) {
	db := catalogFixture(t)
	if _, err := db.Write.ExecContext(t.Context(),
		`INSERT INTO accounts (lb_username, created_at, is_current) VALUES ('c', 0, 1)`); err == nil {
		t.Fatal("a second current account was accepted")
	}
	exec(t, db, `INSERT INTO accounts (lb_username, created_at, is_current) VALUES ('c', 0, 0), ('d', 0, 0)`)
	if _, err := db.Write.ExecContext(t.Context(),
		`INSERT INTO accounts (lb_username, created_at) VALUES ('a', 0)`); err == nil {
		t.Fatal("a duplicate username was accepted")
	}
}

// TestRestrictFKs: a row that is still referenced can't be deleted, so a missed reference fails loudly instead of
// deleting data (ADR-0003).
func TestRestrictFKs(t *testing.T) {
	cases := map[string][]string{
		"artist used by a track, release, credit and key scope": {"DELETE FROM artists WHERE id = 1"},
		"artist used by credit_artists only": {
			"DELETE FROM artist_keys WHERE artist_id = 2", "DELETE FROM artists WHERE id = 2",
		},
		"track used by a listen":   {"DELETE FROM tracks WHERE id = 1"},
		"release used by a listen": {"DELETE FROM releases WHERE id = 1"},
		"credit used by a listen":  {"DELETE FROM credits WHERE id = 1"},
		"artist only scoping a key": {
			"DELETE FROM listens", "DELETE FROM credits", "DELETE FROM releases",
			"UPDATE tracks SET artist_id = 2", "DELETE FROM artists WHERE id = 1",
		},
	}
	for name, stmts := range cases {
		t.Run(name, func(t *testing.T) {
			db := catalogFixture(t)
			exec(t, db, stmts[:len(stmts)-1]...)
			if _, err := db.Write.ExecContext(t.Context(), stmts[len(stmts)-1]); err == nil {
				t.Fatalf("%s succeeded", stmts[len(stmts)-1])
			}
		})
	}
}

// TestCascadeOwnedRows: CASCADE removes only rows owned by the deleted one (ADR-0003).
func TestCascadeOwnedRows(t *testing.T) {
	t.Run("account", func(t *testing.T) {
		db := catalogFixture(t)
		exec(t, db, "DELETE FROM accounts WHERE id = 1")
		want := map[string]int{
			"listens": 1, "sync_runs": 0, "staging_listens": 0, "import_jobs": 0,
			"artists": 2, "tracks": 1, "releases": 1, "credits": 1, "credit_artists": 2, "accounts": 1,
		}
		for table, n := range want {
			if got := count(t, db, table); got != n {
				t.Errorf("%s: %d rows, want %d", table, got, n)
			}
		}
	})
	t.Run("entities own their keys, a credit its artists", func(t *testing.T) {
		db := catalogFixture(t)
		exec(t, db, "DELETE FROM listens", "DELETE FROM credits", "DELETE FROM tracks", "DELETE FROM releases")
		for table, n := range map[string]int{"credit_artists": 0, "track_keys": 0, "release_keys": 0} {
			if got := count(t, db, table); got != n {
				t.Errorf("%s: %d rows, want %d", table, got, n)
			}
		}
		exec(t, db, "DELETE FROM artists")
		if got := count(t, db, "artist_keys"); got != 0 {
			t.Errorf("artist_keys: %d rows after deleting every artist", got)
		}
	})
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
