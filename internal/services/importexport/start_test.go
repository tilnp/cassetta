package importexport

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

func adminCtx(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

// countingBody counts the bytes read from it.
type countingBody struct {
	r io.Reader
	n atomic.Int64
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// blockingIngester holds the first batch until unblock is called.
type blockingIngester struct {
	Ingester
	entered chan struct{}
	gate    chan struct{}
	once    sync.Once
}

func (b *blockingIngester) IngestBatch(ctx context.Context, account int64, origin listen.Origin, batch []listen.Raw) (ingest.Result, error) {
	b.once.Do(func() { close(b.entered) })
	select {
	case <-b.gate:
	case <-ctx.Done():
		return ingest.Result{}, ctx.Err()
	}
	return b.Ingester.IngestBatch(ctx, account, origin, batch)
}

// block makes the fixture's imports wait in their first batch.
func block(t *testing.T, f fixture) (entered <-chan struct{}, unblock func()) {
	t.Helper()
	b := &blockingIngester{Ingester: f.svc.ingester, entered: make(chan struct{}), gate: make(chan struct{})}
	f.svc.ingester = b
	unblock = sync.OnceFunc(func() { close(b.gate) })
	t.Cleanup(unblock)
	return b.entered, unblock
}

func TestStartImportsInTheBackground(t *testing.T) {
	f := newFixture(t)
	data := sample(t)
	got, err := f.svc.Start(adminCtx(t), bytes.NewReader(data), false)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == 0 || got.Status != StatusRunning || got.AccountID != f.account || got.Bytes != int64(len(data)) {
		t.Fatalf("Start = %+v", got)
	}
	f.svc.Wait()
	if j := f.job(t, got.ID); j.Status != persistence.ImportOK || j.Inserted != 4 {
		t.Fatalf("after the job: %+v", j)
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.idle(t) {
		t.Fatalf("left %q, or the lock or the upload guard held", names)
	}
}

// The job lock is taken only once the upload is received and checked (ADR-0018): while another job holds it then,
// the upload is refused (409) and deleted; a broken upload gets its own 400 first.
func TestStartTakesTheLockOnceTheUploadIsChecked(t *testing.T) {
	f := newFixture(t)
	release, err := f.lock.TryAcquire() // another job: a sync, a timezone rebuild, a CLI rebuild
	if err != nil {
		t.Fatal(err)
	}
	var ve *errs.ValidationError
	if _, err := f.svc.Start(adminCtx(t), bytes.NewReader([]byte("not a zip")), false); !errors.As(err, &ve) {
		t.Fatalf("no zip while the lock is held: err = %v, want its 400", err)
	}
	data := sample(t)
	body := &countingBody{r: bytes.NewReader(data)}
	if _, err := f.svc.Start(adminCtx(t), body, false); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	if body.n.Load() != int64(len(data)) {
		t.Fatalf("read %d of %d bytes: the lock is taken after the upload", body.n.Load(), len(data))
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	refusedCleanly(t, f)
	if _, err := f.svc.Start(adminCtx(t), bytes.NewReader(data), false); err != nil {
		t.Fatalf("after the other job: %v", err)
	}
	f.svc.Wait()
}

// waitFullyRead waits until body has given all n bytes: the upload is received, and Start checks it next.
func waitFullyRead(t *testing.T, body *countingBody, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); body.n.Load() < int64(n); {
		if time.Now().After(deadline) {
			t.Fatalf("the upload was not read: %d of %d bytes", body.n.Load(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// startAsync runs Start in a goroutine; its result arrives on the channel.
func startAsync(ctx context.Context, f fixture, body io.Reader) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := f.svc.Start(ctx, body, false)
		done <- err
	}()
	return done
}

// inTheLockWait returns once the upload is read in full and waits for the job lock. It needs a synctest bubble.
func inTheLockWait(t *testing.T, done <-chan error, body *countingBody, n int) {
	t.Helper()
	synctest.Wait()
	select {
	case err := <-done:
		t.Fatalf("Start returned %v without waiting for the lock", err)
	default:
	}
	if got := body.n.Load(); got != int64(n) {
		t.Fatalf("the upload waits with %d of %d bytes read", got, n)
	}
}

// The lock wait stays well below a reverse proxy's default read timeout (nginx: 60 s), so a waiting upload is
// answered before the proxy gives up on it.
func TestTheLockWaitDefaultsTo20Seconds(t *testing.T) {
	if got := (Options{}).withDefaults().LockWait; got != 20*time.Second {
		t.Fatalf("LockWait = %v, want 20s", got)
	}
}

// An upload that is received and checked while another job holds the job lock waits for it (ADR-0018): a lock
// freed within the wait lets the import run.
func TestStartWaitsForTheLock(t *testing.T) {
	f := newFixture(t, func(o *Options) { o.LockWait = 10 * time.Second })
	release, err := f.lock.TryAcquire() // a sync that ends soon
	if err != nil {
		t.Fatal(err)
	}
	data := sample(t)
	body := &countingBody{r: bytes.NewReader(data)}
	done := startAsync(adminCtx(t), f, body)
	waitFullyRead(t, body, len(data))
	select {
	case err := <-done:
		t.Fatalf("Start returned %v while the lock was held, want it to wait", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("after the lock was freed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Start still waits after the lock was freed")
	}
	f.svc.Wait()
	if got := f.job(t, 1); got.Status != persistence.ImportOK || got.Inserted != 4 {
		t.Fatalf("the import: %+v", got)
	}
}

// A lock still held when the wait ends refuses the upload (409) and gives its rate-limit token back: the upload was
// fine, only the timing was not.
func TestStartGivesTheTokenBackWhenTheLockStaysBusy(t *testing.T) {
	clock := newFakeClock()
	f := newFixture(t, func(o *Options) {
		o.RateBurst, o.RateEvery, o.Now, o.LockWait = 1, 10*time.Minute, clock.now, 200*time.Millisecond
	})
	release, err := f.lock.TryAcquire() // a job that outlasts the wait
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := f.svc.Start(adminCtx(t), bytes.NewReader(sample(t)), false); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	if waited := time.Since(start); waited < 200*time.Millisecond {
		t.Fatalf("refused after %v, want after the 200ms wait", waited)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	refusedCleanly(t, f)
	if _, err := f.svc.Start(adminCtx(t), bytes.NewReader(sample(t)), false); err != nil {
		t.Fatalf("the next upload: %v, want its token back", err)
	}
	f.svc.Wait()
}

// A client that goes away while its upload waits for the lock ends the wait: the request's context's error, nothing
// left behind.
func TestALockWaitEndsWhenTheClientGoesAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, func(o *Options) { o.LockWait = 10 * time.Second })
		release, err := f.lock.TryAcquire()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(adminCtx(t))
		data := sample(t)
		body := &countingBody{r: bytes.NewReader(data)}
		done := startAsync(ctx, f, body)
		inTheLockWait(t, done, body, len(data))
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want context.Canceled", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the wait outlived the client")
		}
		if err := release(); err != nil {
			t.Fatal(err)
		}
		refusedCleanly(t, f)
	})
}

// Close ends a lock wait at once (503): shutdown never waits for it.
func TestCloseEndsALockWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, func(o *Options) { o.LockWait = 10 * time.Second })
		release, err := f.lock.TryAcquire()
		if err != nil {
			t.Fatal(err)
		}
		data := sample(t)
		body := &countingBody{r: bytes.NewReader(data)}
		done := startAsync(adminCtx(t), f, body)
		inTheLockWait(t, done, body, len(data))
		closed := make(chan struct{})
		go func() {
			f.svc.Close()
			close(closed)
		}()
		select {
		case err := <-done:
			if !errors.Is(err, errs.ErrUnavailable) {
				t.Fatalf("err = %v, want ErrUnavailable", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Close did not end the wait")
		}
		<-closed
		if err := release(); err != nil {
			t.Fatal(err)
		}
		refusedCleanly(t, f)
	})
}

