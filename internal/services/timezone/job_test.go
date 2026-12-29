package timezone

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// jobFixture is newFixture with a log safe for the job's goroutine.
func jobFixture(t *testing.T) (fixture, *syncBuffer) {
	t.Helper()
	f := newFixture(t)
	log := &syncBuffer{}
	f.svc = NewService(f.store, f.lock, slog.New(slog.NewJSONHandler(log, nil)))
	return f, log
}

func adminCtx(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

// blockRebuild makes the rebuild's transaction wait until the returned function is called.
func blockRebuild(f fixture) (entered <-chan struct{}, unblock func()) {
	in := make(chan struct{})
	gate := make(chan struct{})
	var once sync.Once
	f.store.during = func() error {
		once.Do(func() { close(in) })
		<-gate
		return nil
	}
	return in, sync.OnceFunc(func() { close(gate) })
}

func TestStartRebuildsInTheBackground(t *testing.T) {
	f, _ := jobFixture(t)
	if got := f.svc.Status(); got != (Status{State: StateIdle}) {
		t.Fatalf("Status before any change = %+v", got)
	}
	entered, unblock := blockRebuild(f)
	t.Cleanup(unblock)
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	<-entered
	if got := f.svc.Status(); got != (Status{State: StateRunning, Zone: "America/New_York"}) {
		t.Fatalf("Status while running = %+v", got)
	}
	if err := f.svc.Start(adminCtx(t), "Asia/Tokyo"); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("a second change while one runs: %v, want ErrBusy", err)
	}
	unblock()
	f.svc.Wait()
	if got := f.svc.Status(); got != (Status{State: StateOK, Zone: "America/New_York"}) {
		t.Fatalf("Status after the change = %+v", got)
	}
	f.wantLocalTS(t, "America/New_York")
	// The lock is free again.
	if err := f.svc.Start(adminCtx(t), "Europe/Ljubljana"); err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	f.wantLocalTS(t, "Europe/Ljubljana")
}

// The rebuild outlives the request that started it.
func TestStartOutlivesTheRequest(t *testing.T) {
	f, _ := jobFixture(t)
	entered, unblock := blockRebuild(f)
	ctx, cancel := context.WithCancel(adminCtx(t))
	if err := f.svc.Start(ctx, "America/New_York"); err != nil {
		t.Fatal(err)
	}
	<-entered
	cancel()
	unblock()
	f.svc.Wait()
	if got := f.svc.Status().State; got != StateOK {
		t.Fatalf("State = %s, want ok", got)
	}
	f.wantLocalTS(t, "America/New_York")
}

func TestStartFailureKeepsTheOldZone(t *testing.T) {
	f, log := jobFixture(t)
	before := f.state(t)
	f.store.during = func() error { return errors.New("disk I/O error") }
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	if got := f.svc.Status(); got != (Status{State: StateFailed, Zone: "America/New_York"}) {
		t.Fatalf("Status = %+v, want failed", got)
	}
	if after := f.state(t); !equal(before, after) {
		t.Fatalf("a failed change wrote: %v -> %v", before, after)
	}
	if !strings.Contains(log.String(), "timezone change failed") || !strings.Contains(log.String(), "disk I/O error") {
		t.Fatalf("the log doesn't say why: %s", log)
	}
	f.store.during = nil
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatalf("the lock wasn't released: %v", err)
	}
	f.svc.Wait()
}

func equal(a, b []string) bool { return strings.Join(a, "\n") == strings.Join(b, "\n") }

// Refusals come back at once and start nothing: a guest, a name that isn't a zone, another job holding the lock.
func TestStartRefusals(t *testing.T) {
	f, _ := jobFixture(t)
	if err := f.svc.Start(t.Context(), "America/New_York"); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest: %v, want ErrUnauthorized", err)
	}
	var ve *errs.ValidationError
	for _, z := range []string{"", "Not/AZone", "Local", "../etc/passwd"} {
		if err := f.svc.Start(adminCtx(t), z); !errors.As(err, &ve) || ve.Fields[0] != (errs.FieldError{Path: "/timezone", Rule: "ianaZone"}) {
			t.Fatalf("zone %q: %v, want /timezone ianaZone", z, err)
		}
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Start(adminCtx(t), "America/New_York"); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("another job holds the lock: %v, want ErrBusy", err)
	}
	_ = release()
	f.svc.Wait()
	if got := f.svc.Status(); got != (Status{State: StateIdle}) {
		t.Fatalf("Status after refusals = %+v, want idle", got)
	}
	f.wantLocalTS(t, "Europe/Ljubljana")
}

