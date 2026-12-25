package uploads

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// busyLock is a job lock another job holds.
type busyLock struct{}

func (busyLock) TryAcquire() (func() error, error) { return nil, errs.ErrBusy }

// Of all services that share a gate one has an upload, until its job has ended, and all count towards one rate limit (ADR-0018).
func TestOneUploadAtATime(t *testing.T) {
	gate := NewGate(2, time.Hour, func() time.Time { return time.Unix(1000, 0) })
	exports, backups := NewIntake(Options{Gate: gate}), NewIntake(Options{Gate: gate})
	if err := exports.Begin(); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]*Intake{"another export": exports, "a backup": backups} {
		if err := in.Begin(); !errors.Is(err, errs.ErrBusy) {
			t.Errorf("%s during an upload: %v, want ErrBusy", name, err)
		}
	}
	exports.End()
	if err := backups.Begin(); err != nil {
		t.Fatalf("after a refused export: %v", err)
	}
	backups.Free() // its job has ended; what follows it still runs
	if err := exports.Begin(); err != nil {
		t.Fatalf("after a backup's job: %v", err)
	}
	backups.Done()
	exports.End()
	if a, b := exports.Take(), backups.Take(); a != 0 || b != 0 {
		t.Fatalf("the first two uploads wait %v and %v", a, b)
	}
	if exports.Take() == 0 {
		t.Error("the third upload doesn't wait")
	}
	backups.Refund()
	if wait := exports.Take(); wait != 0 {
		t.Errorf("after a refund: %v", wait)
	}
}

// Close ends one service's uploads only, and a job that starts meanwhile is interrupted.
func TestCloseIsOneServices(t *testing.T) {
	gate := NewGate(DefaultRateBurst, DefaultRateEvery, nil)
	exports, backups := NewIntake(Options{Gate: gate}), NewIntake(Options{Gate: gate})
	if err := exports.Begin(); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() { exports.Close(); close(closed) }()
	<-exports.Closing()
	if _, err := exports.Acquire(t.Context(), busyLock{}); !errors.Is(err, errs.ErrUnavailable) {
		t.Errorf("the wait for the job lock: %v, want ErrUnavailable", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for in := exports; ctx.Err() == nil; time.Sleep(time.Millisecond) { // Close marks itself right after it closes Closing
		in.SetRunning(cancel)
	}
	exports.ClearRunning()
	exports.End()
	<-closed
	if err := exports.Begin(); !errors.Is(err, errs.ErrUnavailable) {
		t.Errorf("after Close: %v, want ErrUnavailable", err)
	}
	if err := backups.Begin(); err != nil {
		t.Errorf("the other service: %v", err)
	}
	backups.End()
}
