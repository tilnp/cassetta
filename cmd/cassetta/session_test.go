package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/config"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/auth"
	"github.com/tilnp/cassetta/internal/services/period"
)

// startServe runs serve with the current environment until the test stops it; it returns the address and stderr.
func startServe(t *testing.T) (addr string, stderr *syncBuffer, stopServe func()) {
	t.Helper()
	stderr = &syncBuffer{}
	code := make(chan int, 1)
	go func() { code <- run([]string{"serve"}, io.Discard, stderr) }()
	addr, _ = waitForLog(t, stderr, "listening")["addr"].(string)
	stopped := false
	stopServe = func() {
		t.Helper()
		if stopped {
			return
		}
		stopped = true
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		select {
		case c := <-code:
			if c != 0 {
				t.Fatalf("exit code = %d; stderr:\n%s", c, stderr.String())
			}
		case <-time.After(10 * time.Second):
			t.Fatal("serve did not stop")
		}
	}
	t.Cleanup(stopServe)
	return addr, stderr, stopServe
}

// reply is a response read in full.
type reply struct {
	status  int
	body    string
	cookies []*http.Cookie
	header  http.Header
}

// call sends one request with an optional cookie ("name=value") and the CSRF header on mutations.
func call(t *testing.T, method, url, cookie, body string) reply {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		req.Header.Set("X-Cassetta-CSRF", "1")
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := (&http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return reply{status: resp.StatusCode, body: strings.TrimSpace(string(b)), cookies: resp.Cookies(), header: resp.Header}
}

func role(t *testing.T, base, cookie string) string {
	t.Helper()
	return call(t, http.MethodGet, base+"/api/session", cookie, "").body
}

// login signs in with testAdminPassword and returns the cookie to send back ("name=value").
func login(t *testing.T, base string) string {
	t.Helper()
	r := call(t, http.MethodPost, base+"/api/session", "", `{"password":"`+testAdminPassword+`"}`)
	if r.status != 200 || len(r.cookies) != 1 {
		t.Fatalf("login = %d with %d cookies, want 200 and one", r.status, len(r.cookies))
	}
	c := r.cookies[0]
	if c.Name != "__Host-cassetta_session" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie = %q", r.header.Get("Set-Cookie"))
	}
	return c.Name + "=" + c.Value
}

// The real server signs the admin in and out; the log holds neither the password nor the token.
func TestServeSignsTheAdminInAndOut(t *testing.T) {
	setServeEnv(t)
	addr, stderr, stopServe := startServe(t)
	base := "http://" + addr
	if got := role(t, base, ""); got != `{"role":"guest"}` {
		t.Fatalf("before sign-in: %s", got)
	}
	if r := call(t, http.MethodPost, base+"/api/session", "", `{"password":"wrong password"}`); r.status != 401 {
		t.Fatalf("a wrong password: %d, want 401", r.status)
	}
	cookie := login(t, base)
	if got := role(t, base, cookie); got != `{"role":"admin"}` {
		t.Fatalf("after sign-in: %s", got)
	}
	if r := call(t, http.MethodDelete, base+"/api/session", cookie, ""); r.status != 204 {
		t.Fatalf("logout = %d, want 204", r.status)
	}
	if got := role(t, base, cookie); got != `{"role":"guest"}` {
		t.Fatalf("the cookie after sign-out: %s", got)
	}
	stopServe()
	waitForLog(t, stderr, "admin signed in")
	token := cookie[strings.IndexByte(cookie, '=')+1:]
	for _, secret := range []string{testAdminPassword, "wrong password", token} {
		if strings.Contains(stderr.String(), secret) {
			t.Fatalf("the log holds %q:\n%s", secret, stderr.String())
		}
	}
}