// Shutdown waits for a running change.
func TestWaitWaitsForTheRunningChange(t *testing.T) {
	f, _ := jobFixture(t)
	entered, unblock := blockRebuild(f)
	t.Cleanup(unblock)
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	<-entered
	done := make(chan struct{})
	go func() { f.svc.Wait(); close(done) }()
	select {
	case <-done:
		t.Fatal("Wait returned while the change runs")
	case <-time.After(50 * time.Millisecond):
	}
	unblock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Wait didn't return after the change")
	}
}

// With a stored zone that isn't one, the startup check retries with its backoff; a change to a valid zone wakes it,
// so the server gets ready without waiting out the backoff (ADR-0014 amendment).
func TestStartWakesTheStartupCheck(t *testing.T) {
	f, log := jobFixture(t)
	if err := f.store.SetSetting(t.Context(), persistence.SettingTimezone, json.RawMessage(`"Not/AZone"`)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- f.svc.EnsureRulesAtStartup(t.Context(), func(int) time.Duration { return time.Hour }) }()
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(log.String(), "not an IANA zone"); {
		if time.Now().After(deadline) {
			t.Fatalf("the startup check didn't fail: %s", log)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("EnsureRulesAtStartup = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the startup check still waits out its backoff")
	}
	f.svc.Wait()
	f.wantLocalTS(t, "America/New_York")
}

// hookLock runs after once, right after the first release of the lock it wraps.
type hookLock struct {
	Locker
	once  sync.Once
	after func()
}

func (l *hookLock) TryAcquire() (func() error, error) {
	release, err := l.Locker.TryAcquire()
	if err != nil {
		return nil, err
	}
	return func() error {
		err := release()
		l.once.Do(l.after)
		return err
	}, nil
}

// A change that starts the moment the previous one releases the lock keeps its status: the previous one recorded
// its outcome before it let go.
func TestStatusOfALaterChangeIsKept(t *testing.T) {
	f, _ := jobFixture(t)
	var unblock func()
	lock := &hookLock{Locker: f.lock}
	lock.after = func() {
		_, unblock = blockRebuild(f)
		if err := f.svc.Start(adminCtx(t), "Asia/Tokyo"); err != nil {
			t.Error(err)
		}
	}
	f.svc.lock = lock
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	<-f.svc.kick // the first change committed, released the lock and recorded its outcome
	got := f.svc.Status()
	unblock()
	f.svc.Wait()
	if got != (Status{State: StateRunning, Zone: "Asia/Tokyo"}) {
		t.Fatalf("Status while the later change runs = %+v, want running Asia/Tokyo", got)
	}
	if got := f.svc.Status(); got != (Status{State: StateOK, Zone: "Asia/Tokyo"}) {
		t.Fatalf("Status after both = %+v", got)
	}
}

// Shutdown: Close waits for a running change, and from its start no new one begins (503), so none runs against a
// closed database.
func TestCloseRefusesNewChanges(t *testing.T) {
	f, _ := jobFixture(t)
	entered, unblock := blockRebuild(f)
	t.Cleanup(unblock)
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	<-entered
	closed := make(chan struct{})
	go func() { f.svc.Close(); close(closed) }()
	deadline := time.Now().Add(5 * time.Second)
	for { // ErrBusy (the lock is held) until Close has begun
		err := f.svc.Start(adminCtx(t), "Asia/Tokyo")
		if errors.Is(err, errs.ErrUnavailable) {
			break
		}
		if !errors.Is(err, errs.ErrBusy) || time.Now().After(deadline) {
			t.Fatalf("Start while closing: %v, want ErrBusy, then ErrUnavailable", err)
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-closed:
		t.Fatal("Close returned while a change runs")
	default:
	}
	unblock()
	<-closed
	if got := f.svc.Status(); got != (Status{State: StateOK, Zone: "America/New_York"}) {
		t.Fatalf("Status after Close = %+v", got)
	}
	if err := f.svc.Start(adminCtx(t), "Asia/Tokyo"); !errors.Is(err, errs.ErrUnavailable) {
		t.Fatalf("Start after Close: %v, want ErrUnavailable", err)
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatalf("a refused Start kept the job lock: %v", err)
	}
	_ = release()
}

// A panic in a change fails that change, not the server: the job goroutine has no HTTP handler's recovery above it.
// The old zone stays (the transaction rolls back), the lock is released, and the log has the stack.
func TestAPanicFailsTheChangeOnly(t *testing.T) {
	f, log := jobFixture(t)
	before := f.state(t)
	f.store.during = func() error { panic("a bug") }
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	if got := f.svc.Status(); got != (Status{State: StateFailed, Zone: "America/New_York"}) {
		t.Fatalf("Status = %+v, want failed", got)
	}
	if after := f.state(t); !equal(before, after) {
		t.Fatalf("a failed change wrote: %v -> %v", before, after)
	}
	if !strings.Contains(log.String(), "timezone change panicked") || !strings.Contains(log.String(), "goroutine") {
		t.Fatalf("the log has no stack: %s", log)
	}
	f.store.during = nil
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatalf("the lock wasn't released: %v", err)
	}
	f.svc.Wait()
}

// A committed change calls the OnChange hook (it wakes the sync scheduler, ADR-0017); a failed one doesn't.
func TestOnChangeAfterACommittedChange(t *testing.T) {
	f, _ := jobFixture(t)
	var calls atomic.Int32
	f.svc.OnChange(func() { calls.Add(1) })
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	if err := f.svc.Set(t.Context(), "Asia/Tokyo"); err != nil {
		t.Fatal(err)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("%d calls after two changes", n)
	}
	f.store.during = func() error { return errors.New("disk full") }
	if err := f.svc.Set(t.Context(), "Europe/Ljubljana"); err == nil {
		t.Fatal("the failing change succeeded")
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("%d calls: a failed change called the hook", n)
	}
}

// A committed change computes the covers anew, as a tie goes to what was heard first in local time (ADR-0022): still under
// the job lock, before the change is reported done. A failure of that is logged and leaves the change; a failed change
// computes nothing.
func TestAChangeComputesTheCovers(t *testing.T) {
	f, log := jobFixture(t)
	calls, fail := 0, error(nil)
	var to string
	f.svc.ComputeCovers(func(context.Context) error {
		calls++
		if _, err := f.lock.TryAcquire(); !errors.Is(err, errs.ErrBusy) {
			t.Errorf("the job lock was free: %v", err)
		}
		f.wantLocalTS(t, to)
		if got := f.svc.Status(); got.State != StateRunning {
			t.Errorf("reported %+v before the covers were done", got)
		}
		return fail
	})
	for _, to = range []string{"America/New_York", "Asia/Tokyo"} {
		if err := f.svc.Start(adminCtx(t), to); err != nil {
			t.Fatal(err)
		}
		f.svc.Wait()
		if got := f.svc.Status(); got.State != StateOK {
			t.Fatalf("Status = %+v, want ok", got)
		}
		fail = errors.New("disk full")
	}
	if calls != 2 || strings.Count(log.String(), "computing the covers after the timezone change failed") != 1 {
		t.Fatalf("computed %d times, log %s", calls, log)
	}
	f.store.during = func() error { return errors.New("disk full") }
	if err := f.svc.Set(t.Context(), "Europe/Ljubljana"); err == nil || calls != 2 {
		t.Fatalf("a failed change: %v, computed %d times", err, calls)
	}
}

// TestStartTheSameZoneAgain: the zone that is already set ends well at once and has nothing to follow it: no covers, no new plan of the
// scheduled syncs, no warm-up (#42).
func TestStartTheSameZoneAgain(t *testing.T) {
	f, log := jobFixture(t)
	var covers, changes, warmed atomic.Int32
	f.svc.ComputeCovers(func(context.Context) error { covers.Add(1); return nil })
	f.svc.OnChange(func() { changes.Add(1) })
	f.svc.WarmWith(func(context.Context) error { warmed.Add(1); return nil })
	var before []string
	for i := range 2 {
		if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
			t.Fatal(err)
		}
		f.svc.Wait()
		if got, want := f.svc.Status(), (Status{State: StateOK, Zone: "America/New_York"}); got != want {
			t.Fatalf("Status = %+v, want %+v", got, want)
		}
		if i == 0 {
			before = f.state(t)
		}
	}
	if after := f.state(t); !equal(before, after) || len(f.store.bulk) != 1 {
		t.Errorf("the second change made %q of %q, AfterBulkWrite calls %q", after, before, f.store.bulk)
	}
	if c, o, w := covers.Load(), changes.Load(), warmed.Load(); c != 1 || o != 1 || w != 1 {
		t.Errorf("covers %d, OnChange %d, warm-up %d times; want once each", c, o, w)
	}
	if n := strings.Count(log.String(), "timezone rebuild"); n != 1 {
		t.Errorf("%d rebuilds logged: %s", n, log)
	}
}

