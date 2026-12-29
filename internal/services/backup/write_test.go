package backup_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/backup"
)

var testNow = time.Unix(1_700_000_000, 0)

// testStore is a migrated SQLite store in a temp directory, with its DB for direct writes.
func testStore(t testing.TB) (*sqlite.Store, *sqlite.DB) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	return sqlite.NewStore(db, sqlite.EmbeddedMigrations()), db
}

func sqlExec(t testing.TB, db *sqlite.DB, stmts ...string) {
	t.Helper()
	for _, s := range stmts {
		if _, err := db.Write.ExecContext(t.Context(), s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

// contents unzips a backup into the content of each file.
func contents(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		_ = rc.Close()
		files[f.Name] = string(data)
	}
	return files
}

const fillCatalog = `INSERT INTO accounts (id, lb_username, created_at, is_current) VALUES (4, 'rob', 11, 1);
	INSERT INTO artists (id, name, created_at) VALUES (1, 'catalog name', 0);
	INSERT INTO artist_keys (key, artist_id) VALUES ('a', 1);
	INSERT INTO tracks (id, artist_id, title, created_at) VALUES (1, 1, 'catalog title', 0);
	INSERT INTO track_keys (scope_artist_id, key, track_id) VALUES (1, 't', 1);
	INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (1, 'A', 1, 'A');
	INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (1, 0, 1, 'A');
	INSERT INTO listens (account_id, listened_at, recording_msid, inserted_at, artist_name, track_name, release_name, release_artist_name,
	  artist_names, release_group_mbid, duration_ms, origin, recording_mbid, release_mbid, caa_release_mbid, artist_mbids, mb_artists,
	  local_ts, track_id, credit_id, excluded) VALUES
	  (4, 100, 'm1', 101, 'A', 'T', 'R', 'RA', '["A","B"]', 'rg', 5, 'export', 'rec', 'rel', 'caa', '["x","y"]',
	   '[{"artist_credit_name":"A","artist_mbid":"x","join_phrase":" & "},{"artist_credit_name":"B","artist_mbid":"","join_phrase":""}]', 777, 1, 1, 1),
	  (4, 200, 'm2', NULL, 'A', 'T', NULL, NULL, NULL, NULL, NULL, 'api', NULL, NULL, NULL, NULL, NULL, 888, 1, 1, 0);
	INSERT INTO sync_runs (account_id, mode, status, started_at, finished_at, fetched, inserted, updated, vanished, rejected, lb_count, local_count)
	  VALUES (4, 'full', 'ok', 5, 6, 1, 2, 3, 4, '{"malformed":7}', 8, 9);
	INSERT INTO sync_runs (account_id, mode, status, started_at, finished_at, error) VALUES (4, 'incremental', 'failed', 7, 8, 'internal');
	INSERT INTO settings (key, value) VALUES ('timezone', '"Europe/Ljubljana"'), ('sync_schedule', '{"enabled":true,"intervalHours":6}')`

// TestWrite: what a backup says of each record.
func TestWrite(t *testing.T) {
	store, db := testStore(t)
	sqlExec(t, db, fillCatalog)
	var buf bytes.Buffer
	if err := backup.Write(t.Context(), store, &buf, backup.WriteOptions{App: "1.2.3", Now: testNow}); err != nil {
		t.Fatal(err)
	}
	files := contents(t, buf.Bytes())
	for name, want := range map[string]string{
		"accounts.ndjson": `{"id":4,"username":"rob","createdAt":11,"current":true}` + "\n",
		"settings.ndjson": `{"key":"sync_schedule","value":{"enabled":true,"intervalHours":6}}` + "\n" +
			`{"key":"timezone","value":"Europe/Ljubljana"}` + "\n",
		"sync_runs.ndjson": `{"account":4,"mode":"full","status":"ok","startedAt":5,"finishedAt":6,"fetched":1,"inserted":2,"updated":3,"vanished":4,` +
			`"rejected":{"malformed":7},"reconciled":{"lbCount":8,"localCount":9}}` + "\n" +
			`{"account":4,"mode":"incremental","status":"failed","startedAt":7,"finishedAt":8,"fetched":0,"inserted":0,"updated":0,"vanished":0,"error":"internal"}` + "\n",
		"listens/000001.ndjson": `{"account":4,"origin":"export","listenedAt":100,"recordingMsid":"m1","insertedAt":101,"artistName":"A","trackName":"T",` +
			`"releaseName":"R","releaseArtistName":"RA","artistNames":["A","B"],"releaseGroupMbid":"rg","durationMs":5,"mapping":{"recordingMbid":"rec",` +
			`"releaseMbid":"rel","caaReleaseMbid":"caa","artistMbids":["x","y"],"artists":[{"name":"A","mbid":"x","joinPhrase":" & "},{"name":"B"}]}}` + "\n" +
			`{"account":4,"origin":"api","listenedAt":200,"recordingMsid":"m2","artistName":"A","trackName":"T"}` + "\n",
	} {
		if files[name] != want {
			t.Errorf("%s:\n%swant\n%s", name, files[name], want)
		}
	}
	if !strings.Contains(files["manifest.json"], `"app":"1.2.3","createdAt":1700000000`) {
		t.Errorf("manifest %s", files["manifest.json"])
	}
}

// TestBackupLeavesOut: no secret, no session, nothing of a running job and nothing derived is in a backup (ADR-0019).
func TestBackupLeavesOut(t *testing.T) {
	store, db := testStore(t)
	sqlExec(t, db, fillCatalog, `INSERT INTO sessions (token_hash, created_at, expires_at, last_seen_at) VALUES ('leaked', 1, 2, 3);
		INSERT INTO sync_runs (account_id, mode, status, started_at, error) VALUES (4, 'full', 'running', 5, 'leaked');
		INSERT INTO import_jobs (account_id, status, created_at, error) VALUES (4, 'failed', 0, 'leaked')`)
	for _, key := range []string{
		"art_key", "admin_credential", "admin_password_hash", "db_generation", "covers_generation", "timezone_rules", "key_version", "separators", "never_split", "unheard_of",
	} {
		sqlExec(t, db, `INSERT INTO settings (key, value) VALUES ('`+key+`', '"leaked"')`)
	}
	var buf bytes.Buffer
	if err := backup.Write(t.Context(), store, &buf, backup.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	for name, data := range contents(t, buf.Bytes()) {
		for _, s := range []string{"leaked", "catalog", "777", "excluded", `"running"`} {
			if strings.Contains(data, s) {
				t.Errorf("%s holds %q:\n%s", name, s, data)
			}
		}
	}
}

// TestEverySettingIsDecided: a setting is in a backup or left out on purpose. A new one fails here until it is in one of the two
// lists; one that joins the backup makes a new format version (ADR-0019).
func TestEverySettingIsDecided(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "../../persistence/settings.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	ast.Inspect(f, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok && strings.HasPrefix(spec.Names[0].Name, "Setting") {
			key, err := strconv.Unquote(spec.Values[0].(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			keys = append(keys, key)
		}
		return true
	})
	if len(keys) < 14 {
		t.Fatalf("found only %v", keys)
	}
	kept, left := backup.SettingLists()
	for _, k := range keys {
		if slices.Contains(kept, k) == slices.Contains(left, k) {
			t.Errorf("setting %s must be in exactly one of the lists", k)
		}
	}
	if len(kept)+len(left) != len(keys) {
		t.Errorf("the lists name %d settings, there are %d", len(kept)+len(left), len(keys))
	}
}

// TestWriteStops: canceled, or over a limit, there is no complete backup.
func TestWriteStops(t *testing.T) {
	store, db := testStore(t)
	sqlExec(t, db, fillCatalog)
	limits := backupfile.DefaultLimits()
	limits.MaxLineBytes = 100
	var buf bytes.Buffer
	if err := backup.Write(t.Context(), store, &buf, backup.WriteOptions{Limits: limits}); !errors.Is(err, backupfile.ErrTooLarge) {
		t.Errorf("a line over the limit: %v, want ErrTooLarge", err)
	}
	if _, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err == nil {
		t.Error("what was written is a complete zip")
	}
	broken := errors.New("broken pipe")
	if err := backup.Write(t.Context(), store, writerFunc(func([]byte) (int, error) { return 0, broken }), backup.WriteOptions{}); !errors.Is(err, broken) {
		t.Errorf("a broken output: %v, want its error", err)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// TestWriteRefusesWhatARestoreWould: a finished backup can always be restored (ADR-0019).
func TestWriteRefusesWhatARestoreWould(t *testing.T) {
	store, db := testStore(t)
	svc := backup.NewService(store, backup.Options{})
	var buf bytes.Buffer
	for name, err := range map[string]error{
		"Write":       backup.Write(t.Context(), store, &buf, backup.WriteOptions{}),
		"Download":    svc.Download(asAdmin(t), &buf),
		"CanDownload": svc.CanDownload(asAdmin(t)),
	} {
		if !errors.Is(err, errs.ErrSetupRequired) || buf.Len() != 0 {
			t.Errorf("%s without an account: %v and %d bytes, want ErrSetupRequired and none", name, err, buf.Len())
		}
	}
	sqlExec(t, db, fillCatalog, `UPDATE settings SET value = '"Secret/Zone"' WHERE key = 'timezone'`)
	if err := backup.Write(t.Context(), store, &buf, backup.WriteOptions{}); err == nil || strings.Contains(err.Error(), "Secret") {
		t.Errorf("a damaged setting: %v, want an error without its value", err)
	}
}
