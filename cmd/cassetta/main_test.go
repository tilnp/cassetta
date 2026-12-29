package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/config"
	"github.com/tilnp/cassetta/internal/domain/password"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/health"
)

func TestRunVersionPrintsVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}
	if got := out.String(); got != "cassetta dev\n" {
		t.Fatalf("stdout = %q, want %q", got, "cassetta dev\n")
	}
}

func TestRunWithoutCommandPrintsUsageAndFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !bytes.Contains(errOut.Bytes(), []byte("usage: cassetta <command>")) {
		t.Fatalf("stderr = %q, want usage", errOut.String())
	}
}

func TestRunUnknownCommandFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"nope"}, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !bytes.Contains(errOut.Bytes(), []byte(`unknown command "nope"`)) {
		t.Fatalf("stderr = %q, want unknown-command message", errOut.String())
	}
}

// hash-password went away with 0.7 (ADR-0015): whoever still runs it finds set-password in the usage text.
func TestHashPasswordIsGone(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"hash-password"}, &out, &errOut)
	if said := errOut.String(); code != 2 || out.Len() != 0 || !strings.HasPrefix(said, `unknown command "hash-password"`) || !strings.Contains(said, "\n  set-password ") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), said)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestRunVersionFailsWhenStdoutFails(t *testing.T) {
	var errOut bytes.Buffer
	if code := run([]string{"version"}, failingWriter{}, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

// syncBuffer is a bytes.Buffer safe for the server goroutine to write while the test reads.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// waitForLog waits until a JSON log line with the given msg appears and returns it.
func waitForLog(t *testing.T, buf *syncBuffer, msg string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for line := range strings.SplitSeq(buf.String(), "\n") {
			var m map[string]any
			if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == msg {
				return m
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %q log line; stderr:\n%s", msg, buf.String())
	return nil
}

// waitUntil waits until ok is true: the state that a test needs before it goes on. It fails the test if that never comes.
func waitUntil(t *testing.T, state string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never came: %s", state)
		}
	}
}

// testAdminPassword is the admin's password in the data directories of useDataDir.
const testAdminPassword = "correct horse battery staple"

// testAdminHash hashes testAdminPassword with the cheapest accepted parameters.
func testAdminHash(t *testing.T) password.Hash {
	t.Helper()
	h, err := password.NewWithParams(testAdminPassword,
		password.Params{MemoryKiB: password.MinMemoryKiB, Passes: 1, Lanes: 1, SaltLen: 16, KeyLen: 32})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// setServeEnv configures a server on a data directory of its own, with testAdminPassword and nothing else set up.
func setServeEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CASSETTA_LISTEN_ADDR", "127.0.0.1:0")
	useDataDir(t, t.TempDir())
}

// useDataDir configures dir as the data directory and stores testAdminPassword in its database, which it creates if there is none; it never
// migrates one that is there.
func useDataDir(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	open := func() (*sqlite.DB, error) { return sqlite.Open(t.Context(), filepath.Join(dir, dbFile)) }
	if _, err := os.Stat(filepath.Join(dir, dbFile)); errors.Is(err, fs.ErrNotExist) {
		open = func() (*sqlite.DB, error) { return openDB(t.Context(), dir, time.UTC) }
	}
	db, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).SetPassword(t.Context(), testAdminHash(t)); err != nil {
		t.Fatal(err)
	}
}

func TestServeExitsZeroOnSIGTERM(t *testing.T) {
	setServeEnv(t)
	var stderr syncBuffer
	code := make(chan int, 1)
	go func() { code <- run([]string{"serve"}, io.Discard, &stderr) }()

	addr, _ := waitForLog(t, &stderr, "listening")["addr"].(string)
	if code := getStatus(t, "http://"+addr+"/livez"); code != 200 {
		t.Fatalf("/livez = %d, want 200", code)
	}

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-code:
		if c != 0 {
			t.Fatalf("exit code = %d, want 0; stderr:\n%s", c, stderr.String())
		}
	case <-time.After(api.ShutdownTimeout):
		t.Fatal("serve did not exit within the shutdown timeout")
	}
}

func TestServeFailsOnInvalidConfig(t *testing.T) {
	t.Setenv("CASSETTA_LOG_LEVEL", "loud")
	var stderr bytes.Buffer
	if code := run([]string{"serve"}, io.Discard, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "CASSETTA_LOG_LEVEL") || strings.Contains(stderr.String(), "loud") {
		t.Fatalf("stderr = %q, want the variable named and its value absent", stderr.String())
	}
}