// Sessions of another password than the stored one end at the start: 0.6 had one in its variable and has run on the database in between
// (ADR-0029).
func TestServeEndsTheSessionsOfAnotherPassword(t *testing.T) {
	setServeEnv(t)
	addr, _, stopServe := startServe(t)
	cookie := login(t, "http://"+addr)
	stopServe()

	db, err := openDB(t.Context(), os.Getenv("CASSETTA_DATA_DIR"), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := json.RawMessage(`"` + testAdminHash(t).Fingerprint() + `"`) // the same password, a new salt
	err = sqlite.NewStore(db, sqlite.EmbeddedMigrations()).SetSetting(t.Context(), persistence.SettingAdminCredential, fingerprint)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	addr, stderr, _ := startServe(t)
	if got := role(t, "http://"+addr, cookie); got != `{"role":"guest"}` {
		t.Fatalf("a session of another password: %s", got)
	}
	waitForLog(t, stderr, "the admin password changed: sessions ended")
}

// The real server runs the first-run setup: admin only, once.
func TestServeRunsTheSetup(t *testing.T) {
	setServeEnv(t)
	addr, stderr, stopServe := startServe(t)
	base := "http://" + addr
	if r := call(t, http.MethodGet, base+"/api/setup", "", ""); r.body != `{"complete":false,"passwordNeeded":false,"secureCookies":true}` {
		t.Fatalf("a fresh installation: %d %s", r.status, r.body)
	}
	if r := call(t, http.MethodPost, base+"/api/setup", "", `{"lbUsername":"rob"}`); r.status != 401 {
		t.Fatalf("a guest's setup: %d, want 401", r.status)
	}
	cookie := login(t, base)
	if r := call(t, http.MethodPost, base+"/api/setup", cookie, `{"lbUsername":"rob"}`); r.status != 201 {
		t.Fatalf("the admin's setup: %d %s, want 201", r.status, r.body)
	}
	if r := call(t, http.MethodPost, base+"/api/setup", cookie, `{"lbUsername":"rob"}`); r.status != 409 {
		t.Fatalf("a second setup: %d, want 409", r.status)
	}
	if r := call(t, http.MethodGet, base+"/api/setup", "", ""); r.body != `{"complete":true,"passwordNeeded":false,"secureCookies":true}` {
		t.Fatalf("after setup: %s", r.body)
	}
	if r := call(t, http.MethodGet, base+"/api/settings", cookie, ""); r.status != 200 ||
		!strings.Contains(r.body, `"lbUsername":"rob"`) {
		t.Fatalf("settings after setup: %d %s", r.status, r.body)
	}
	stopServe()
	waitForLog(t, stderr, "setup complete")
	if strings.Contains(stderr.String(), "rob") {
		t.Fatalf("the log names the account:\n%s", stderr.String())
	}
}

// A stored zone that isn't one holds the server unready; setting a valid one through the API makes it ready without
// a restart (ADR-0014 amendment).
func TestServeRepairsAnInvalidStoredZone(t *testing.T) {
	setServeEnv(t)
	dir := t.TempDir()
	useDataDir(t, dir)
	db, err := openDB(t.Context(), dir, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	if err := store.SetSetting(t.Context(), persistence.SettingTimezone, json.RawMessage(`"Not/AZone"`)); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForLog(t, stderr, "the timezone setting is not an IANA zone: the server is not ready until it is set to one")
	if code := getStatus(t, base+"/readyz"); code != 503 {
		t.Fatalf("/readyz = %d, want 503", code)
	}
	cookie := login(t, base)
	r := call(t, http.MethodPut, base+"/api/settings/timezone", cookie, `{"timezone":"Europe/Ljubljana"}`)
	if r.status != 202 {
		t.Fatalf("PUT timezone = %d %s, want 202", r.status, r.body)
	}
	waitForReady(t, addr, stderr)
	if r := call(t, http.MethodGet, base+"/api/settings", cookie, ""); !strings.Contains(r.body, `"timezone":"Europe/Ljubljana"`) {
		t.Fatalf("settings: %s", r.body)
	}
}

// A JSON body still being received when serve is told to stop is answered at once with a 503, as an upload is (ADR-0020),
// whether its client stalls or keeps sending; a body that was refused unread has its answer and holds nothing up
// either. No sign-in is needed for any of them. Before, serve waited out its 8 s and exited 1.
func TestServeAnswersAJSONBodyAtShutdown(t *testing.T) {
	for _, c := range []struct {
		name, request string
		pause         time.Duration // between two bytes of the body
		want          string
	}{
		{"stalled", "POST /api/session", time.Hour, " 503 "},
		{"trickling", "POST /api/session", 20 * time.Millisecond, " 503 "},
		{"refused", "PUT /api/settings/guest-access", time.Hour, " 401 "},
	} {
		t.Run(c.name, func(t *testing.T) {
			setServeEnv(t)
			useDataDir(t, t.TempDir())
			addr, stderr, stopServe := startServe(t)
			waitForReady(t, addr, stderr)
			conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			if _, err := fmt.Fprintf(conn, "%s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\n"+
				"X-Cassetta-CSRF: 1\r\nExpect: 100-continue\r\nContent-Length: 100000\r\n\r\n{", c.request, addr); err != nil {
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
					if _, err := conn.Write([]byte(" ")); err != nil {
						return
					}
				}
			}()
			// net/http sends the 100 when the handler begins to read the body. A body refused unread has its answer instead.
			_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
			answer := bufio.NewReader(conn)
			status, err := answer.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			received := strings.Contains(status, " 100 ")
			if received != (c.want == " 503 ") {
				t.Fatalf("before the shutdown: %q", status)
			}
			start := time.Now()
			stopServe() // SIGTERM; fails unless serve exits 0
			if took := time.Since(start); took > 3*time.Second {
				t.Fatalf("serve took %v to stop", took)
			}
			if received {
				_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				if _, err := answer.ReadString('\n'); err != nil { // the blank line after the 100
					t.Fatal(err)
				}
				if status, err = answer.ReadString('\n'); err != nil {
					t.Fatal(err)
				}
			}
			if !strings.Contains(status, c.want) {
				t.Fatalf("the request got %q; want%s", status, c.want)
			}
		})
	}
}

// A client that sends requests and never reads the answers doesn't make serve run out of its shutdown time and exit 1
// (ADR-0020).
func TestServeStopsForAClientThatNeverReads(t *testing.T) {
	setServeEnv(t)
	useDataDir(t, t.TempDir())
	addr, stderr, stopServe := startServe(t)
	waitForReady(t, addr, stderr)
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	for { // until both directions are full
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		if _, err := conn.Write([]byte("GET / HTTP/1.1\r\nHost: cassetta.test\r\n\r\n")); err != nil {
			break
		}
	}
	stopServe() // SIGTERM; fails unless serve exits 0
}

// A sign-out that waits for the database's writer, which a long transaction holds (a timezone rebuild, an import batch),
// doesn't hold a shutdown up: it is a 503 at once, and the cookie stays (ADR-0015). Before, the server ran out of its 8 s
// and serve exited 1.
func TestServerStopsWhileASignOutWaits(t *testing.T) {
	db, err := openDB(t.Context(), t.TempDir(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	if _, err := store.SetPassword(t.Context(), testAdminHash(t)); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	logger := slog.New(slog.DiscardHandler)
	srv := api.NewHTTPServer(newHandler(ctx, config.Config{SecureCookies: true}, logger, services{
		auth: auth.NewService(store, auth.Options{Logger: logger, Stopping: ctx}),
	}), logger)
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- api.Run(ctx, srv, ln, api.ShutdownTimeout) }()
	base := "http://" + ln.Addr().String()
	cookie := login(t, base)

	tx, err := db.Write.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	before := db.Write.Stats().WaitCount
	answer := make(chan reply, 1)
	go func() {
		defer close(answer) // call ends this goroutine when the connection is cut
		answer <- call(t, http.MethodDelete, base+"/api/session", cookie, "")
	}()
	waitUntil(t, "the sign-out waits for the writer", func() bool { return db.Write.Stats().WaitCount > before })
	start := time.Now()
	stop()
	if err := <-served; err != nil {
		t.Errorf("the server stopped with %v", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("the server took %v to stop", took)
	}
	if r := <-answer; r.status != http.StatusServiceUnavailable || len(r.cookies) != 0 {
		t.Errorf("the sign-out got %d with %d cookies, want 503 and none", r.status, len(r.cookies))
	}
}

// Statistics that wait for the database's read connections don't hold a shutdown up either: a 503 at once.
func TestServerStopsWhileStatisticsWait(t *testing.T) {
	db, err := openDB(t.Context(), t.TempDir(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	logger := slog.New(slog.DiscardHandler)
	srv := api.NewHTTPServer(newHandler(ctx, config.Config{}, logger, services{stats: newStats(ctx, store, period.NewService(store, period.Options{}))}), logger)
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- api.Run(ctx, srv, ln, api.ShutdownTimeout) }()

	for range db.Read.Stats().MaxOpenConnections {
		conn, err := db.Read.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
	}
	const requests = 3
	before := db.Read.Stats().WaitCount
	answers := make(chan reply, requests)
	var wg sync.WaitGroup
	for range requests {
		wg.Go(func() { // call ends this goroutine when the connection is cut
			answers <- call(t, http.MethodGet, "http://"+ln.Addr().String()+"/api/stats/totals?timeframe=all-time", "", "")
		})
	}
	waitUntil(t, "the statistics wait for a connection", func() bool { return db.Read.Stats().WaitCount >= before+requests })
	start := time.Now()
	stop()
	if err := <-served; err != nil {
		t.Errorf("the server stopped with %v", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("the server took %v to stop", took)
	}
	wg.Wait()
	close(answers)
	n := 0
	for r := range answers {
		n++
		if r.status != http.StatusServiceUnavailable {
			t.Errorf("a waiting statistic got %d, want 503", r.status)
		}
	}
	if n != requests {
		t.Errorf("%d of %d statistics were answered", n, requests)
	}
}
