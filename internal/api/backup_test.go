package api_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/backup"
)

// fakeBackups downloads what write writes.
type fakeBackups struct {
	write func(ctx context.Context, w io.Writer) error
	can   error
	made  int
}

func (f *fakeBackups) Download(ctx context.Context, w io.Writer) error {
	f.made++
	return f.write(ctx, w)
}

func (f *fakeBackups) CanDownload(context.Context) error { return f.can }

func backupReq(t *testing.T, method string) *http.Request {
	t.Helper()
	return asAdminReq(newReq(t, method, "/api/backup", nil))
}

// TestGetBackup: a zip to save under a name with its time, never cached.
func TestGetBackup(t *testing.T) {
	f := &fakeBackups{write: func(_ context.Context, w io.Writer) error { _, err := io.WriteString(w, "PK zip"); return err }}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Backups: f})
	r := backupReq(t, http.MethodGet)
	rec := serve(t, h, r)
	if rec.Code != http.StatusOK || rec.Body.String() != "PK zip" {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
	validateResponse(t, r, rec)
	head := rec.Header()
	if head.Get("Content-Type") != "application/zip" || head.Get("Cache-Control") != "no-store" ||
		!regexp.MustCompile(`^attachment; filename="cassetta-backup-\d{4}-\d\d-\d\d-\d{6}\.zip"$`).MatchString(head.Get("Content-Disposition")) {
		t.Errorf("headers %v", head)
	}
	if rec := serve(t, h, newReq(t, http.MethodGet, "/api/backup", nil)); rec.Code != http.StatusUnauthorized || f.made != 1 {
		t.Errorf("a guest: %d, %d backups made; want 401 and 1", rec.Code, f.made)
	}
}

// TestHeadBackupMakesNone: HEAD says whether a download would start, and reads nothing.
func TestHeadBackupMakesNone(t *testing.T) {
	f := &fakeBackups{}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Backups: f})
	if rec := serve(t, h, backupReq(t, http.MethodHead)); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
		t.Errorf("HEAD: %d %v, want 200", rec.Code, rec.Header())
	}
	f.can = errs.ErrConflict
	if rec := serve(t, h, backupReq(t, http.MethodHead)); rec.Code != http.StatusConflict {
		t.Errorf("HEAD during a download: %d, want 409", rec.Code)
	}
	if rec := serve(t, h, newReq(t, http.MethodHead, "/api/backup", nil)); rec.Code != http.StatusUnauthorized {
		t.Errorf("a guest's HEAD: %d, want 401", rec.Code)
	}
	if f.made != 0 {
		t.Errorf("%d backups made", f.made)
	}
}

// TestBackupErrorBeforeTheFirstByte is a problem like any other's, not a file to save.
func TestBackupErrorBeforeTheFirstByte(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want int
	}{"another download": {errs.ErrConflict, 409}, "the database": {errors.New("disk I/O error"), 500}} {
		t.Run(name, func(t *testing.T) {
			h := api.NewHandler(api.Options{
				Auth: &fakeAuth{}, Backups: &fakeBackups{write: func(context.Context, io.Writer) error { return tc.err }},
			})
			r := backupReq(t, http.MethodGet)
			rec := serve(t, h, r)
			if rec.Code != tc.want || rec.Header().Get("Content-Disposition") != "" {
				t.Errorf("%d %v, want %d and no file", rec.Code, rec.Header(), tc.want)
			}
			validateResponse(t, r, rec)
			decodeProblem(t, rec.Header(), rec.Body.Bytes())
		})
	}
}

