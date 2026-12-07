package timezone

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/access"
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
// (errs.ErrUnauthorized); a name that isn't a zone is a *errs.ValidationError, and errs.ErrBusy is returned while any
// job holds the lock: these come back at once and start nothing. Otherwise Start returns once it holds the job lock;
// the rebuild runs without ctx's cancellation (the request ends first), Status reports it, Wait waits for it, and
// when it commits a waiting startup rules check tries again at once. It works while the server isn't ready.
func (s *Service) Start(ctx context.Context, zone string) error {
	if err := access.RequireAdmin(ctx); err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	loc, err := load(zone)
	if err != nil {
		return err
	}
	value, err := json.Marshal(zone)
	if err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	release, err := s.acquire()
	if err != nil {
		return err
	}
	s.setStatus(Status{State: StateRunning, Zone: zone})
	s.jobs.Add(1)
	go func() {
		defer s.jobs.Done()
		jctx := context.WithoutCancel(ctx)
		err := s.set(jctx, value, loc)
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
	}()
	return nil
}

// Wait waits for a running change; serve calls it on shutdown, after the HTTP server stopped.
func (s *Service) Wait() { s.jobs.Wait() }

func (s *Service) setStatus(st Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = st
}
