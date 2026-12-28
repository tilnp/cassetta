package api_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/importexport"
)

// probe is an upload body that counts what was read from it.
type probe struct {
	r  io.Reader
	mu sync.Mutex
	n  int
}

func (p *probe) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.mu.Lock()
	p.n += n
	p.mu.Unlock()
	return n, err
}

func (p *probe) read() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.n
}

// waitingImports is the real import service behind a body that reports the read that finds nothing yet: the client has sent
// after bytes and no more.
type waitingImports struct {
	*importexport.Service
	after   int
	waiting chan struct{}
}

func (w waitingImports) Start(ctx context.Context, body io.Reader, confirm bool) (importexport.Job, error) {
	return w.Service.Start(ctx, &waitingBody{r: body, left: w.after, waiting: w.waiting}, confirm)
}

type waitingBody struct {
	r       io.Reader
	left    int
	waiting chan struct{}
}

func (b *waitingBody) Read(p []byte) (int, error) {
	if b.left == 0 {
		b.left = -1 // once
		close(b.waiting)
	}
	n, err := b.r.Read(p)
	if b.left > 0 {
		b.left -= n
	}
	return n, err
}

// uploader is an importer that reads the whole upload, as the service streams it to its temp file.
type uploader struct {
	mu      sync.Mutex
	calls   int
	before  int // bytes of the probe read before Start
	got     int
	err     error // the body's read error
	confirm bool
	probe   *probe
	hold    time.Duration // how long it works after the body, as the service checks it and waits for the job lock
	ctxErr  error         // its context's error after that
	refuse  error         // what Start refuses the upload with, after reading it
}

func (u *uploader) Start(ctx context.Context, body io.Reader, confirm bool) (importexport.Job, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.calls++
	u.confirm = confirm
	if u.probe != nil {
		u.before = u.probe.read()
	}
	n, err := io.Copy(io.Discard, body)
	u.got, u.err = int(n), err
	time.Sleep(u.hold)
	u.ctxErr = ctx.Err()
	if errors.Is(err, os.ErrDeadlineExceeded) { // as the service answers a body past its read deadline
		return importexport.Job{}, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "read"}}}
	}
	if err != nil {
		return importexport.Job{}, err
	}
	if u.refuse != nil {
		return importexport.Job{}, u.refuse
	}
	return importexport.Job{ID: 7, Status: importexport.StatusRunning, Bytes: n, CreatedAt: time.Unix(1_700_000_000, 0)}, nil
}

func (u *uploader) Job(context.Context, int64) (importexport.Job, error) {
	return importexport.Job{}, errs.ErrNotFound
}

// uploadState is what an uploader saw.
type uploadState struct {
	calls, before, got int
	err, ctxErr        error
	confirm            bool
}

func (u *uploader) state() uploadState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return uploadState{calls: u.calls, before: u.before, got: u.got, err: u.err, ctxErr: u.ctxErr, confirm: u.confirm}
}

// upload is an admin's POST /api/imports of body with the given media type.
func upload(t *testing.T, query, contentType string, body io.Reader) *http.Request {
	t.Helper()
	r := asAdminReq(newReq(t, http.MethodPost, "/api/imports"+query, body))
	r.Header.Set(api.CSRFHeader, "1")
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	return r
}

