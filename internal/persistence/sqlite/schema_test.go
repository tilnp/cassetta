package sqlite_test

import (
	"database/sql"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// migrated opens a temp database with the embedded migrations applied.
func migrated(t *testing.T) *sqlite.DB {
	t.Helper()
	db := openTemp(t)
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return db
}

// queryStrings runs a query that returns one text column and collects it.
func queryStrings(t *testing.T, db *sqlite.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.Read.QueryContext(t.Context(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// schemaNames lists the names of one kind of schema object, without SQLite's automatic indexes and goose's table.
func schemaNames(t *testing.T, db *sqlite.DB, kind string) []string {
	t.Helper()
	return queryStrings(t, db, `SELECT name FROM sqlite_schema WHERE type = ? AND name NOT LIKE 'sqlite\_%' ESCAPE '\'
		 AND name != 'goose_db_version' ORDER BY name`, kind)
}

// TestInitSchema: the migrations create exactly the tables and indexes of docs/schema.md.
func TestInitSchema(t *testing.T) {
	db := migrated(t)
	wantTables := []string{
		"accounts", "artist_covers", "artist_keys", "artists", "credit_artists", "credit_split_overrides", "credits", "entity_mbids",
		"import_jobs", "listens", "release_covers", "release_keys", "releases", "sessions", "settings", "staging_listens", "stale_entities",
		"sync_runs", "track_covers", "track_keys", "tracks",
	}
	if got := schemaNames(t, db, "table"); !slices.Equal(got, wantTables) {
		t.Errorf("tables:\n got %v\nwant %v", got, wantTables)
	}
	wantIndexes := []string{
		"accounts_one_current", "artist_covers_release", "artist_keys_artist", "credit_artists_artist", "credits_primary_artist", "entity_mbids_mbid",
		"listens_credit", "listens_release", "listens_stats", "listens_track", "release_keys_release", "releases_artist",
		"track_covers_release", "track_keys_track", "tracks_artist",
	}
	if got := schemaNames(t, db, "index"); !slices.Equal(got, wantIndexes) {
		t.Errorf("indexes:\n got %v\nwant %v", got, wantIndexes)
	}
	var fkViolations int
	if err := db.Read.QueryRowContext(t.Context(), "SELECT count(*) FROM pragma_foreign_key_check").Scan(&fkViolations); err != nil || fkViolations != 0 {
		t.Errorf("foreign_key_check: %d violations, err %v", fkViolations, err)
	}
	var integrity string
	if err := db.Read.QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Errorf("integrity_check = %q, err %v", integrity, err)
	}
	ok, err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).MigrationsCurrent(t.Context())
	if err != nil || !ok {
		t.Fatalf("MigrationsCurrent = %v, %v; want current", ok, err)
	}
}

// TestStagingListensHoldTheRawColumns: a full or range sync stages every submitted and LB mapping column of a
// listen (ADR-0017), so the swap can insert from it without losing one.
func TestStagingListensHoldTheRawColumns(t *testing.T) {
	db := migrated(t)
	cols := func(table string) []string {
		return queryStrings(t, db, "SELECT name FROM pragma_table_info(?) ORDER BY name", table)
	}
	staged := cols("staging_listens")
	derivedOrOurs := []string{"id", "account_id", "origin", "local_ts", "track_id", "release_id", "credit_id", "excluded"}
	for _, c := range cols("listens") {
		if !slices.Contains(derivedOrOurs, c) && !slices.Contains(staged, c) {
			t.Errorf("staging_listens lacks the raw listen column %s", c)
		}
	}
	if !slices.Contains(staged, "run_id") {
		t.Error("staging_listens lacks run_id")
	}
}

// TestImportProgressMigration: 00002 adds import_jobs.total (NULL until counted) and keeps the rows of 00001.
func TestImportProgressMigration(t *testing.T) {
	db := openTemp(t)
	init, err := fs.ReadFile(sqlite.EmbeddedMigrations(), "00001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlite.Migrate(t.Context(), db, fstest.MapFS{"00001_init.sql": {Data: init}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts (id, lb_username, created_at, is_current) VALUES (1, 'rob', 0, 1)`,
		`INSERT INTO import_jobs (account_id, status, bytes, listens, inserted, rejected, created_at)
		 VALUES (1, 'ok', 10, 3, 2, '{"malformed":1}', 5)`,
	} {
		if _, err := db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	var (
		total                    sql.NullInt64
		bytes, listens, inserted int64
		rejected                 string
	)
	if err := db.Read.QueryRowContext(t.Context(),
		`SELECT total, bytes, listens, inserted, rejected FROM import_jobs`).Scan(&total, &bytes, &listens, &inserted, &rejected); err != nil {
		t.Fatal(err)
	}
	if total.Valid || bytes != 10 || listens != 3 || inserted != 2 || rejected != `{"malformed":1}` {
		t.Fatalf("after 00002: total %v, %d %d %d %s", total, bytes, listens, inserted, rejected)
	}
}

// TestListensTrackCoversTheCredit: 00003 puts credit_id right after track_id in listens_track, so a top track's
// credit vote groups the track's plays per credit in index order: no listen's row is read and no listen sorted
// (ADR-0013). Which index the planner takes depends on
// ANALYZE's statistics, so the plan and its time are checked at 1M listens by make bench, not here.
func TestListensTrackCoversTheCredit(t *testing.T) {
	db := migrated(t)
	cols := queryStrings(t, db, "SELECT name FROM pragma_index_info('listens_track') ORDER BY seqno")
	if want := []string{"account_id", "track_id", "credit_id", "local_ts", "excluded", "duration_ms"}; !slices.Equal(cols, want) {
		t.Fatalf("listens_track = %v, want %v", cols, want)
	}
}

// TestListensTrackMigration: 00003 rebuilds the index over the listens 00002 left, which stay as they were.
func TestListensTrackMigration(t *testing.T) {
	db := openTemp(t)
	before := fstest.MapFS{}
	for _, name := range []string{"00001_init.sql", "00002_import_progress.sql"} {
		data, err := fs.ReadFile(sqlite.EmbeddedMigrations(), name)
		if err != nil {
			t.Fatal(err)
		}
		before[name] = &fstest.MapFile{Data: data}
	}
	if err := sqlite.Migrate(t.Context(), db, before); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts (id, lb_username, created_at, is_current) VALUES (1, 'rob', 0, 1)`,
		`INSERT INTO artists (id, name, created_at) VALUES (1, 'Alpha', 0)`,
		`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (1, 1, 'Song', 0)`,
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (1, 'Alpha', 1, 'Alpha')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (1, 0, 1, 'Alpha')`,
		`INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name, origin, local_ts,
		 track_id, credit_id) VALUES (1, 100, 'm', 'Alpha', 'Song', 'export', 100, 1, 1)`,
	} {
		if _, err := db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	got := queryStrings(t, db, `SELECT track_name || '/' || credit_id FROM listens INDEXED BY listens_track
		WHERE account_id = 1 AND track_id = 1`)
	if !slices.Equal(got, []string{"Song/1"}) {
		t.Fatalf("after 00003: %q", got)
	}
	var integrity string
	if err := db.Read.QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("integrity_check = %q, err %v", integrity, err)
	}
}