// A slow upload holds no job lock while it is received: a sync (any job) runs meanwhile. Another upload is refused
// before it is read: one upload at a time (the upload guard).
func TestASlowUploadDoesNotBlockASync(t *testing.T) {
	f := newFixture(t)
	data := sample(t)
	pr, pw := io.Pipe()
	t.Cleanup(func() { _ = pw.CloseWithError(errors.New("the test failed")) }) // before the fixture's Close
	type result struct {
		job Job
		err error
	}
	started := make(chan result, 1)
	go func() {
		j, err := f.svc.Start(adminCtx(t), pr, false)
		started <- result{j, err}
	}()
	if _, err := pw.Write(data[:10]); err != nil { // Start is in receive
		t.Fatal(err)
	}
	release, err := f.lock.TryAcquire() // a sync starts while the upload is received
	if err != nil {
		t.Fatalf("a sync during an upload: %v", err)
	}
	if err := release(); err != nil { // and ends
		t.Fatal(err)
	}
	body := &countingBody{r: bytes.NewReader(data)}
	if _, err := f.svc.Start(adminCtx(t), body, false); !errors.Is(err, errs.ErrBusy) || body.n.Load() != 0 {
		t.Fatalf("a second upload: %v after %d bytes, want ErrBusy before reading", err, body.n.Load())
	}
	if _, err := pw.Write(data[10:]); err != nil {
		t.Fatal(err)
	}
	_ = pw.Close()
	r := <-started
	if r.err != nil {
		t.Fatalf("the slow upload: %v", r.err)
	}
	f.svc.Wait()
	if got := f.job(t, r.job.ID); got.Status != persistence.ImportOK || got.Inserted != 4 {
		t.Fatalf("the import: %+v", got)
	}
	if !f.idle(t) {
		t.Fatal("the lock or the upload guard is held after the import")
	}
}