// The upload reaches the service as a stream (ADR-0018): neither StrictJSON nor the validator buffers or reads it,
// whatever its size within the upload cap.
func TestUploadIsStreamedNotValidated(t *testing.T) {
	data := append([]byte("PK\x03\x04"), bytes.Repeat([]byte("z"), 2<<20)...) // over the JSON bodies' 1 MiB
	p := &probe{r: bytes.NewReader(data)}
	u := &uploader{probe: p}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: u})
	rec := serve(t, h, upload(t, "?confirmUsernameMismatch=true", "application/zip", p))
	st := u.state()
	if rec.Code != http.StatusAccepted || rec.Header().Get("Location") != "/api/imports/7" {
		t.Fatalf("got %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if c := rec.Header().Get("Connection"); c != "" {
		t.Fatalf("Connection: %q after a body read to its end, want it kept", c)
	}
	if st.calls != 1 || st.before != 0 || st.got != len(data) || st.err != nil || !st.confirm {
		t.Fatalf("Start: %+v; want 1 call, nothing read before it, all %d bytes by it, confirmed", st, len(data))
	}
	if !sameJSON(t, rec.Body.String(), `{"id":7,"status":"running","bytes":`+fmt.Sprint(len(data))+`,"total":null,`+
		`"listens":0,"inserted":0,"duplicates":0,"rejected":{"malformed":0,"missingMsid":0,"fractionalListenedAt":0,`+
		`"invalidListenedAt":0,"blankArtistName":0,"blankTrackName":0},"error":null,"createdAt":"2023-11-14T22:13:20Z",`+
		`"finishedAt":null}`) {
		t.Fatalf("body %s", rec.Body.String())
	}
}

// The query is still validated, before the body is read.
func TestUploadQueryIsValidated(t *testing.T) {
	p := &probe{r: strings.NewReader("PK\x03\x04")}
	u := &uploader{}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: u})
	rec := serve(t, h, upload(t, "?confirmUsernameMismatch=maybe", "application/zip", p))
	if calls := u.state().calls; rec.Code != 400 || calls != 0 || p.read() != 0 ||
		!strings.Contains(rec.Body.String(), `{"path":"confirmUsernameMismatch","rule":"type"}`) {
		t.Fatalf("got %d %s after %d calls, %d bytes read", rec.Code, rec.Body.String(), calls, p.read())
	}
}

// The upload must be a zip by its media type (415), checked before the body is read.
func TestUploadMediaType(t *testing.T) {
	for contentType, want := range map[string]int{
		"application/zip": 202, "Application/ZIP": 202, "application/zip; name=export": 202,
		"application/json": 415, "text/plain": 415, "": 415, "application/zip; ;": 415, "application/x-zip": 415,
	} {
		p := &probe{r: strings.NewReader("PK\x03\x04")}
		u := &uploader{}
		h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: u})
		rec := serve(t, h, upload(t, "", contentType, p))
		if rec.Code != want {
			t.Errorf("%q: %d %s, want %d", contentType, rec.Code, rec.Body.String(), want)
		}
		if calls := u.state().calls; want == 415 && (calls != 0 || p.read() != 0) {
			t.Errorf("%q: Start called (%d) or the body read (%d bytes)", contentType, calls, p.read())
		}
	}
}

// An upload over the cap is a 413: by its Content-Length before anything is read, else while it streams; the
// service gets errs.ErrTooLarge from the body.
func TestUploadCap(t *testing.T) {
	const limit = 1000
	newHandler := func(u *uploader) http.Handler {
		return api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: u, MaxUploadBytes: limit})
	}
	u := &uploader{}
	p := &probe{r: strings.NewReader(strings.Repeat("z", 10))}
	r := upload(t, "", "application/zip", p)
	r.ContentLength = limit + 1
	if rec := serve(t, newHandler(u), r); rec.Code != 413 || p.read() != 0 {
		t.Fatalf("a declared length over the cap: %d after %d bytes", rec.Code, p.read())
	}
	if u.state().calls != 0 {
		t.Fatal("Start was called")
	}

	u = &uploader{}
	r = upload(t, "", "application/zip", &probe{r: strings.NewReader(strings.Repeat("z", limit+1))}) // no length
	if rec := serve(t, newHandler(u), r); rec.Code != 413 {
		t.Fatalf("a streamed upload over the cap: %d", rec.Code)
	}
	if st := u.state(); !errors.Is(st.err, errs.ErrTooLarge) || st.got > limit {
		t.Fatalf("the service read %d bytes, then %v; want ErrTooLarge", st.got, st.err)
	}

	u = &uploader{}
	r = upload(t, "", "application/zip", &probe{r: strings.NewReader(strings.Repeat("z", limit))})
	if rec := serve(t, newHandler(u), r); rec.Code != 202 {
		t.Fatalf("an upload at the cap: %d", rec.Code)
	}
}

