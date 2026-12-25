package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// testExport is a ListenBrainz export of rob with three listens.
func testExport(t *testing.T, username string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	var lines []string
	for i, track := range []string{"Song 1", "Song 2", "Song 3"} {
		ts := 1678376068 + int64(i)*300
		lines = append(lines, fmt.Sprintf(`{"listened_at": %d, "recording_msid": "msid-%d", "track_metadata": `+
			`{"artist_name": "Artist", "track_name": %q, "release_name": "Album"}}`, ts, i, track))
	}
	for _, f := range [][2]string{
		{"user.json", fmt.Sprintf(`{"user_id": 7, "username": %q}`, username)},
		{"listens/2023/3.jsonl", strings.Join(lines, "\n") + "\n"},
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

// postExport uploads data to url (POST /api/imports and its query) as the admin.
func postExport(t *testing.T, url, cookie string, data []byte) reply {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/zip")
	req.Header.Set("X-Cassetta-CSRF", "1")
	req.Header.Set("Cookie", cookie)
	status, header, b := do(t, req)
	return reply{status: status, body: strings.TrimSpace(string(b)), header: header}
}

// do sends a request and reads the whole answer.
func do(t *testing.T, req *http.Request) (status int, header http.Header, body []byte) {
	t.Helper()
	resp, err := (&http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, b
}

// importJob is the part of an import the test reads.
type importJob struct {
	Status   string  `json:"status"`
	Inserted int64   `json:"inserted"`
	Error    *string `json:"error"`
}

// pollImport reads the import at url until it is no longer running.
func pollImport(t *testing.T, url, cookie string) importJob {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); ; { // far past what it takes, also on a busy machine
		r := call(t, http.MethodGet, url, cookie, "")
		var j importJob
		if r.status != 200 || json.Unmarshal([]byte(r.body), &j) != nil {
			t.Fatalf("GET %s: %d %s", url, r.status, r.body)
		}
		if j.Status != "running" {
			return j
		}
		if time.Now().After(deadline) {
			t.Fatalf("the import still runs: %s", r.body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The real server imports an export (ADR-0018): it cleaned up what a crash left at the start, takes the upload,
// runs the import in the background and shows its progress.
func TestServeImportsAnExport(t *testing.T) {
	setServeEnv(t)
	dataDir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dataDir)
	db, err := openDB(t.Context(), dataDir, time.UTC) // a crash left a running import and its upload
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	acct, err := store.CreateAccount(t.Context(), "rob", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	stale, err := store.CreateImportJob(t.Context(), acct.ID, 10, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(dataDir, "tmp")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "import-1.zip"), []byte("PK\x03\x04"), 0o600); err != nil {
		t.Fatal(err)
	}

	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr) // the startup zone check holds the job lock until then
	cookie := login(t, base)
	if j := pollImport(t, fmt.Sprintf("%s/api/imports/%d", base, stale), cookie); j.Status != "failed" ||
		j.Error == nil || *j.Error != "interrupted" {
		t.Fatalf("the import a crash interrupted: %+v", j)
	}
	if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
		t.Fatalf("the temp directory after the start: %v %v", entries, err)
	}

	r := postExport(t, base+"/api/imports", cookie, testExport(t, "rob"))
	location := r.header.Get("Location")
	if r.status != 202 || !strings.HasPrefix(location, "/api/imports/") {
		t.Fatalf("POST /api/imports: %d %q %s", r.status, location, r.body)
	}
	if j := pollImport(t, base+location, cookie); j.Status != "ok" || j.Inserted != 3 {
		t.Fatalf("the import: %+v", j)
	}
	if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
		t.Fatalf("the temp directory after the import: %v %v", entries, err)
	}
}

// An export of another ListenBrainz user than the account's needs confirmation (ADR-0006, ADR-0016): without it the
// upload is a 400 of the problem type username-mismatch and nothing is imported; the same upload with
// confirmUsernameMismatch=true imports it.
func TestServeAsksToConfirmAnotherUsersExport(t *testing.T) {
	setServeEnv(t)
	dataDir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dataDir)
	db, err := openDB(t.Context(), dataDir, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).CreateAccount(t.Context(), "rob", true, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	cookie := login(t, base)
	export := testExport(t, "someone-else")

	r := postExport(t, base+"/api/imports", cookie, export)
	var p struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Errors []struct {
			Path string `json:"path"`
			Rule string `json:"rule"`
		} `json:"errors"`
	}
	if r.status != 400 || r.header.Get("Content-Type") != "application/problem+json" || json.Unmarshal([]byte(r.body), &p) != nil {
		t.Fatalf("unconfirmed: %d %s", r.status, r.body)
	}
	if p.Type != "https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#username-mismatch" ||
		p.Title != "Username mismatch" || len(p.Errors) != 1 ||
		p.Errors[0].Path != "confirmUsernameMismatch" || p.Errors[0].Rule != "usernameMismatch" {
		t.Fatalf("unconfirmed: %+v", p)
	}
	if strings.Contains(r.body, "someone-else") {
		t.Fatal("the export's username reached the response")
	}
	if entries, err := os.ReadDir(filepath.Join(dataDir, "tmp")); err != nil || len(entries) != 0 {
		t.Fatalf("the temp directory after the refusal: %v %v", entries, err)
	}
	if r := call(t, http.MethodGet, base+"/api/imports/1", cookie, ""); r.status != 404 {
		t.Fatalf("an import was recorded: %d %s", r.status, r.body)
	}

	r = postExport(t, base+"/api/imports?confirmUsernameMismatch=true", cookie, export)
	location := r.header.Get("Location")
	if r.status != 202 || !strings.HasPrefix(location, "/api/imports/") {
		t.Fatalf("confirmed: %d %q %s", r.status, location, r.body)
	}
	if j := pollImport(t, base+location, cookie); j.Status != "ok" || j.Inserted != 3 {
		t.Fatalf("the confirmed import: %+v", j)
	}
}

// An upload that waits for the job lock when serve is told to stop is answered at once with a 503: the shutdown
// doesn't wait out its timeout for it, and serve exits cleanly.
func TestServeAnswersALockWaitAtShutdown(t *testing.T) {
	setServeEnv(t)
	dataDir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dataDir)
	db, err := openDB(t.Context(), dataDir, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).CreateAccount(t.Context(), "rob", true, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	addr, stderr, stopServe := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr) // the startup zone check has released the job lock
	cookie := login(t, base)
	release, err := joblock.New(dataDir).TryAcquire() // another job, e.g. a CLI rebuild, that outlasts the shutdown
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()

	type result struct {
		status int
		err    error
	}
	answered := make(chan result, 1)
	export := testExport(t, "rob")
	go func() {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/api/imports", bytes.NewReader(export))
		if err != nil {
			answered <- result{err: err}
			return
		}
		req.Header.Set("Content-Type", "application/zip")
		req.Header.Set("X-Cassetta-CSRF", "1")
		req.Header.Set("Cookie", cookie)
		resp, err := (&http.Client{Transport: &http.Transport{}, Timeout: 20 * time.Second}).Do(req)
		if err != nil {
			answered <- result{err: err}
			return
		}
		_ = resp.Body.Close()
		answered <- result{status: resp.StatusCode}
	}()
	// Only checking the file comes between its last byte and the wait for the lock, and it ends in that wait whenever the
	// shutdown comes.
	waitUntil(t, "the upload is received", func() bool {
		files, err := filepath.Glob(filepath.Join(dataDir, "tmp", "*"))
		if err != nil || len(files) != 1 {
			return false
		}
		info, err := os.Stat(files[0])
		return err == nil && info.Size() == int64(len(export))
	})
	start := time.Now()
	stopServe() // SIGTERM; fails unless serve exits 0
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("serve took %v to stop", took)
	}
	if r := <-answered; r.err != nil || r.status != http.StatusServiceUnavailable {
		t.Fatalf("the waiting upload got %d, %v; want 503", r.status, r.err)
	}
	if entries, err := os.ReadDir(filepath.Join(dataDir, "tmp")); err != nil || len(entries) != 0 {
		t.Fatalf("the temp directory after the shutdown: %v %v", entries, err)
	}
}