// The account the upload was checked against is still current once the job lock is taken (a user change runs under
// it): else 409, and nothing is left behind.
func TestStartRechecksTheAccountUnderTheLock(t *testing.T) {
	f := newFixture(t)
	data := sample(t)
	pr, pw := io.Pipe()
	t.Cleanup(func() { _ = pw.CloseWithError(errors.New("the test failed")) }) // before the fixture's Close
	refused := make(chan error, 1)
	go func() {
		_, err := f.svc.Start(adminCtx(t), pr, false)
		refused <- err
	}()
	if _, err := pw.Write(data[:10]); err != nil { // Start is in receive
		t.Fatal(err)
	}
	if _, err := f.db.Write.ExecContext(t.Context(), "UPDATE accounts SET is_current = 0"); err != nil { // a user change
		t.Fatal(err)
	}
	if _, err := f.store.CreateAccount(t.Context(), "someone", true, time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := pw.Write(data[10:]); err != nil {
		t.Fatal(err)
	}
	_ = pw.Close()
	if err := <-refused; !errors.Is(err, errs.ErrAccountChanged) {
		t.Fatalf("err = %v, want ErrAccountChanged", err)
	}
	refusedCleanly(t, f)
}

func TestStartRefusesWhileAnImportRuns(t *testing.T) {
	f := newFixture(t)
	entered, unblock := block(t, f)
	first, err := f.svc.Start(adminCtx(t), bytes.NewReader(sample(t)), false)
	if err != nil {
		t.Fatal(err)
	}
	<-entered
	body := &countingBody{r: bytes.NewReader(sample(t))}
	if _, err := f.svc.Start(adminCtx(t), body, false); !errors.Is(err, errs.ErrBusy) || body.n.Load() != 0 {
		t.Fatalf("a second import: %v after %d bytes, want ErrBusy before reading", err, body.n.Load())
	}
	if got := f.job(t, first.ID); got.Status != persistence.ImportRunning || !got.Counted || got.Total != 5 {
		t.Fatalf("the running import: %+v", got)
	}
	unblock()
	f.svc.Wait()
	if got := f.job(t, first.ID); got.Status != persistence.ImportOK {
		t.Fatalf("the first import: %+v", got)
	}
}

// Admin only, checked in the service too (ADR-0015).
func TestStartIsAdminOnly(t *testing.T) {
	f := newFixture(t)
	for _, ctx := range []context.Context{t.Context(), access.WithRole(t.Context(), access.Guest)} {
		body := &countingBody{r: bytes.NewReader(sample(t))}
		if _, err := f.svc.Start(ctx, body, false); !errors.Is(err, errs.ErrUnauthorized) || body.n.Load() != 0 {
			t.Fatalf("err = %v after %d bytes, want ErrUnauthorized before reading", err, body.n.Load())
		}
		if _, err := f.svc.Job(ctx, 1); !errors.Is(err, errs.ErrUnauthorized) {
			t.Fatalf("Job: err = %v, want ErrUnauthorized", err)
		}
	}
	if !f.lockFree(t) {
		t.Fatal("the lock is held")
	}
}

func TestJob(t *testing.T) {
	f := newFixture(t)
	started, err := f.svc.Start(adminCtx(t), bytes.NewReader(sample(t)), false)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	got, err := f.svc.Job(adminCtx(t), started.ID)
	if err != nil || got.ID != started.ID || got.AccountID != f.account || got.Status != StatusOK || !got.Counted ||
		got.Total != 5 || got.Progress.Listens != 5 || got.Progress.Inserted != 4 || got.Progress.Duplicates() != 1 ||
		got.Bytes != started.Bytes || got.Error != "" || !got.CreatedAt.Equal(started.CreatedAt) || got.FinishedAt.IsZero() {
		t.Fatalf("Job = %+v, %v", got, err)
	}
	if _, err := f.svc.Job(adminCtx(t), started.ID+1); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("an unknown job: %v, want ErrNotFound", err)
	}
}