// uploadServer serves h with the server's timeouts shortened to timeout.
func uploadServer(t *testing.T, h http.Handler, timeout time.Duration) string {
	t.Helper()
	srv := api.NewHTTPServer(h, nil)
	srv.ReadTimeout, srv.WriteTimeout = timeout, timeout
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return "http://" + ln.Addr().String()
}

// trickle sends chunks of the upload with a pause before each, then ends it; it stops when the server hangs up.
func trickle(t *testing.T, url string, chunks int, pause time.Duration) (int, error) {
	t.Helper()
	pr, pw := io.Pipe()
	go func() {
		if _, err := pw.Write([]byte("PK\x03\x04")); err != nil {
			return
		}
		for range chunks {
			time.Sleep(pause)
			if _, err := pw.Write(bytes.Repeat([]byte("z"), 100)); err != nil {
				return
			}
		}
		_ = pw.Close()
	}()
	r := upload(t, "", "application/zip", pr)
	r.URL.Host, r.Host = strings.TrimPrefix(url, "http://"), strings.TrimPrefix(url, "http://")
	r.URL.Scheme, r.RequestURI = "http", ""
	resp, err := http.DefaultClient.Do(r)
	_ = pw.CloseWithError(errors.New("done"))
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

// A slow upload is not cut off by the server's fixed timeouts: each read moves the read deadline (by the idle
// timeout) and the write deadline after it, so the answer after the body can still be written.
func TestUploadOutlivesTheServerTimeouts(t *testing.T) {
	u := &uploader{}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: u, UploadIdleTimeout: 500 * time.Millisecond})
	url := uploadServer(t, h, 300*time.Millisecond)
	code, err := trickle(t, url, 12, 60*time.Millisecond) // about 0.7 s in all
	if st := u.state(); err != nil || code != 202 || st.got != 4+1200 || st.err != nil {
		t.Fatalf("got %d %v; the service read %d bytes, then %v", code, err, st.got, st.err)
	}
}

// After the body the service checks the upload and may wait up to 20 s for the job lock (ADR-0018). The
// request's context outlives the idle timeout meanwhile: net/http clears the read deadline when it starts its read
// after the body (which only watches for the client going away), so the wait is never canceled by it.
func TestTheRequestOutlivesTheIdleTimeoutAfterTheBody(t *testing.T) {
	u := &uploader{hold: 800 * time.Millisecond}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: u, UploadIdleTimeout: 200 * time.Millisecond})
	url := uploadServer(t, h, 200*time.Millisecond)
	code, err := trickle(t, url, 2, 10*time.Millisecond)
	if st := u.state(); st.err != nil || st.ctxErr != nil {
		t.Fatalf("the service's read: %v; its context after the body: %v", st.err, st.ctxErr)
	}
	if err != nil || code != http.StatusAccepted {
		t.Fatalf("the client got %d, %v; want the 202", code, err)
	}
}

// A stalled upload ends at the idle timeout, and any upload at the absolute one (ADR-0018): neither holds the upload
// guard longer. The service sees a deadline error, whichever ended it, and the client is still there for its 400.
func TestUploadTimeouts(t *testing.T) {
	for name, c := range map[string]struct {
		opts   api.Options
		chunks int
		pause  time.Duration
	}{
		"idle":     {opts: api.Options{UploadIdleTimeout: 200 * time.Millisecond}, chunks: 2, pause: 600 * time.Millisecond},
		"absolute": {opts: api.Options{UploadIdleTimeout: 200 * time.Millisecond, UploadTimeout: 500 * time.Millisecond}, chunks: 40, pause: 50 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			u := &uploader{}
			c.opts.Auth, c.opts.Imports = &fakeAuth{}, u
			url := uploadServer(t, api.NewHandler(c.opts), 10*time.Second)
			start := time.Now()
			code, err := trickle(t, url, c.chunks, c.pause)
			if st := u.state(); st.calls != 1 || !errors.Is(st.err, os.ErrDeadlineExceeded) {
				t.Fatalf("the service's read: %v after %d calls, want a deadline error", st.err, st.calls)
			}
			if err != nil || code != http.StatusBadRequest {
				t.Fatalf("the client got %d, %v; want the 400", code, err)
			}
			if d := time.Since(start); d > 1500*time.Millisecond {
				t.Fatalf("the upload ran %v", d)
			}
		})
	}
}

