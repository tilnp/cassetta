package main

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

func runRotate(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	var out, errOut bytes.Buffer
	code = run(append([]string{"rotate-art-key"}, args...), &out, &errOut)
	return code, out.String(), errOut.String()
}

// The addresses given out so far end at once, on a server that runs, and the next chart gives out new ones (ADR-0022).
func TestRotateArtKeyOnARunningServer(t *testing.T) {
	setServeEnv(t)
	dir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	useFakeCAA(t).AddCover(coverMBID)
	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)
	importCover(t, base, login(t, base))
	old := smallCover(t, base, "releases")
	if r := call(t, http.MethodGet, old, "", ""); r.status != 200 {
		t.Fatalf("the cover: %d %s", r.status, r.body)
	}
	before := oneValue(t, `SELECT value FROM settings WHERE key = 'art_key'`, dir)
	code, out, errOut := runRotate(t, dir)
	if code != 0 || !strings.Contains(out, "new key") || errOut != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	after := oneValue(t, `SELECT value FROM settings WHERE key = 'art_key'`, dir)
	for _, key := range []string{before, after} {
		if strings.Contains(out+stderr.String(), strings.Trim(key, `"`)) {
			t.Error("a key was printed or logged")
		}
	}
	if r := call(t, http.MethodGet, old, "", ""); before == after || r.status != 404 {
		t.Errorf("the old address: %d, want 404", r.status)
	}
	fresh := smallCover(t, base, "releases")
	if r := call(t, http.MethodGet, fresh, "", ""); fresh == old || r.status != 200 {
		t.Errorf("the new address: %d, want 200", r.status)
	}
}

// Without a database, or with another version's, nothing is made or changed.
func TestRotateArtKeyRefusals(t *testing.T) {
	empty := t.TempDir()
	if code, out, errOut := runRotate(t, empty); code != 1 || out != "" || !strings.Contains(errOut, "rotate-art-key: no database") {
		t.Errorf("no database: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if entries, _ := os.ReadDir(empty); len(entries) != 0 {
		t.Errorf("%d files made in an empty data directory", len(entries))
	}
	if code, out, errOut := runRotate(t, v5DataDir(t)); code != 1 || out != "" || !strings.Contains(errOut, "cassetta serve") {
		t.Errorf("an older schema: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	newer := checkDir(t, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, 1)")
	if code, out, errOut := runRotate(t, newer); code != 1 || out != "" || !strings.Contains(errOut, "newer") {
		t.Errorf("a newer schema: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, errOut := runRotate(t, empty, "extra"); code != 2 || !strings.Contains(errOut, "usage") {
		t.Errorf("an argument: exit %d, stderr %q", code, errOut)
	}
	t.Setenv("CASSETTA_LOG_LEVEL", "loud")
	if code, _, errOut := runRotate(t, empty); code != 1 || !strings.Contains(errOut, "configuration") {
		t.Errorf("an invalid configuration: exit %d, stderr %q", code, errOut)
	}
}

// While another process keeps the database's writer busy the command gives up, says so and changes nothing.
func TestRotateArtKeyBusy(t *testing.T) {
	defer func(d time.Duration) { rotateWait = d }(rotateWait)
	rotateWait = time.Millisecond // SQLite's own wait for a lock comes first
	dir := checkDir(t, `INSERT INTO settings (key, value) VALUES ('art_key', '"old"')`)
	db, err := sqlite.Open(t.Context(), dir+"/"+dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tx, err := db.Write.BeginTx(t.Context(), nil) // the DSN makes it an immediate one: it holds the writer
	if err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runRotate(t, dir); code != 1 || out != "" || !strings.Contains(errOut, "busy") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := oneValue(t, `SELECT value FROM settings WHERE key = 'art_key'`, dir); got != `"old"` {
		t.Error("the key changed")
	}
}

// A batch of an import holds the writer longer than SQLite waits for it: the command tries again.
func TestRotateArtKeyWaitsForAnImportsBatch(t *testing.T) {
	dir := checkDir(t)
	db, err := sqlite.Open(t.Context(), dir+"/"+dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tx, err := db.Write.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	released := make(chan error, 1)
	time.AfterFunc((sqlite.BusyTimeoutMS+500)*time.Millisecond, func() { released <- tx.Rollback() })
	code, _, errOut := runRotate(t, dir)
	if err := <-released; err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}