func TestServeFailsWhenTheAddressIsTaken(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	setServeEnv(t)
	t.Setenv("CASSETTA_LISTEN_ADDR", ln.Addr().String())
	var stderr syncBuffer
	if code := run([]string{"serve"}, io.Discard, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	waitForLog(t, &stderr, "listen failed") // and not, say, a configuration error
}

// getStatus GETs url with its own transport, so a test can watch http.DefaultTransport for outbound requests.
func getStatus(t *testing.T, url string) int {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// waitForReady polls /readyz until it answers 200: a start holds readiness until the zone rules are checked
// (ADR-0014), which on a fresh database stores them.
func waitForReady(t *testing.T, addr string, stderr *syncBuffer) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); getStatus(t, "http://"+addr+"/readyz") != 200; {
		if time.Now().After(deadline) {
			t.Fatalf("/readyz isn't 200; stderr:\n%s", stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// recordingTransport fails every outbound request and counts it.
type recordingTransport struct {
	mu    sync.Mutex
	hosts []string
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hosts = append(r.hosts, req.URL.Host)
	return nil, errors.New("outbound request refused in tests")
}

// TestReadyzIsReadyAndMakesNoOutboundRequest runs the real server on a fresh data directory (ADR-0021: ListenBrainz
// is never checked).
func TestReadyzIsReadyAndMakesNoOutboundRequest(t *testing.T) {
	rec := &recordingTransport{}
	orig := http.DefaultTransport
	http.DefaultTransport = rec
	t.Cleanup(func() { http.DefaultTransport = orig })

	setServeEnv(t)
	t.Setenv("CASSETTA_DATA_DIR", filepath.Join(t.TempDir(), "new", "data")) // created by serve
	var stderr syncBuffer
	code := make(chan int, 1)
	go func() { code <- run([]string{"serve"}, io.Discard, &stderr) }()
	addr, _ := waitForLog(t, &stderr, "listening")["addr"].(string)

	waitForReady(t, addr, &stderr)
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if c := <-code; c != 0 {
		t.Fatalf("exit code = %d", c)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.hosts) > 0 {
		t.Fatalf("outbound requests to %v", rec.hosts)
	}
}

func TestReadyzIs503WhenTheDatabaseIsDown(t *testing.T) {
	cfg, err := config.Load(config.Source{
		Getenv:   func(string) (string, bool) { return "", false },
		ReadFile: os.ReadFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(t.Context(), t.TempDir(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(t.Context(), cfg, slog.New(slog.DiscardHandler),
		services{health: health.NewService(sqlite.NewStore(db, sqlite.EmbeddedMigrations()), slog.New(slog.DiscardHandler))})
	_ = db.Close()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil))
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), `"status":"unavailable"`) {
		t.Fatalf("/readyz = %d %s, want 503 with the health body", rec.Code, rec.Body)
	}
}

func TestServeFailsWhenTheDataDirIsUnusable(t *testing.T) {
	setServeEnv(t)
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CASSETTA_DATA_DIR", file)
	var stderr syncBuffer
	if code := run([]string{"serve"}, io.Discard, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	waitForLog(t, &stderr, "database unavailable")
}

// TestServesTheEmbeddedFrontend checks the real bundle from web/dist is embedded and served for deep links.
func TestServesTheEmbeddedFrontend(t *testing.T) {
	db, err := openDB(t.Context(), t.TempDir(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	h := newHandler(t.Context(), config.Config{}, slog.New(slog.DiscardHandler),
		services{health: health.NewService(sqlite.NewStore(db, sqlite.EmbeddedMigrations()), slog.New(slog.DiscardHandler))})
	for _, path := range []string{"/", "/some/deep/link"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `<div id="root">`) {
			t.Fatalf("GET %s = %d, want the app shell", path, rec.Code)
		}
	}
}

// TestOpenDBSeedsTheSettings: a new database gets the defaults, the timezone from the configuration; a later start
// with another configured zone keeps the stored one (the admin's setting wins, ADR-0014).
func TestOpenDBSeedsTheSettings(t *testing.T) {
	dir := t.TempDir()
	loc, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	for _, tz := range []*time.Location{loc, time.UTC} {
		db, err := openDB(t.Context(), dir, tz)
		if err != nil {
			t.Fatal(err)
		}
		got, err := sqlite.NewStore(db, sqlite.EmbeddedMigrations()).Setting(t.Context(), "timezone")
		_ = db.Close()
		if err != nil || string(got) != `"Europe/Ljubljana"` {
			t.Fatalf("timezone = %s, %v after opening with %s", got, err, tz)
		}
	}
}