// overAndStall sends r chunked, its one chunk size bytes, then stalls with the connection open, and returns the
// status line the server answers within a second. The server must then hang up soon: a connection it goes on reading
// holds a shutdown up. That is watched for while the test goes on, so that the waits of several run side by side; t
// doesn't end before it.
func overAndStall(t *testing.T, url string, r *http.Request, size int) string {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\nHost: cassetta.test\r\nTransfer-Encoding: chunked\r\n", r.Method, r.URL.RequestURI())
	for k, vs := range r.Header {
		for _, v := range vs {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	fmt.Fprintf(&b, "\r\n%x\r\n%s\r\n", size, strings.Repeat("z", size))
	if _, err := io.WriteString(conn, b.String()); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	answer := bufio.NewReader(conn)
	line, err := answer.ReadString('\n')
	if err != nil {
		_ = conn.Close()
		return err.Error()
	}
	line = strings.TrimSpace(line)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		defer func() { _ = conn.Close() }()
		if _, err := io.Copy(io.Discard, answer); errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("the connection is still open 2 s after the answer %q", line)
		}
	}()
	t.Cleanup(func() { <-watched }) // runs before the server's Close, which was registered first
	return line
}

// A body over its cap is answered at once and the connection closed: the rest is never waited for, which net/http
// would do (up to 256 KiB, until the read deadline) to keep the connection, since the cap's MaxBytesReader can't
// tell a wrapped ResponseWriter to close it. Both caps: an upload's and a JSON body's.
func TestOverTheCapIsAnsweredAtOnce(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: &uploader{}, MaxUploadBytes: 1000, UploadIdleTimeout: 3 * time.Second})
	url := uploadServer(t, h, 3*time.Second)
	if got := overAndStall(t, url, upload(t, "", "application/zip", nil), 1100); !strings.HasPrefix(got, "HTTP/1.1 413") {
		t.Errorf("an upload over its cap: %q within a second, want 413", got)
	}
	login := newReq(t, http.MethodPost, "/api/session", nil)
	login.Header.Set(api.CSRFHeader, "1")
	login.Header.Set("Content-Type", "application/json")
	if got := overAndStall(t, url, login, int(api.MaxBodyBytes)+1); !strings.HasPrefix(got, "HTTP/1.1 413") {
		t.Errorf("a JSON body over its cap: %q within a second, want 413", got)
	}
}

