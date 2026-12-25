package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tilnp/cassetta/internal/caafake"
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

// After a change of the timezone the covers are computed anew: a tie goes to what was heard first in local time (ADR-0022).
func TestATimezoneChangeComputesTheCovers(t *testing.T) {
	setServeEnv(t)
	dir := v5DataDir(t)
	t.Setenv("CASSETTA_DATA_DIR", dir)
	addr, stderr, stop := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	waitForLog(t, stderr, "covers computed")
	cookie := login(t, base)
	if r := call(t, http.MethodPut, base+"/api/settings/timezone", cookie, `{"timezone":"Asia/Kolkata"}`); r.status != 202 {
		t.Fatalf("PUT timezone: %d %s", r.status, r.body)
	}
	waitUntil(t, "the covers", func() bool { return strings.Count(stderr.String(), "covers computed") == 2 })
	stop()
	if got := oneValue(t, `SELECT (SELECT value FROM settings WHERE key = 'covers_generation') =
		(SELECT value FROM settings WHERE key = 'db_generation')`, dir); got != "1" {
		t.Error("the covers are older than the statistics")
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

// useFakeCAA points the next serve's covers at a new fake archive.
func useFakeCAA(t *testing.T) *caafake.Server {
	t.Helper()
	fake := caafake.New()
	srv := httptest.NewServer(fake)
	lbMu.Lock()
	prev := caaServer
	caaServer = srv
	lbMu.Unlock()
	t.Cleanup(func() {
		lbMu.Lock()
		caaServer = prev
		lbMu.Unlock()
		srv.Close()
	})
	return fake
}

// coverExport is an export of rob with one listen, whose release has the cover coverMBID.
func coverExport(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range [][2]string{
		{"user.json", `{"user_id": 7, "username": "rob"}`},
		{"listens/2023/3.jsonl", `{"listened_at": 1678376068, "recording_msid": "m", "track_metadata": ` +
			`{"artist_name": "Artist", "track_name": "Song", "release_name": "Album", ` +
			`"mbid_mapping": {"caa_release_mbid": "` + coverMBID + `"}}}` + "\n"},
	} {
		fw, err := w.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(f[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// importCover imports coverExport into the server at base.
func importCover(t *testing.T, base, cookie string) {
	t.Helper()
	if r := call(t, http.MethodPost, base+"/api/setup", cookie, `{"lbUsername":"rob"}`); r.status/100 != 2 {
		t.Fatalf("POST /api/setup: %d %s", r.status, r.body)
	}
	r := postExport(t, base+"/api/imports", cookie, coverExport(t))
	if r.status != 202 {
		t.Fatalf("POST /api/imports: %d %s", r.status, r.body)
	}
	if j := pollImport(t, base+r.header.Get("Location"), cookie); j.Status != "ok" || j.Inserted != 1 {
		t.Fatalf("the import: %+v", j)
	}
}

// smallCover is the address of the first cover of a chart ("releases", "tracks", "artists"), as a guest gets it.
func smallCover(t *testing.T, base, chart string) string {
	t.Helper()
	r := call(t, http.MethodGet, base+"/api/stats/top-"+chart+"?timeframe=all-time", "", "")
	type entry struct {
		Cover *struct{ Small string }
	}
	var top struct{ Releases, Tracks, Artists []entry }
	if err := json.Unmarshal([]byte(r.body), &top); err != nil || r.status != 200 {
		t.Fatalf("top %s: %d %s", chart, r.status, r.body)
	}
	entries := slices.Concat(top.Releases, top.Tracks, top.Artists)
	if len(entries) != 1 || entries[0].Cover == nil {
		t.Fatalf("top %s: %s", chart, r.body)
	}
	return base + entries[0].Cover.Small
}

// The real server: an import, a chart, then the cover at the address the chart gave, fetched once and stored.
func TestServeShowsCovers(t *testing.T) {
	setServeEnv(t)
	dir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	t.Setenv("CASSETTA_CONTACT", "https://example.org/contact")
	fake := useFakeCAA(t)
	fake.AddCover(coverMBID)
	tmp := filepath.Join(dir, "cache", "art", "tmp-crashed") // a crash left it
	if err := os.MkdirAll(filepath.Dir(tmp), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("a crash's leftover after the start: %v", err)
	}
	importCover(t, base, login(t, base))
	for _, chart := range []string{"releases", "tracks", "artists"} {
		r := call(t, http.MethodGet, smallCover(t, base, chart), "", "")
		if want := strings.TrimSpace(string(caafake.Picture(coverMBID, 250))); r.status != 200 || r.body != want {
			t.Errorf("the cover of the first of the %s: %d, %d bytes, want %d", chart, r.status, len(r.body), len(want))
		}
	}
	if n := fake.Fronts(); n != 1 {
		t.Errorf("%d requests for one cover", n)
	}
	for _, r := range fake.Requests() {
		if !strings.HasPrefix(r.UserAgent, "cassetta/") || strings.Contains(r.UserAgent, "example.org") {
			t.Errorf("User-Agent %q", r.UserAgent)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "cache", "art", coverMBID+"-250.jpg")); err != nil {
		t.Errorf("the stored cover: %v", err)
	}
	if strings.Contains(stderr.String(), coverMBID) {
		t.Error("the release is in the log")
	}
}

// Without a cache directory the server runs all the same, and a cover is fetched each time it is asked for.
func TestServeRunsWithoutAnArtCache(t *testing.T) {
	setServeEnv(t)
	dir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "cache"), []byte("a file, not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake := useFakeCAA(t)
	fake.AddCover(coverMBID)
	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	importCover(t, base, login(t, base))
	cover := smallCover(t, base, "releases")
	for range 2 {
		if r := call(t, http.MethodGet, cover, "", ""); r.status != 200 {
			t.Errorf("the cover: %d %s", r.status, r.body)
		}
	}
	if n := fake.Fronts(); n != 2 {
		t.Errorf("%d requests, want 2", n)
	}
	waitForLog(t, stderr, "a cover could not be stored")
	if got := getStatus(t, base+"/readyz"); got != 200 {
		t.Errorf("/readyz: %d", got)
	}
}

// A shutdown answers who waits for a cover at once and ends the fetch.
func TestServeStopsWhileACoverIsFetched(t *testing.T) {
	setServeEnv(t)
	fake := useFakeCAA(t)
	fake.AddCover(coverMBID)
	t.Cleanup(fake.Hold())
	addr, stderr, stop := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	importCover(t, base, login(t, base))
	cover := smallCover(t, base, "releases")
	got := make(chan string, 1)
	go func() {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, cover, nil)
		if err != nil {
			got <- err.Error()
			return
		}
		resp, err := (&http.Client{Transport: &http.Transport{}}).Do(req)
		if err != nil {
			got <- err.Error()
			return
		}
		_ = resp.Body.Close()
		got <- fmt.Sprint(resp.StatusCode)
	}()
	waitUntil(t, "the fetch", func() bool { return len(fake.Requests()) == 3 }) // the archive's answer and two redirects
	begin := time.Now()
	stop()
	if took := time.Since(begin); took > 3*time.Second {
		t.Errorf("the shutdown took %v", took)
	}
	if s := <-got; s != "503" {
		t.Errorf("the waiting request: %s, want 503", s)
	}
}
