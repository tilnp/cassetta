package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// restored is the part of a restore the tests read.
type restored struct {
	Status  string  `json:"status"`
	Listens int64   `json:"listens"`
	Error   *string `json:"error"`
}

// restoreBackup uploads a backup with the query and waits for the restore's end.
func restoreBackup(t *testing.T, base, cookie, query string, data []byte) restored {
	t.Helper()
	r := postExport(t, base+"/api/restore"+query, cookie, data)
	if r.status != http.StatusAccepted || r.header.Get("Location") != "/api/restore" {
		t.Fatalf("POST /api/restore%s: %d %s", query, r.status, r.body)
	}
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
		r := call(t, http.MethodGet, base+"/api/restore", cookie, "")
		var v restored
		if r.status != 200 || json.Unmarshal([]byte(r.body), &v) != nil {
			t.Fatalf("GET /api/restore: %d %s", r.status, r.body)
		}
		if v.Status != "running" {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("the restore still runs: %s", r.body)
		}
	}
}

// download is a backup of the server at base.
func download(t *testing.T, base, cookie string) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/api/backup", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookie)
	status, _, b := do(t, req)
	if status != http.StatusOK {
		t.Fatalf("GET /api/backup: %d %s", status, b)
	}
	return b
}

// put changes a setting.
func put(t *testing.T, url, cookie, body string) {
	t.Helper()
	if r := call(t, http.MethodPut, url, cookie, body); r.status/100 != 2 {
		t.Fatalf("PUT %s: %d %s", url, r.status, r.body)
	}
}

// hourlyInKolkata is a planned sync of the schedule and the zone that the test's backup holds.
func hourlyInKolkata(m map[string]any) bool {
	at, _ := m["at"].(string)
	return strings.HasSuffix(at, ":00:00+05:30")
}

// ADR-0019: the real server puts back what a backup holds: the listens, the settings, and with them the running scheduler; the
// admin stays signed in, the replaced covers' addresses end, and the replaced database is kept. An empty installation takes it too.
func TestServeRestores(t *testing.T) {
	setServeEnv(t)
	dir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	fake := useFakeCAA(t)
	fake.AddCover(coverMBID)
	leftover := filepath.Join(dir, "tmp", "restore-1.db") // a crash left it
	if err := os.MkdirAll(filepath.Dir(leftover), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(leftover, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr, stderr, stop := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Errorf("a crash's leftover after the start: %v", err)
	}
	cookie := login(t, base)
	importCover(t, base, cookie)
	put(t, base+"/api/settings/timezone", cookie, `{"timezone":"Asia/Kolkata"}`)
	put(t, base+"/api/settings/sync-schedule", cookie, `{"enabled":true,"intervalHours":1}`)
	waitForLogWhere(t, stderr, "next scheduled sync", hourlyInKolkata)
	saved := download(t, base, cookie)

	put(t, base+"/api/settings/sync-schedule", cookie, `{"enabled":false,"intervalHours":1}`)
	waitForLog(t, stderr, "scheduled syncs are off")
	r := postExport(t, base+"/api/imports", cookie, testExport(t, "rob"))
	if j := pollImport(t, base+r.header.Get("Location"), cookie); j.Status != "ok" || j.Inserted != 3 {
		t.Fatalf("the import: %+v", j)
	}
	cover := smallCoverOf(t, base)
	planned := strings.Count(stderr.String(), `"next scheduled sync"`)

	if r := postExport(t, base+"/api/restore", cookie, saved); r.status != 400 || !strings.Contains(r.body, "confirmReplace") {
		t.Fatalf("unconfirmed: %d %s", r.status, r.body)
	}
	if v := restoreBackup(t, base, cookie, "?confirmReplace=true", saved); v.Status != "ok" || v.Listens != 1 {
		t.Fatalf("the restore: %+v", v)
	}
	if r := call(t, http.MethodGet, base+"/api/stats/totals?timeframe=all-time", "", ""); r.status != 200 || !strings.Contains(r.body, `"plays":1,`) {
		t.Errorf("the totals: %d %s", r.status, r.body)
	}
	if got := role(t, base, cookie); got != `{"role":"admin"}` {
		t.Errorf("the session after the restore: %s", got)
	}
	waitUntil(t, "the scheduler follows the restored schedule", func() bool {
		return strings.Count(stderr.String(), `"next scheduled sync"`) > planned
	})
	if r := call(t, http.MethodGet, cover, "", ""); r.status != 404 {
		t.Errorf("a cover at its old address: %d, want 404", r.status)
	}
	if r := call(t, http.MethodGet, smallCover(t, base, "releases"), "", ""); r.status != 200 {
		t.Errorf("a cover at its new address: %d %s", r.status, r.body)
	}
	if n := listensIn(t, filepath.Join(dir, "before-restore.db")); n != 4 {
		t.Errorf("the safety copy holds %d listens, want 4", n)
	}
	if strings.Contains(stderr.String(), "rob") {
		t.Errorf("the username is logged:\n%s", stderr)
	}
	stop()
	if entries, err := os.ReadDir(filepath.Join(dir, "tmp")); err != nil || len(entries) != 0 {
		t.Errorf("the temp directory at the end: %v %v", entries, err)
	}

	t.Run("on an empty installation", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("CASSETTA_DATA_DIR", dir)
		addr, stderr, _ := startServe(t)
		base := "http://" + addr
		waitForReady(t, addr, stderr)
		cookie := login(t, base)
		if v := restoreBackup(t, base, cookie, "", saved); v.Status != "ok" || v.Listens != 1 {
			t.Fatalf("the restore: %+v", v)
		}
		waitForLogWhere(t, stderr, "next scheduled sync", hourlyInKolkata)
		if r := call(t, http.MethodGet, base+"/api/stats/totals?timeframe=all-time", "", ""); r.status != 200 || !strings.Contains(r.body, `"plays":1,`) {
			t.Errorf("the totals: %d %s", r.status, r.body)
		}
		if _, err := os.Stat(filepath.Join(dir, "before-restore.db")); !os.IsNotExist(err) {
			t.Errorf("a safety copy of an empty installation: %v", err)
		}
	})
}

