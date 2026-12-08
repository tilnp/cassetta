package importexport

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"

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
	if got.ID == 0 || got.Status != persistence.ImportRunning || got.AccountID != f.account || got.Bytes != int64(len(data)) {
		t.Fatalf("Start = %+v", got)
	}
	f.svc.Wait()
	if j := f.job(t, got.ID); j.Status != persistence.ImportOK || j.Inserted != 4 {
		t.Fatalf("after the job: %+v", j)
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.lockFree(t) {
		t.Fatalf("left %q, or the lock held", names)
	}
}

// The job lock is taken before the body is read (ADR-0018): while any job holds it, nothing is read or written.
func TestStartRefusesWhileAJobHoldsTheLock(t *testing.T) {
	f := newFixture(t)
	release, err := f.lock.TryAcquire() // another job: a sync, a timezone rebuild, a CLI rebuild
	if err != nil {
		t.Fatal(err)
	}
	body := &countingBody{r: bytes.NewReader(sample(t))}
	if _, err := f.svc.Start(adminCtx(t), body, false); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
	if body.n.Load() != 0 || len(tmpFiles(t, f.svc.opts.TmpDir)) != 0 || f.count(t, "SELECT count(*) FROM import_jobs") != 0 {
		t.Fatalf("read %d bytes, or wrote something", body.n.Load())
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Start(adminCtx(t), bytes.NewReader(sample(t)), false); err != nil {
		t.Fatalf("after the other job: %v", err)
	}
	f.svc.Wait()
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
	if err != nil || got.ID != started.ID || got.Status != persistence.ImportOK {
		t.Fatalf("Job = %+v, %v", got, err)
	}
	if _, err := f.svc.Job(adminCtx(t), started.ID+1); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("an unknown job: %v, want ErrNotFound", err)
	}
}

// A failure after the lock was taken releases it and leaves no file.
func TestStartCleansUpAfterARefusedUpload(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Start(adminCtx(t), bytes.NewReader([]byte("PK\x03\x04 truncated")), false); err == nil {
		t.Fatal("a truncated zip was accepted")
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.lockFree(t) {
		t.Fatalf("left %q, or the lock held", names)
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