// An upload that ends within its magic bytes, against the real service and a real connection (A8): complete, it is
// answered as no zip; cut off, it is an aborted request like any hang-up (ADR-0025), logged at info. net/http reads the
// same end of file from a client that only closed its sending side, so that one is an aborted request too.
func TestAnUploadCutOffInItsMagicBytes(t *testing.T) {
	_, store, _, lock := settingsFixture(t)
	if _, err := store.CreateAccount(t.Context(), "alice", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		body string
		end  func(*net.TCPConn) error // nil: the body is complete
	}{
		{"complete, empty", "", nil},
		{"complete, 3 bytes", "PK\x03", nil},
		{"hang-up after 0 bytes", "", (*net.TCPConn).Close},
		{"hang-up after 3 bytes", "PK\x03", (*net.TCPConn).Close},
		{"hang-up after the magic bytes", "PK\x03\x04", (*net.TCPConn).Close},
		{"half-closed after 3 bytes", "PK\x03", (*net.TCPConn).CloseWrite},
		{"half-closed after the magic bytes", "PK\x03\x04", (*net.TCPConn).CloseWrite},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log bytes.Buffer
			svc := waitingImports{
				Service: importexport.NewService(store, nil, lock, importexport.Options{TmpDir: t.TempDir()}),
				after:   len(c.body), waiting: make(chan struct{}),
			}
			srv := httptest.NewServer(api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: svc, Logger: testLogger(&log)}))
			defer srv.Close()
			conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			length := len(c.body)
			if c.end != nil {
				length = 1000
			}
			r := upload(t, "", "application/zip", nil)
			var head strings.Builder
			fmt.Fprintf(&head, "POST /api/imports HTTP/1.1\r\nHost: cassetta.test\r\nContent-Length: %d\r\n", length)
			if err := r.Header.Write(&head); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(conn, head.String()+"\r\n"+c.body); err != nil {
				t.Fatal(err)
			}
			status := ""
			if c.end == nil {
				_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				if status, err = bufio.NewReader(conn).ReadString('\n'); err != nil {
					t.Fatal(err)
				}
			} else {
				select {
				case <-svc.waiting:
				case <-time.After(10 * time.Second):
					t.Fatal("the service never waited for the rest of the body")
				}
				if err := c.end(conn.(*net.TCPConn)); err != nil {
					t.Fatal(err)
				}
			}
			srv.Close() // waits for the handler to finish
			var request map[string]any
			for _, l := range logLines(t, &log) {
				if l["msg"] == "request" {
					request = l
				}
			}
			if c.end == nil {
				if !strings.Contains(status, " 400 ") || request["aborted"] != nil {
					t.Fatalf("answered %q, request line %v; want a 400", status, request)
				}
				return
			}
			if request == nil || request["level"] != "INFO" || request["aborted"] != true || request["status"] != float64(0) {
				t.Fatalf("request line %v, want info, aborted, status 0", request)
			}
		})
	}
}

// An upload's conflicts are of their own problem types (ADR-0025), so the client can tell which one it is.
func TestUploadConflictsAreTyped(t *testing.T) {
	_, store, _, lock := settingsFixture(t)
	svc := importexport.NewService(store, nil, lock, importexport.Options{TmpDir: t.TempDir()})
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: svc})
	rec := serve(t, h, upload(t, "", "application/zip", nil))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), problemURI("setup-required")) {
		t.Fatalf("before setup: %d %s, want 409 setup-required", rec.Code, rec.Body)
	}
	for name, err := range map[string]error{"job-running": errs.ErrBusy, "account-changed": errs.ErrAccountChanged} {
		h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: &uploader{probe: &probe{r: strings.NewReader("")}, refuse: err}})
		rec := serve(t, h, upload(t, "", "application/zip", nil))
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), problemURI(name)) {
			t.Errorf("%v: %d %s, want 409 %s", err, rec.Code, rec.Body, name)
		}
	}
}

// An upload refused before its body is read to its end is answered at once and its connection closed, however little is
// left: net/http would wait for the rest first (up to 256 KiB, until the read deadline), so a client that stalls got no
// answer and held a shutdown up (ADR-0018). The real service, each refusal on a connection of its own.
func TestARefusedUploadIsAnsweredAtOnce(t *testing.T) {
	_, store, _, lock := settingsFixture(t)
	svc := importexport.NewService(store, nil, lock, importexport.Options{TmpDir: t.TempDir()})
	url := uploadServer(t, api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: svc}), 10*time.Second)
	refused := func(name, want string, r *http.Request) {
		t.Run(name, func(t *testing.T) {
			if got := overAndStall(t, url, r, 4); !strings.Contains(got, want) {
				t.Errorf("answered %q, want %s", got, want)
			}
		})
	}
	guest := newReq(t, http.MethodPost, "/api/imports", nil)
	guest.Header.Set(api.CSRFHeader, "1")
	guest.Header.Set("Content-Type", "application/zip")
	refused("not signed in", " 401 ", guest)
	refused("another media type", " 415 ", upload(t, "", "text/plain", nil))
	refused("no account", " 409 ", upload(t, "", "application/zip", nil))
	if _, err := store.CreateAccount(t.Context(), "alice", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	refused("no zip", " 400 ", upload(t, "", "application/zip", nil))
}

