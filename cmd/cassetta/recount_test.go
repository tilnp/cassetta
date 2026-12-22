package main

import (
	"log/slog"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// interruptedDataDir is a data directory a job left when it was killed before its recount: a track with a wrong title,
// still queued.
func interruptedDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	zone, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(t.Context(), dir, zone)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	account, err := store.CreateAccount(t.Context(), "alice", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.NewService(store, slog.New(slog.DiscardHandler)).IngestBatch(t.Context(), account.ID, listen.OriginAPI,
		[]listen.Raw{{ListenedAt: "1", RecordingMSID: "m", ArtistName: "A", TrackName: "Right"}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"UPDATE tracks SET title = 'wrong'", "INSERT INTO stale_entities (what, entity_id) VALUES ('track_title', 1)"} {
		if _, err := db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// storedTitle reads the track's title and the queue's length after the server has stopped.
func storedTitle(t *testing.T, dir string) (title string, queued int) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), dir+"/"+dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := db.Read.QueryRowContext(t.Context(), "SELECT title, (SELECT count(*) FROM stale_entities) FROM tracks").Scan(&title, &queued); err != nil {
		t.Fatal(err)
	}
	return title, queued
}

// The names a killed job left to recount are recounted after the next start, once the job lock another job holds at
// first is free.
func TestServeRecountsLeftoverNames(t *testing.T) {
	setServeEnv(t)
	dir := interruptedDataDir(t)
	t.Setenv("CASSETTA_DATA_DIR", dir)

	release, err := joblock.New(dir).TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	addr, stderr, stop := startServe(t)
	waitForLog(t, stderr, "timezone rules check failed, retrying") // the zone check takes the lock first
	if err := release(); err != nil {
		t.Fatal(err)
	}
	waitForReady(t, addr, stderr)
	waitForLog(t, stderr, "names recounted")
	stop()
	if title, queued := storedTitle(t, dir); title != "Right" || queued != 0 {
		t.Fatalf("title %q, %d queued; want Right, 0", title, queued)
	}
}