// A refused upload releases the upload guard and leaves no file.
func TestStartCleansUpAfterARefusedUpload(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Start(adminCtx(t), bytes.NewReader([]byte("PK\x03\x04 truncated")), false); err == nil {
		t.Fatal("a truncated zip was accepted")
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.idle(t) {
		t.Fatalf("left %q, or the lock or the upload guard held", names)
	}
	if n := f.count(t, "SELECT count(*) FROM import_jobs"); n != 0 {
		t.Fatalf("%d jobs recorded", n)
	}
}

// Once Close has begun no import starts (503), and Close interrupts a running one.
func TestCloseInterruptsAndRefuses(t *testing.T) {
	f := newFixture(t)
	entered, _ := block(t, f)
	running, err := f.svc.Start(adminCtx(t), bytes.NewReader(sample(t)), false)
	if err != nil {
		t.Fatal(err)
	}
	<-entered
	f.svc.Close()
	got := f.job(t, running.ID)
	if got.Status != persistence.ImportFailed || got.Error != ClassInterrupted || f.count(t, "SELECT count(*) FROM listens") != 0 {
		t.Fatalf("the interrupted import: %+v", got)
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.lockFree(t) {
		t.Fatalf("left %q, or the lock held", names)
	}
	body := &countingBody{r: bytes.NewReader(sample(t))}
	if _, err := f.svc.Start(adminCtx(t), body, false); !errors.Is(err, errs.ErrUnavailable) || body.n.Load() != 0 {
		t.Fatalf("after Close: %v after %d bytes, want ErrUnavailable", err, body.n.Load())
	}
}

// fakeClock is a settable clock, safe for the job goroutine that reads it too.
type fakeClock struct{ unix atomic.Int64 }

func newFakeClock() *fakeClock {
	c := &fakeClock{}
	c.unix.Store(1_700_000_000)
	return c
}
func (c *fakeClock) now() time.Time      { return time.Unix(c.unix.Load(), 0) }
func (c *fakeClock) add(d time.Duration) { c.unix.Add(int64(d / time.Second)) }

// Uploads are rate limited (ADR-0020): every upload that is read costs a token, refused or not; a refusal before
// the body is read (a 409 while another upload or import runs) costs nothing.
func TestStartIsRateLimited(t *testing.T) {
	clock := newFakeClock()
	f := newFixture(t, func(o *Options) { o.RateBurst, o.RateEvery, o.Now = 2, 10*time.Minute, clock.now })
	ctx := adminCtx(t)
	if _, err := f.svc.Start(ctx, bytes.NewReader([]byte("not a zip")), false); err == nil {
		t.Fatal("a text upload started")
	}
	entered, unblock := block(t, f)
	if _, err := f.svc.Start(ctx, bytes.NewReader(sample(t)), false); err != nil {
		t.Fatalf("the second token: %v", err)
	}
	<-entered
	if _, err := f.svc.Start(ctx, bytes.NewReader(sample(t)), false); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("while an import runs: err = %v", err)
	}
	unblock()
	f.svc.Wait()
	body := &countingBody{r: bytes.NewReader(sample(t))}
	_, err := f.svc.Start(ctx, body, false)
	var limited *errs.RateLimitedError
	if !errors.As(err, &limited) || limited.RetryAfter != 10*time.Minute {
		t.Fatalf("past the burst: err = %v", err)
	}
	if body.n.Load() != 0 || len(tmpFiles(t, f.svc.opts.TmpDir)) != 0 || !f.idle(t) {
		t.Fatalf("a limited upload read %d bytes, left a temp file or held the lock or the guard", body.n.Load())
	}
	clock.add(10 * time.Minute)
	if _, err := f.svc.Start(ctx, bytes.NewReader(sample(t)), false); err != nil {
		t.Fatalf("after the refill: %v", err)
	}
	f.svc.Wait()
}

func TestDuplicates(t *testing.T) {
	p := Progress{Listens: 10, Inserted: 4, Rejected: map[listen.Reason]int64{listen.ReasonMalformed: 2, listen.ReasonBlankArtist: 1}}
	if got := p.Duplicates(); got != 3 {
		t.Fatalf("Duplicates = %d, want 3", got)
	}
	if got := (Progress{Listens: 1, Inserted: 2}).Duplicates(); got != 0 {
		t.Fatalf("an inconsistent report: %d, want 0", got)
	}
}

// waitClosed waits until Close has begun.
func waitClosed(f fixture) {
	for {
		f.svc.mu.Lock()
		closed := f.svc.closed
		f.svc.mu.Unlock()
		if closed {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// interruptibleBody is an upload whose client has stalled: a Read waits until Interrupt, as the api's body does.
type interruptibleBody struct {
	head        io.Reader
	reading     chan struct{} // closed once a Read waits
	interrupted chan struct{}
}

func (b *interruptibleBody) Read(p []byte) (int, error) {
	if n, err := b.head.Read(p); err == nil {
		return n, nil
	}
	close(b.reading)
	<-b.interrupted
	return 0, os.ErrDeadlineExceeded
}

func (b *interruptibleBody) Interrupt() { close(b.interrupted) }

// Close ends an upload that is still being received (owner, 2026-12-22): at once when its client has stalled, and before
// the next bytes when it keeps sending. Start says ErrUnavailable (503), and nothing is left.
func TestCloseEndsAnUpload(t *testing.T) {
	for name, stalled := range map[string]bool{"stalled": true, "sending": false} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			var body io.Reader
			if stalled {
				b := &interruptibleBody{head: strings.NewReader("PK\x03\x04 data"), reading: make(chan struct{}), interrupted: make(chan struct{})}
				body = b
				go func() { <-b.reading; f.svc.Close() }()
			} else {
				body = readerFunc(func(p []byte) (int, error) { // endless
					go f.svc.Close()
					time.Sleep(time.Millisecond)
					return copy(p, "PK\x03\x04"), nil
				})
			}
			done := make(chan error, 1)
			go func() {
				_, err := f.svc.Start(adminCtx(t), body, false)
				done <- err
			}()
			select {
			case err := <-done:
				if !errors.Is(err, errs.ErrUnavailable) {
					t.Fatalf("err = %v, want ErrUnavailable", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Close did not end the upload")
			}
			f.svc.Close()
			refusedCleanly(t, f)
		})
	}
}

type readerFunc func([]byte) (int, error)

func (r readerFunc) Read(p []byte) (int, error) { return r(p) }

// closesFirst is a job lock that is taken only once Close has begun.
type closesFirst struct {
	Locker
	f fixture
}

func (c closesFirst) TryAcquire() (func() error, error) {
	go c.f.svc.Close()
	waitClosed(c.f)
	return c.Locker.TryAcquire()
}

// A Close that begins after the upload but before its import runs still interrupts the import Start then starts:
// shutdown never waits for a whole import.
func TestCloseDuringStartInterruptsItsImport(t *testing.T) {
	f := newFixture(t)
	block(t, f) // an import that ran would wait in its first batch until the test ends
	f.svc.lock = closesFirst{f.svc.lock, f}
	j, err := f.svc.Start(adminCtx(t), bytes.NewReader(sample(t)), false)
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() {
		f.svc.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waits for the import Start began")
	}
	if got := f.job(t, j.ID); got.Status != persistence.ImportFailed || got.Error != ClassInterrupted {
		t.Fatalf("the import: %+v, want failed as interrupted", got)
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.lockFree(t) {
		t.Fatalf("left %q, or the lock held", names)
	}
}