// closingAccounts is a store in whose account lookup the service's Close begins: after Start was let in, before its
// first read.
type closingAccounts struct {
	*sqlite.Store
	svc **importexport.Service
}

func (c closingAccounts) CurrentAccount(ctx context.Context) (persistence.Account, error) {
	go (*c.svc).Close()
	for ctx.Err() == nil { // until Close has begun, another upload is refused as busy
		if _, err := (*c.svc).Start(ctx, nil, false); !errors.Is(err, errs.ErrBusy) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	return c.Store.CurrentAccount(ctx)
}

// A shutdown that begins just before the upload's first read ends it at once too, whatever the client does.
func TestAShutdownBeforeTheFirstRead(t *testing.T) {
	_, store, _, lock := settingsFixture(t)
	if _, err := store.CreateAccount(t.Context(), "alice", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	for range 20 { // the reads and Close race
		var svc *importexport.Service
		svc = importexport.NewService(closingAccounts{store, &svc}, nil, lock, importexport.Options{TmpDir: t.TempDir()})
		url := uploadServer(t, api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: svc}), 10*time.Second)
		if got := overAndStall(t, url, upload(t, "", "application/zip", nil), 4); !strings.Contains(got, " 503 ") {
			t.Fatalf("answered %q, want the 503", got)
		}
	}
}

// Any answer, not only an upload's, is sent at once and its connection closed when the request's body hasn't been read to
// its end (ADR-0020): net/http would wait for the rest first, until the read deadline.
func TestARefusedBodyIsAnsweredAtOnce(t *testing.T) {
	guest := jsonPost(t, "/api/syncs", "")
	noCSRF := jsonPost(t, "/api/session", "")
	noCSRF.Header.Del(api.CSRFHeader)
	for name, c := range map[string]struct {
		r    *http.Request
		want string
	}{
		"not signed in":       {guest, " 401 "},
		"no CSRF header":      {noCSRF, " 403 "},
		"unknown path":        {jsonPost(t, "/api/nope", ""), " 404 "},
		"a body nobody reads": {newReq(t, http.MethodGet, "/livez", nil), " 200 "},
		"a page":              {newReq(t, http.MethodGet, "/", nil), " 200 "},
		"no such method":      {jsonPost(t, "/stats", ""), " 405 "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			url := uploadServer(t, api.NewHandler(api.Options{Auth: &fakeAuth{}, SPA: spaFS()}), 10*time.Second)
			if got := overAndStall(t, url, c.r, 4); !strings.Contains(got, c.want) {
				t.Errorf("answered %q, want %s", got, c.want)
			}
		})
	}
}

// A body that was read to its end keeps the connection, whatever the answer.
func TestABodyThatWasReadKeepsTheConnection(t *testing.T) {
	url := uploadServer(t, api.NewHandler(api.Options{Auth: &fakeAuth{}}), 10*time.Second)
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	answers := bufio.NewReader(conn)
	for i, c := range []struct {
		body string
		want int
	}{{`{"password":"right"}`, 200}, {`{`, 400}, {`{"password":"right"}`, 200}} {
		if _, err := fmt.Fprintf(conn, "POST /api/session HTTP/1.1\r\nHost: cassetta.test\r\nContent-Type: application/json\r\n"+
			"%s: 1\r\nContent-Length: %d\r\n\r\n%s", api.CSRFHeader, len(c.body), c.body); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(answers, nil)
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != c.want || resp.Close {
			t.Fatalf("request %d: %d, closed %v; want %d on a kept connection", i, resp.StatusCode, resp.Close, c.want)
		}
	}
}