// TestBackupErrorAfterTheFirstByte: the client must not take the part it got for a whole file, so the connection breaks off.
func TestBackupErrorAfterTheFirstByte(t *testing.T) {
	var log bytes.Buffer
	srv := httptest.NewServer(api.NewHandler(api.Options{
		Auth: &fakeAuth{}, Logger: testLogger(&log),
		Backups: &fakeBackups{write: func(_ context.Context, w io.Writer) error {
			_, _ = io.WriteString(w, "PK and then")
			return errors.New("disk I/O error")
		}},
	}))
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/backup", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(asAdminReq(req))
	if err == nil {
		var body []byte
		body, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if strings.Contains(string(body), "problem") {
			t.Errorf("a problem was added to the file: %q", body)
		}
	}
	if err == nil {
		t.Error("the client got a complete answer")
	}
	srv.Close() // waits for the handler, which logs
	if !strings.Contains(log.String(), "disk I/O error") {
		t.Errorf("the reason isn't logged: %s", &log)
	}
}

// stalledDownload serves a backup of a database that is far larger than what the connection buffers, and starts to download it
// without reading on. ended gets the time the handler took once it ends. It needs a synctest bubble, whose clock stands still while the
// backup is made: a limit on it runs out only once the download waits for its client, however slow the machine is.
func stalledDownload(t *testing.T, opts api.Options) (db *sqlite.DB, ended <-chan time.Duration) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	random := make([]byte, 3<<20)
	_, _ = rand.Read(random) // never fails; nothing a zip makes smaller
	if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO accounts (id, lb_username, created_at, is_current) VALUES (1, 'rob', 0, 1);
		INSERT INTO artists (id, name, created_at) VALUES (1, 'A', 0);
		INSERT INTO tracks (id, artist_id, title, created_at) VALUES (1, 1, 'T', 0);
		INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (1, 'A', 1, 'A')`); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO listens (account_id, listened_at, recording_msid, artist_name, track_name,
			origin, local_ts, track_id, credit_id) VALUES (1, ?, 'm', 'A', ?, 'api', 0, 1, 1)`, i, base64.StdEncoding.EncodeToString(random)); err != nil {
			t.Fatal(err)
		}
	}
	opts.Auth = &fakeAuth{}
	opts.Backups = backup.NewService(sqlite.NewStore(db, sqlite.EmbeddedMigrations()), backup.Options{})
	h := api.NewHandler(opts)
	done := make(chan time.Duration, 1)
	conn, server := net.Pipe() // a real connection's reads would keep the bubble's clock from moving
	t.Cleanup(func() { _ = conn.Close() })
	ln := &oneConn{conn: make(chan net.Conn, 1)}
	ln.conn <- server
	srv := &http.Server{ReadHeaderTimeout: time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() { done <- time.Since(start) }()
		h.ServeHTTP(w, r)
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	if err := asAdminReq(newReq(t, http.MethodGet, "http://cassetta.test/api/backup", nil)).Write(conn); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(conn, make([]byte, 1000)); err != nil { // it has begun
		t.Fatal(err)
	}
	return db, done
}

// oneConn is a listener with the connections in conn.
type oneConn struct {
	conn  chan net.Conn
	close sync.Once
}

func (l *oneConn) Accept() (net.Conn, error) {
	if c, ok := <-l.conn; ok {
		return c, nil
	}
	return nil, net.ErrClosed
}

func (l *oneConn) Close() error { l.close.Do(func() { close(l.conn) }); return nil }

func (l *oneConn) Addr() net.Addr { return &net.TCPAddr{} }

// checkpointed reports whether the whole write-ahead log can be moved into the database file: no open snapshot needs it.
func checkpointed(t *testing.T, db *sqlite.DB) bool {
	t.Helper()
	var busy, frames, moved int
	if err := db.Write.QueryRowContext(t.Context(), "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &moved); err != nil {
		t.Fatal(err)
	}
	return busy == 0
}

func within(t *testing.T, ended <-chan time.Duration, limit time.Duration) time.Duration {
	t.Helper()
	select {
	case took := <-ended:
		return took
	case <-time.After(limit):
		t.Fatalf("the download still runs after %v", limit)
		return 0
	}
}