// An upload still being received when serve is told to stop is answered at once with a 503 too (owner, 2026-12-22),
// whether its client stalls or keeps sending: the shutdown doesn't wait out its timeout for it, nothing is left in the
// temp directory, and serve exits cleanly.
func TestServeAnswersAnUploadAtShutdown(t *testing.T) {
	for _, c := range []struct {
		name  string
		path  string
		pause time.Duration // between two bytes of the upload
	}{
		{"stalled", "/api/imports", time.Hour},
		{"trickling", "/api/imports", 20 * time.Millisecond},
		{"a backup", "/api/restore?confirmReplace=true", time.Hour},
	} {
		t.Run(c.name, func(t *testing.T) {
			setServeEnv(t)
			dataDir := t.TempDir()
			t.Setenv("CASSETTA_DATA_DIR", dataDir)
			db, err := openDB(t.Context(), dataDir, time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).CreateAccount(t.Context(), "rob", true, time.Unix(0, 0)); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			addr, stderr, stopServe := startServe(t)
			waitForReady(t, addr, stderr)
			cookie := login(t, "http://"+addr)

			conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			if _, err := fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/zip\r\n"+
				"X-Cassetta-CSRF: 1\r\nCookie: %s\r\nContent-Length: 1000000\r\n\r\nPK\x03\x04", c.path, addr, cookie); err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			defer close(done)
			go func() {
				for {
					select {
					case <-done:
						return
					case <-time.After(c.pause):
					}
					if _, err := conn.Write([]byte("z")); err != nil {
						return
					}
				}
			}()
			tmp := filepath.Join(dataDir, "tmp")
			for start := time.Now(); ; time.Sleep(10 * time.Millisecond) { // until the upload is being received
				if entries, err := os.ReadDir(tmp); err == nil && len(entries) == 1 {
					break
				}
				if time.Since(start) > 5*time.Second {
					t.Fatal("the upload never started")
				}
			}
			start := time.Now()
			stopServe() // SIGTERM; fails unless serve exits 0
			if took := time.Since(start); took > 3*time.Second {
				t.Fatalf("serve took %v to stop", took)
			}
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			if status, err := bufio.NewReader(conn).ReadString('\n'); err != nil || !strings.Contains(status, " 503 ") {
				t.Fatalf("the upload got %q, %v; want 503", status, err)
			}
			if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
				t.Fatalf("the temp directory after the shutdown: %v %v", entries, err)
			}
		})
	}
}