// A shutdown doesn't wait for the covers: the next start computes them.
func TestCloseEndsComputingTheCovers(t *testing.T) {
	f, log := jobFixture(t)
	entered := make(chan struct{})
	f.svc.ComputeCovers(func(ctx context.Context) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	})
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	<-entered
	f.svc.Close()
	if got := f.svc.Status(); got.State != StateOK {
		t.Fatalf("Status = %+v, want ok: the zone is changed", got)
	}
	if strings.Contains(log.String(), `"WARN"`) {
		t.Errorf("a shutdown is logged as a failure: %s", log)
	}
}

// A committed change warms the result cache at its very end: the lock is free and the change reported done, so neither waits for
// it. A failure is logged; a failed change warms nothing.
func TestAChangeWarmsTheStatistics(t *testing.T) {
	f, log := jobFixture(t)
	calls, fail := 0, error(nil)
	f.svc.WarmWith(func(ctx context.Context) error {
		calls++
		if end, ok := ctx.Deadline(); !ok || time.Until(end) > 2*time.Minute {
			t.Errorf("warming may take until %v (%t)", end, ok)
		}
		release, err := f.lock.TryAcquire()
		if err != nil {
			t.Errorf("the job lock was held: %v", err)
		} else if err := release(); err != nil {
			t.Error(err)
		}
		if got := f.svc.Status(); got.State != StateOK {
			t.Errorf("warming while the change is %+v", got)
		}
		return fail
	})
	for _, to := range []string{"America/New_York", "Asia/Tokyo"} {
		if err := f.svc.Start(adminCtx(t), to); err != nil {
			t.Fatal(err)
		}
		f.svc.Wait()
		fail = errors.New("disk full")
	}
	if calls != 2 || strings.Count(log.String(), "warming the statistics after the timezone change failed") != 1 {
		t.Fatalf("warmed %d times, log %s", calls, log)
	}
	f.store.during = func() error { return errors.New("disk full") }
	if err := f.svc.Start(adminCtx(t), "Europe/Ljubljana"); err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	if got := f.svc.Status(); got.State != StateFailed || calls != 2 {
		t.Fatalf("a failed change: %+v, warmed %d times", got, calls)
	}
}

func TestCloseEndsTheWarmUp(t *testing.T) {
	f, log := jobFixture(t)
	entered := make(chan struct{})
	f.svc.WarmWith(func(ctx context.Context) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	})
	if err := f.svc.Start(adminCtx(t), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	<-entered
	f.svc.Close()
	if strings.Contains(log.String(), `"WARN"`) {
		t.Errorf("a shutdown is logged as a failure: %s", log)
	}
}
