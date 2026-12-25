package backup_test

import (
	"database/sql"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// heard is every listen with all that is derived for it, without the ids a restore gives anew.
const heard = `SELECT json_array(l.account_id, l.listened_at, l.recording_msid, l.local_ts, l.excluded, t.title, ta.name, tcr.mbid,
	  r.title, ra.name, r.is_compilation, rc.mbid, c.display_name, c.mb_match, c.title_feats, acr.mbid,
	  (SELECT json_group_array(json_array(x.position, a.name, x.credited_name, x.mbid)) FROM credit_artists x JOIN artists a ON a.id = x.artist_id
	    WHERE x.credit_id = c.id),
	  (SELECT json_group_array(key) FROM track_keys WHERE track_id = t.id), (SELECT json_group_array(key) FROM release_keys WHERE release_id = r.id),
	  (SELECT json_group_array(key) FROM artist_keys WHERE artist_id = ta.id),
	  (SELECT json_group_array(mbid) FROM entity_mbids WHERE kind = 'track' AND entity_id = t.id),
	  (SELECT json_group_array(mbid) FROM entity_mbids WHERE kind = 'release' AND entity_id = r.id),
	  (SELECT json_group_array(mbid) FROM entity_mbids WHERE kind = 'artist' AND entity_id = ta.id))
	FROM listens l JOIN tracks t ON t.id = l.track_id JOIN artists ta ON ta.id = t.artist_id JOIN credits c ON c.id = l.credit_id
	LEFT JOIN releases r ON r.id = l.release_id LEFT JOIN artists ra ON ra.id = r.artist_id
	LEFT JOIN track_covers tc ON tc.track_id = t.id LEFT JOIN release_covers tcr ON tcr.release_id = tc.release_id
	LEFT JOIN release_covers rc ON rc.release_id = r.id
	LEFT JOIN artist_covers ac ON ac.artist_id = ta.id LEFT JOIN release_covers acr ON acr.release_id = ac.release_id
	ORDER BY l.account_id, l.listened_at, l.recording_msid`

func column(t testing.TB, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), query)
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

// TestRestoreEqualsIngest: what a restore derives is what the database the backup is from had derived (ADR-0028).
func TestRestoreEqualsIngest(t *testing.T) {
	src, srcDB := source(t, 3000)
	discard := slog.New(slog.DiscardHandler)
	covers := art.NewService(src, art.Options{})
	defer covers.Close()
	for _, step := range []func() error{
		func() error { return ingest.NewService(src, discard).Recount(t.Context()) },
		func() error { return covers.Recompute(t.Context()) },
		func() error { return covers.RotateKey(t.Context()) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	live, _ := testStore(t)
	dir := t.TempDir()
	fresh, err := live.FreshDatabase(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fresh.Discard() }()
	if err := backup.Fill(t.Context(), opened(t, written(t, src)), fresh); err != nil {
		t.Fatal(err)
	}
	if err := backup.Derive(t.Context(), fresh); err != nil {
		t.Fatal(err)
	}
	paths, _ := filepath.Glob(filepath.Join(dir, sqlite.FreshPattern))
	db, err := sqlite.OpenReadOnly(t.Context(), paths[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	want, got := column(t, srcDB.Read, heard), column(t, db.Read, heard)
	if len(want) != 3012 || !strings.Contains(strings.Join(want, "\n"), "-") {
		t.Fatalf("%d listens in the source", len(want))
	}
	for i := range want {
		if i >= len(got) || want[i] != got[i] {
			t.Fatalf("listen %d of %d and %d:\n%s\nwant\n%s", i, len(got), len(want), got[min(i, len(got)-1)], want[i])
		}
	}
	for what, query := range map[string]string{
		"artists": "SELECT count(*) FROM artists", "tracks": "SELECT count(*) FROM tracks", "releases": "SELECT count(*) FROM releases",
		"credits": "SELECT count(*) FROM credits", "covers": "SELECT count(*) FROM release_covers", "queue": "SELECT count(*) FROM stale_entities",
	} {
		if w, g := column(t, srcDB.Read, query), column(t, db.Read, query); !slices.Equal(w, g) || (w[0] == "0") != (what == "queue") {
			t.Errorf("%s: %s, want %s", what, g, w)
		}
	}
	oldKey, err1 := src.Setting(t.Context(), persistence.SettingArtKey)
	newKey, err2 := fresh.Setting(t.Context(), persistence.SettingArtKey)
	if err1 != nil || err2 != nil || string(oldKey) == string(newKey) {
		t.Errorf("the key of the covers' addresses must be a new one (%v, %v)", err1, err2)
	}
	if n := column(t, db.Read, "SELECT count(*) FROM sqlite_stat1 WHERE tbl = 'listens'"); n[0] == "0" {
		t.Error("ANALYZE didn't run")
	}
}

// TestDeriveChecks: a database that breaks an invariant is not swapped in, and the error names the invariant only.
func TestDeriveChecks(t *testing.T) {
	fresh := freshStore(t)
	if err := backup.Fill(t.Context(), file(t, rob, zone), fresh); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Write(t.Context(), func(tx persistence.Tx) error {
		_, err := tx.CreateArtist(t.Context(), "key", "Secret Name", testNow)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := backup.Derive(t.Context(), fresh); err == nil || !strings.Contains(err.Error(), "orphan_artist") || strings.Contains(err.Error(), "Secret") {
		t.Errorf("%v, want orphan_artist named", err)
	}
}