// A client that asks for the connection to be closed (HTTP/1.0 does by default, so do some proxies) gets its answer too when
// its body is refused while it is still sending: the server reads on for a moment. net/http closes such a connection at
// once, and the unread data makes that a reset, which can take the answer with it.
func TestARefusedBodyOfAClosingClientIsReadOn(t *testing.T) {
	for name, c := range map[string]struct{ head, want string }{
		"not signed in, Connection: close": {"POST /api/imports HTTP/1.1\r\nConnection: close", " 401 "},
		"not signed in, HTTP/1.0":          {"POST /api/syncs HTTP/1.0", " 401 "},
		"over the cap":                     {"POST /api/session HTTP/1.1\r\nConnection: close", " 413 "},
		"no body in the spec":              {"DELETE /api/session HTTP/1.1\r\nConnection: close", " 204 "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			url := uploadServer(t, api.NewHandler(api.Options{Auth: &fakeAuth{}, MaxUploadBytes: 1000}), 10*time.Second)
			conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(url, "http://"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			if _, err := fmt.Fprintf(conn, "%s\r\nHost: cassetta.test\r\n%s: 1\r\nContent-Type: application/json\r\nContent-Length: 9000000\r\n\r\n%s",
				c.head, api.CSRFHeader, strings.Repeat("z", 1_200_000)); err != nil {
				t.Fatal(err)
			}
			answer := bufio.NewReader(conn)
			status, err := answer.ReadString('\n')
			if err != nil || !strings.Contains(status, c.want) {
				t.Fatalf("answered %q, %v; want%s", status, err, c.want)
			}
			start := time.Now()
			if _, err := io.Copy(io.Discard, answer); err != nil {
				t.Fatalf("the connection was reset: %v", err)
			}
			if took := time.Since(start); took < 200*time.Millisecond || took > 2*time.Second {
				t.Errorf("hung up %v after the answer, want about 0.5 s", took)
			}
		})
	}
}

// That answer is complete at once, not only when the server stops reading on: a client that keeps sending gets all of it.
func TestARefusalIsCompleteWhileTheServerReadsOn(t *testing.T) {
	url := uploadServer(t, api.NewHandler(api.Options{Auth: &fakeAuth{}}), 10*time.Second)
	for _, proto := range []string{"HTTP/1.1", "HTTP/1.0"} {
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(url, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		start := time.Now()
		if _, err := fmt.Fprintf(conn, "POST /api/imports %s\r\nHost: cassetta.test\r\nConnection: close\r\n%s: 1\r\n"+
			"Content-Length: 900000000\r\n\r\n", proto, api.CSRFHeader); err != nil {
			t.Fatal(err)
		}
		go func() {
			for chunk := make([]byte, 1000); ; time.Sleep(5 * time.Millisecond) {
				if _, err := conn.Write(chunk); err != nil {
					return
				}
			}
		}()
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatalf("%s: %v", proto, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if took := time.Since(start); err != nil || resp.StatusCode != http.StatusUnauthorized || took > 300*time.Millisecond {
			t.Errorf("%s: %d %q, %v after %v; want the whole 401 at once", proto, resp.StatusCode, body, err, took)
		}
	}
}

// An answer without a length, which is complete only once the handler has returned, doesn't wait for the body either.
func TestAnAnswerWithoutALengthDoesntWaitForTheBody(t *testing.T) {
	url := uploadServer(t, api.NewHandler(api.Options{Auth: &fakeAuth{}}), 10*time.Second)
	for _, proto := range []string{"HTTP/1.1", "HTTP/1.0"} {
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(url, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		start := time.Now()
		if _, err := fmt.Fprintf(conn, "GET /livez %s\r\nHost: cassetta.test\r\nConnection: close\r\nContent-Length: 1000\r\n\r\n",
			proto); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatalf("%s: %v", proto, err)
		}
		_, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if took := time.Since(start); err != nil || resp.StatusCode != http.StatusOK || took > 300*time.Millisecond {
			t.Errorf("%s: %d, %v after %v; want the whole 200 at once", proto, resp.StatusCode, err, took)
		}
	}
}
