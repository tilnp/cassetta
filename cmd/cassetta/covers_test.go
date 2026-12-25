package main

import (
	"io/fs"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
)

const coverMBID = "aaaaaaaa-0000-4000-8000-000000000001"

// v5DataDir is a data directory of v0.1.0 (schema 5, before the cover tables) with a listen whose release has a cover.
func v5DataDir(t *testing.T) string {
	t.Helper()
	old := fstest.MapFS{}
	all := sqlite.EmbeddedMigrations()
	names, err := fs.Glob(all, "0000[1-5]_*.sql")
	if err != nil || len(names) != 5 {
		t.Fatalf("migrations %q, %v", names, err)
	}
	for _, name := range names {
		data, err := fs.ReadFile(all, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: data}
	}
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), dir+"/"+dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := sqlite.Migrate(t.Context(), db, old); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, old)
	zone, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, zone); err != nil {
		t.Fatal(err)
	}
	account, err := store.CreateAccount(t.Context(), "alice", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.NewService(store, slog.New(slog.DiscardHandler)).IngestBatch(t.Context(), account.ID, listen.OriginExport,
		[]listen.Raw{{
			ListenedAt: "1", RecordingMSID: "m", ArtistName: "A", TrackName: "T", ReleaseName: "R",
			Mapping: listen.Mapping{CAAReleaseMBID: coverMBID},
		}}); err != nil {
		t.Fatal(err)
	}
	return dir
}

// After an upgrade from v0.1.0 the covers of the stored listens appear without a new import (ADR-0022).
func TestCoversAfterUpgrade(t *testing.T) {
	setServeEnv(t)
	dir := v5DataDir(t)
	t.Setenv("CASSETTA_DATA_DIR", dir)
	addr, stderr, stop := startServe(t)
	waitForReady(t, addr, stderr)
	waitForLog(t, stderr, "covers computed")
	stop()
	got := oneValue(t, `SELECT (SELECT mbid FROM release_covers) || (SELECT count(*) FROM track_covers) ||
		(SELECT count(*) FROM artist_covers)`, dir)
	if want := coverMBID + "11"; got != want {
		t.Fatalf("covers %q, want %q", got, want)
	}
}

// serve makes the key that signs the covers' addresses at its first start and keeps it on the next (ADR-0022).
func TestServeKeepsTheArtKey(t *testing.T) {
	setServeEnv(t)
	dir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	var keys []string
	for range 2 {
		addr, stderr, stop := startServe(t)
		waitForReady(t, addr, stderr)
		stop()
		keys = append(keys, oneValue(t, `SELECT value FROM settings WHERE key = 'art_key'`, dir))
		if strings.Contains(stderr.String(), strings.Trim(keys[0], `"`)) {
			t.Error("the key is in the log")
		}
	}
	if len(keys[0]) < 32 || keys[0] != keys[1] {
		t.Errorf("a key of %d characters, the same after a restart: %v", len(keys[0]), keys[0] == keys[1])
	}
}