// TestBackupStalledClient: a client that takes nothing, or is too slow in all, is cut off, and with it the snapshot that would
// make the write-ahead log grow without end (ADR-0019).
func TestBackupStalledClient(t *testing.T) {
	const limit = time.Microsecond // on a real clock it would be over before the first byte
	for name, opts := range map[string]api.Options{
		"idle":  {BackupIdleTimeout: limit},
		"total": {BackupTimeout: limit},
	} {
		inBubble := func(t *testing.T) {
			db, ended := stalledDownload(t, opts)
			if took := within(t, ended, 10*time.Second); took != limit {
				t.Errorf("cut off after %v, want the limit's %v", took, limit)
			}
			if _, err := db.Write.ExecContext(t.Context(), `UPDATE accounts SET created_at = 1`); err != nil {
				t.Fatal(err)
			}
			if !checkpointed(t, db) {
				t.Error("a snapshot is still open")
			}
		}
		t.Run(name, func(t *testing.T) { synctest.Test(t, inBubble) })
	}
}

// TestBackupAtShutdown: a download doesn't hold the shutdown up, also when its client takes nothing.
func TestBackupAtShutdown(t *testing.T) { synctest.Test(t, backupAtShutdown) }

func backupAtShutdown(t *testing.T) {
	stopping, stop := context.WithCancel(t.Context())
	defer stop()
	db, ended := stalledDownload(t, api.Options{Stopping: stopping})
	synctest.Wait()
	select {
	case <-ended:
		t.Fatal("the download ended before the shutdown")
	default:
	}
	stop()
	within(t, ended, 2*time.Second)
	if !checkpointed(t, db) {
		t.Error("a snapshot is still open")
	}

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := serve(t, api.NewHandler(api.Options{Auth: &fakeAuth{}, Stopping: stopping, Backups: &fakeBackups{
			write: func(ctx context.Context, _ io.Writer) error { return ctx.Err() },
		}}), backupReq(t, method))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s during the shutdown: %d, want 503", method, rec.Code)
		}
	}
}

// TestShutdownBeforeTheFirstByte: a download that hasn't begun is answered like every other request during a shutdown.
func TestShutdownBeforeTheFirstByte(t *testing.T) {
	stopping, stop := context.WithCancel(t.Context())
	defer stop()
	begun := make(chan struct{})
	srv := httptest.NewServer(api.NewHandler(api.Options{Auth: &fakeAuth{}, Stopping: stopping, Backups: &fakeBackups{
		write: func(ctx context.Context, _ io.Writer) error {
			close(begun)
			<-ctx.Done()
			return ctx.Err()
		},
	}}))
	defer srv.Close()
	go func() {
		<-begun
		stop()
	}()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/backup", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(asAdminReq(req))
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if body, err := io.ReadAll(resp.Body); err != nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("%d %q (%v), want a whole 503", resp.StatusCode, body, err)
	}
}

// TestAPanicLeavesTheConnectionAlone: a shutdown later on doesn't reach into the connection of a download that has ended, whatever ended it.
func TestAPanicLeavesTheConnectionAlone(t *testing.T) {
	stopping, stop := context.WithCancel(t.Context())
	defer stop()
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Stopping: stopping, Backups: &fakeBackups{
		write: func(context.Context, io.Writer) error { panic("a bug") },
	}})
	w := &deadlines{ResponseWriter: httptest.NewRecorder()}
	h.ServeHTTP(w, backupReq(t, http.MethodGet))
	before := w.set.Load()
	stop()
	time.Sleep(50 * time.Millisecond)
	if n := w.set.Load() - before; n != 0 {
		t.Errorf("the write deadline moved %d times after the answer", n)
	}
}

// deadlines counts how often a connection's write deadline is set.
type deadlines struct {
	http.ResponseWriter
	set atomic.Int32
}

func (d *deadlines) SetWriteDeadline(time.Time) error { d.set.Add(1); return nil }
