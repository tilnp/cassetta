package timezone

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// State is how this process's last timezone change went.
type State string

// The states of a timezone change.
const (
	StateIdle    State = "idle"    // none since the server started
	StateRunning State = "running" // the rebuild runs
	StateOK      State = "ok"      // committed
	StateFailed  State = "failed"  // rolled back: the old zone stays
)

// Status is this process's last timezone change.
type Status struct {
	State State
	Zone  string // the zone it set; "" when idle
}

// Status reports the last timezone change.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Start changes the timezone to zone in the background (ADR-0014 amendment), as Set does. Admin only
// (errs.ErrUnauthorized); a name that isn't a zone is a *errs.ValidationError, errs.ErrBusy is returned while any
// job holds the lock and errs.ErrUnavailable once Close has begun: these come back at once and start nothing. Otherwise Start returns once it holds the job lock;
// the rebuild runs without ctx's cancellation (the request ends first), Status reports it, Wait waits for it, and
// when it commits a waiting startup rules check tries again at once. The zone that is already set is reported the same
// way, as nothing is left to do. It works while the server isn't ready.
func (s *Service) Start(ctx context.Context, zone string) error {
	if err := access.RequireAdmin(ctx); err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	loc, err := load(zone)
	if err != nil {
		return err
	}
	if err := s.addJob(); err != nil {
		return err
	}
	release, err := s.acquire()
	if err != nil {
		s.jobs.Done()
		return err
	}
	s.setStatus(Status{State: StateRunning, Zone: zone})
	go func() {
		defer s.jobs.Done()
		jctx := context.WithoutCancel(ctx)
		rebuilt, err := s.setRecovered(jctx, zone, loc)
		// The outcome is recorded while the lock is held: a change that starts once it is released keeps its own.
		if err != nil {
			s.log.ErrorContext(jctx, "timezone change failed", "err", err.Error())
			s.setStatus(Status{State: StateFailed, Zone: zone})
		} else {
			s.setStatus(Status{State: StateOK, Zone: zone})
		}
		if rerr := release(); rerr != nil { // the change itself is done; only the lock file failed to close
			s.log.WarnContext(jctx, "the job lock was not released cleanly", "err", rerr.Error())
		}
		if err != nil {
			return
		}
		select { // after the release, so the woken rules check can take the lock
		case s.kick <- struct{}{}:
		default: // a kick is already waiting
		}
		if !rebuilt {
			return // nothing the cache holds has changed
		}
		wctx, cancel := context.WithTimeout(jctx, warmTimeout)
		defer cancel()
		s.followUp(wctx, s.warm, "warming the statistics after the timezone change failed")
	}()
	return nil
}

// warmTimeout bounds the warm-up after a change: seconds at 1M listens, longer on a small machine.
const warmTimeout = 2 * time.Minute

// errPanicked is a change that panicked: a bug, failed like any other error.
var errPanicked = errors.New("timezone: the change panicked")

// setRecovered is set with a panic turned into an error: no HTTP handler's recovery is above the job, so a bug fails
// the change (its transaction rolls back, the old zone stays) and releases the lock instead of taking the server
// down. The log names the panic value's type and the stack.
func (s *Service) setRecovered(ctx context.Context, zone string, loc *time.Location) (rebuilt bool, err error) {
	defer func() {
		if v := recover(); v != nil {
			s.log.ErrorContext(ctx, "timezone change panicked", "panic", fmt.Sprintf("%T", v),
				"stack", string(debug.Stack()))
			rebuilt, err = false, errPanicked
		}
	}()
	return s.set(ctx, zone, loc)
}

// addJob counts a change in, unless Close has begun: then the Add would race with Close's Wait (a handler can
// outlive the HTTP server's shutdown), and the job could run against a closed database.
func (s *Service) addJob() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("timezone: shutting down: %w", errs.ErrUnavailable)
	}
	s.jobs.Add(1)
	return nil
}

// Wait waits for a running change.
func (s *Service) Wait() { s.jobs.Wait() }

// Close refuses every later change (errs.ErrUnavailable) and waits for a running one; serve calls it on shutdown,
// before it closes the database.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.stop()
	s.jobs.Wait()
}

func (s *Service) setStatus(st Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = st
}
