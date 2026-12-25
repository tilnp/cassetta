// Package uploads receives the zip files the admin uploads, a ListenBrainz export or a backup, for the services whose
// background job reads them (ADR-0018): one at a time, whatever the kind, under a rate limit, streamed to a temp file.
package uploads

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/ratelimit"
)

// Defaults (ADR-0018, ADR-0020).
const (
	DefaultMaxBytes  = 1 << 30
	DefaultRateBurst = 5
	DefaultRateEvery = 10 * time.Minute
	DefaultLockWait  = 20 * time.Second // a job that ends within it refuses no upload; below a proxy's 60 s
)

// Gate is the upload guard: it lets one upload in at a time, until its job has ended, and limits their rate. The services that
// receive uploads share one.
type Gate struct {
	rate *ratelimit.Bucket // every upload that is read takes a token (ADR-0020)

	mu   sync.Mutex
	busy bool
}

// NewGate returns a gate that lets burst uploads in at once, then one per every. now is the clock (nil: the system's).
func NewGate(burst int, every time.Duration, now func() time.Time) *Gate {
	if now == nil {
		now = time.Now
	}
	return &Gate{rate: ratelimit.New(burst, every, now)}
}

// Busy reports whether an upload is received or its job runs.
func (g *Gate) Busy() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.busy
}

func (g *Gate) enter() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.busy {
		return fmt.Errorf("uploads: another upload or its job: %w", errs.ErrBusy)
	}
	g.busy = true
	return nil
}

func (g *Gate) leave() {
	g.mu.Lock()
	g.busy = false
	g.mu.Unlock()
}

// Locker is the global job lock (joblock.Lock).
type Locker interface {
	TryAcquire() (release func() error, err error)
}

// Options configure an Intake. Zero values take the defaults except Dir and Pattern, which are required.
type Options struct {
	Dir      string        // where uploads are written: <data dir>/tmp
	Pattern  string        // names an upload there (os.CreateTemp)
	MaxBytes int64         // an upload's cap
	LockWait time.Duration // how long a received and checked upload waits for a busy job lock
	Gate     *Gate         // shared with the other services that receive uploads; nil: one of its own
	Now      func() time.Time
}

// Intake receives one service's uploads and tracks the job that reads each. A service calls Begin, then Take, Receive and
// Acquire, and End if it refuses the upload; else its job calls ClearRunning and Free when it has ended, and Done when nothing
// of it runs any more.
type Intake struct {
	opts Options
	gate *Gate

	quit   chan struct{} // closed when Close begins: an upload and a wait for the job lock end
	mu     sync.Mutex
	closed bool               // Close has begun: nothing starts
	jobs   sync.WaitGroup     // the uploads and their jobs; Add only under mu, while not closed
	cancel context.CancelFunc // interrupts the running job; nil when none runs
}

// NewIntake returns an intake.
func NewIntake(opts Options) *Intake {
	if opts.MaxBytes == 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	if opts.LockWait == 0 {
		opts.LockWait = DefaultLockWait
	}
	if opts.Gate == nil {
		opts.Gate = NewGate(DefaultRateBurst, DefaultRateEvery, opts.Now)
	}
	return &Intake{opts: opts, gate: opts.Gate, quit: make(chan struct{})}
}

// Begin admits an upload and counts it in: errs.ErrUnavailable once Close has begun (the Add would race with
// Close's Wait), errs.ErrBusy while another upload is received or its job runs. This upload guard, not the job
// lock, covers the upload (ADR-0018): one at a time keeps one upload in Dir and one job's memory, and a slow
// upload holds no job lock. Free (or End, for a refused one) lets the next one in.
func (in *Intake) Begin() error {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.closed {
		return errClosing
	}
	if err := in.gate.enter(); err != nil {
		return err
	}
	in.jobs.Add(1)
	return nil
}

// End releases the upload guard and counts the upload out, for one that was refused.
func (in *Intake) End() {
	in.Free()
	in.Done()
}

// Free releases the upload guard: the next upload may start.
func (in *Intake) Free() { in.gate.leave() }

// Done counts the upload and its job out: Wait and Close don't wait for it any more.
func (in *Intake) Done() { in.jobs.Done() }

// Take takes a token of the rate limit for an upload that is going to be read, or returns how long until there is one.
func (in *Intake) Take() time.Duration { return in.gate.rate.Take() }

// Refund gives the token back: the upload was fine, only the timing was not, and the client sends it again.
func (in *Intake) Refund() { in.gate.rate.Refund() }

// lockPoll is how often Acquire tries the job lock again.
const lockPoll = 100 * time.Millisecond

// Acquire takes the job lock, waiting up to LockWait while another job holds it: then errs.ErrBusy. A client that
// goes away ends the wait with ctx's error, and Close with errs.ErrUnavailable.
func (in *Intake) Acquire(ctx context.Context, lock Locker) (release func() error, err error) {
	timeout := time.NewTimer(in.opts.LockWait)
	defer timeout.Stop()
	poll := time.NewTicker(lockPoll)
	defer poll.Stop()
	for {
		release, err := lock.TryAcquire()
		if !errors.Is(err, errs.ErrBusy) {
			if err != nil {
				return nil, fmt.Errorf("uploads: %w", err)
			}
			return release, nil
		}
		select {
		case <-poll.C:
		case <-timeout.C:
			return nil, fmt.Errorf("uploads: the job lock stayed busy: %w", err)
		case <-ctx.Done():
			return nil, fmt.Errorf("uploads: waiting for the job lock: %w", ctx.Err())
		case <-in.quit:
			return nil, errClosing
		}
	}
}

// SetRunning records how to interrupt the job that starts. Once Close has begun, which may have found no job to cancel while
// the upload was still read, the job is interrupted at once.
func (in *Intake) SetRunning(cancel context.CancelFunc) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.cancel = cancel
	if in.closed {
		cancel()
	}
}

// ClearRunning forgets the job, which has ended. Its service calls it before Free, so no other can run yet.
func (in *Intake) ClearRunning() {
	in.mu.Lock()
	in.cancel = nil
	in.mu.Unlock()
}

// Closing is closed when Close begins.
func (in *Intake) Closing() <-chan struct{} { return in.quit }

// WhileOpen runs fn, which may take at most d, and cancels it when Close begins, which is no error; after that it doesn't run it.
func (in *Intake) WhileOpen(d time.Duration, fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	select {
	case <-in.quit:
		return nil
	default:
	}
	go func() { // ends with fn
		select {
		case <-in.quit:
			cancel()
		case <-ctx.Done():
		}
	}()
	if err := fn(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

// Wait waits for an upload being received and a running job.
func (in *Intake) Wait() { in.jobs.Wait() }

// Close refuses every later upload (errs.ErrUnavailable), interrupts the running job, ends an upload being received and a wait
// for the job lock (errs.ErrUnavailable) and waits for them. A second call only waits.
func (in *Intake) Close() {
	in.mu.Lock()
	if !in.closed {
		close(in.quit)
	}
	in.closed = true
	if in.cancel != nil {
		in.cancel()
	}
	in.mu.Unlock()
	in.jobs.Wait()
}