// smallCoverOf is the address of the one cover among a chart's releases.
func smallCoverOf(t *testing.T, base string) string {
	t.Helper()
	r := call(t, http.MethodGet, base+"/api/stats/top-releases?timeframe=all-time", "", "")
	var top struct {
		Releases []struct {
			Cover *struct{ Small string }
		}
	}
	if err := json.Unmarshal([]byte(r.body), &top); err != nil || r.status != 200 {
		t.Fatalf("top releases: %d %s", r.status, r.body)
	}
	for _, e := range top.Releases {
		if e.Cover != nil {
			return base + e.Cover.Small
		}
	}
	t.Fatalf("no cover: %s", r.body)
	return ""
}

// listensIn counts the listens of a database file.
func listensIn(t *testing.T, path string) int {
	t.Helper()
	db, err := sqlite.OpenReadOnly(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.Read.QueryRowContext(t.Context(), "SELECT count(*) FROM listens").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// manyListens is an export of rob with n listens, each its own track.
func manyListens(t *testing.T, n int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	user, err := w.Create("user.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := user.Write([]byte(`{"user_id": 7, "username": "rob"}`)); err != nil {
		t.Fatal(err)
	}
	lines, err := w.Create("listens/2023/3.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		if _, err := fmt.Fprintf(lines, `{"listened_at": %d, "recording_msid": "msid-%d", "track_metadata": {"artist_name": "Artist %d", `+
			`"track_name": "Song %d", "release_name": "Album %d"}}`+"\n", 1678376068+i*60, i, i%50, i, i%500); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The command backs up beside a serve that is importing (owner, 2026-12-25), from a process of its own: it waits for nothing, the
// import isn't disturbed, and the backup, a state in the middle of the import, restores.
func TestBackupCommandWhileImporting(t *testing.T) {
	setServeEnv(t)
	dir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	addr, stderr, stop := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	cookie := login(t, base)
	if r := call(t, http.MethodPost, base+"/api/setup", cookie, `{"lbUsername":"rob"}`); r.status/100 != 2 {
		t.Fatalf("POST /api/setup: %d %s", r.status, r.body)
	}
	const n = 10_000
	r := postExport(t, base+"/api/imports", cookie, manyListens(t, n))
	if r.status != 202 {
		t.Fatalf("POST /api/imports: %d %s", r.status, r.body)
	}
	job := base + r.header.Get("Location")
	waitUntil(t, "the import stores listens", func() bool {
		var j importJob
		r := call(t, http.MethodGet, job, cookie, "")
		return json.Unmarshal([]byte(r.body), &j) == nil && j.Inserted > 0
	})
	cmd := commandProcess(t, "backup", dir)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	saved, err := cmd.Output()
	if err != nil || errOut.Len() != 0 {
		t.Fatalf("the backup: %v, stderr %q", err, errOut.String())
	}
	if j := pollImport(t, job, cookie); j.Status != "ok" || j.Inserted != n {
		t.Fatalf("the import beside the backup: %+v", j)
	}
	stop()

	t.Setenv("CASSETTA_DATA_DIR", t.TempDir())
	addr, stderr, _ = startServe(t)
	base = "http://" + addr
	waitForReady(t, addr, stderr)
	v := restoreBackup(t, base, login(t, base), "", saved)
	if v.Status != "ok" || v.Listens == 0 || v.Listens >= n {
		t.Fatalf("the restore: %+v, want some of the %d listens: the backup began while they were stored", v, n)
	}
	want := fmt.Sprintf(`"plays":%d,`, v.Listens)
	if r := call(t, http.MethodGet, base+"/api/stats/totals?timeframe=all-time", "", ""); r.status != 200 || !strings.Contains(r.body, want) {
		t.Errorf("the totals: %d %s, want %s", r.status, r.body, want)
	}
}
