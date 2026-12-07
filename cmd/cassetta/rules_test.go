package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// listenTimes straddle Ljubljana's 2024 DST changes.
var listenTimes = []int64{1711843200, 1711846800, 1730000000}

// staleDataDir is a data directory whose listens were computed with other rules for its zone (Europe/Ljubljana):
// Tokyo's offsets, and their fingerprint stored under Ljubljana's name.
func staleDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	ljubljana, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	tokyo, err := domaintime.LoadZone("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(t.Context(), dir, ljubljana)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	account, err := store.CreateAccount(t.Context(), "alice", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	var raws []listen.Raw
	for _, ts := range listenTimes {
		raws = append(raws, listen.Raw{ListenedAt: json.Number(fmt.Sprint(ts)), RecordingMSID: "m", ArtistName: "A", TrackName: "T"})
	}
	if _, err := ingest.NewService(store, slog.New(slog.DiscardHandler)).IngestBatch(t.Context(), account.ID, listen.OriginAPI, raws); err != nil {
		t.Fatal(err)
	}
	for _, ts := range listenTimes {
		if _, err := db.Write.ExecContext(t.Context(), `UPDATE listens SET local_ts = ? WHERE listened_at = ?`,
			domaintime.LocalTS(ts, tokyo), ts); err != nil {
			t.Fatal(err)
		}
	}
	stale, err := json.Marshal(domaintime.ZoneRules{Zone: "Europe/Ljubljana", Digest: domaintime.Fingerprint(tokyo).Digest})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetSetting(t.Context(), persistence.SettingTimezoneRules, stale); err != nil {
		t.Fatal(err)
	}
	return dir
}

// localTS reads every listen's local_ts after the server has stopped.
func localTS(t *testing.T, dir string) map[int64]int64 {
	t.Helper()
	db, err := sqlite.Open(t.Context(), dir+"/"+dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Read.QueryContext(t.Context(), `SELECT listened_at, local_ts FROM listens`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]int64{}
	for rows.Next() {
		var at, local int64
		if err := rows.Scan(&at, &local); err != nil {
			t.Fatal(err)
		}
		out[at] = local
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestServeRebuildsStaleRulesBeforeReady (ADR-0014): with rules that differ from the binary's, /readyz answers 503
// until local_ts is rebuilt under the job lock, which another job holds at first; then 200, and every local_ts
// follows the binary's rules.
func TestServeRebuildsStaleRulesBeforeReady(t *testing.T) {
	setServeEnv(t)
	dir := staleDataDir(t)
	t.Setenv("CASSETTA_DATA_DIR", dir)
	release, err := joblock.New(dir).TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	var stderr syncBuffer
	code := make(chan int, 1)
	go func() { code <- run([]string{"serve"}, io.Discard, &stderr) }()
	addr, _ := waitForLog(t, &stderr, "listening")["addr"].(string)
	waitForLog(t, &stderr, "timezone rules check failed, retrying")
	if got := getStatus(t, "http://"+addr+"/readyz"); got != 503 {
		t.Fatalf("/readyz while the rebuild waits = %d, want 503", got)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	waitForLog(t, &stderr, "timezone rules changed, local_ts rebuilt")
	waitForReady(t, addr, &stderr)
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if c := <-code; c != 0 {
		t.Fatalf("exit code = %d; stderr:\n%s", c, stderr.String())
	}
	loc, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	got := localTS(t, dir)
	for _, ts := range listenTimes {
		if want := domaintime.LocalTS(ts, loc); got[ts] != want {
			t.Errorf("listen at %d: local_ts %d, want %d", ts, got[ts], want)
		}
	}
}

// TestServeStopsWhileTheRebuildWaits: SIGTERM while the rebuild waits for the job lock exits 0 and leaves local_ts
// as it was.
func TestServeStopsWhileTheRebuildWaits(t *testing.T) {
	setServeEnv(t)
	dir := staleDataDir(t)
	t.Setenv("CASSETTA_DATA_DIR", dir)
	before := localTS(t, dir)
	release, err := joblock.New(dir).TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	var stderr syncBuffer
	code := make(chan int, 1)
	go func() { code <- run([]string{"serve"}, io.Discard, &stderr) }()
	waitForLog(t, &stderr, "timezone rules check failed, retrying")
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-code:
		if c != 0 {
			t.Fatalf("exit code = %d; stderr:\n%s", c, stderr.String())
		}
	case <-time.After(api.ShutdownTimeout):
		t.Fatal("serve did not exit within the shutdown timeout")
	}
	got := localTS(t, dir)
	for at, local := range before {
		if got[at] != local {
			t.Errorf("listen at %d: local_ts %d, want %d (unchanged)", at, got[at], local)
		}
	}
}
