package lbsync

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Start runs a sync now, in the background: the manual trigger (ADR-0017). Admin only (errs.ErrUnauthorized). In
// this order, each refusal leaving nothing behind: a *errs.ValidationError for a bad request (see validate);
// errs.ErrUnavailable once Close has begun; errs.ErrConflict without a current account; *errs.RateLimitedError
// past the rate limit (ADR-0020); errs.ErrBusy while any job holds the job lock, the rate-limit token given back.
// Then the run is recorded as running and Start returns it, while the job syncs without ctx's cancellation but
// with its values, holding the job lock until it has ended.
func (s *Service) Start(ctx context.Context, req Request) (Run, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Run{}, fmt.Errorf("lbsync: %w", err)
	}
	if err := validate(req); err != nil {
		return Run{}, err
	}
	if err := s.begin(); err != nil {
		return Run{}, err
	}
	started := false
	defer func() {
		if !started {
			s.jobs.Done()
		}
	}()
	acct, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return Run{}, fmt.Errorf("lbsync: no current account: %w", errs.ErrConflict)
	}
	if err != nil {
		return Run{}, err
	}
	if wait := s.starts.Take(); wait > 0 {
		return Run{}, &errs.RateLimitedError{RetryAfter: wait}
	}
	release, err := s.lock.TryAcquire()
	if errors.Is(err, errs.ErrBusy) {
		s.starts.Refund() // nothing ran: the admin starts it again once the other job has ended
	}
	if err != nil {
		return Run{}, fmt.Errorf("lbsync: %w", err)
	}
	defer func() {
		if !started {
			_ = release() // nothing ran under it
		}
	}()
	j, err := s.newJob(ctx, acct, req)
	if err != nil {
		return Run{}, err
	}
	s.launch(ctx, j, release)
	started = true
	s.opts.Logger.InfoContext(ctx, "sync started", "run", j.id, "mode", string(j.mode))
	return Run{
		ID: j.id, AccountID: acct.ID, Mode: j.mode, Status: persistence.SyncRunning,
		StartedAt: time.Unix(j.started.Unix(), 0), Rejected: map[listen.Reason]int64{},
	}, nil
}

// launch runs a recorded job in the background, interruptible by Close, and releases the job lock after it.
func (s *Service) launch(ctx context.Context, j *job, release func() error) {
	jctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.mu.Lock()
	s.running[j.id] = cancel
	if s.closed { // Close found nothing to interrupt while Start recorded the run
		cancel()
	}
	s.mu.Unlock()
	go func() {
		defer s.jobs.Done()
		defer func() {
			s.mu.Lock()
			delete(s.running, j.id)
			s.mu.Unlock()
			cancel()
		}()
		defer func() {
			if err := release(); err != nil {
				s.opts.Logger.WarnContext(jctx, "releasing the job lock failed", "run", j.id, "err", err.Error())
			}
		}()
		s.run(jctx, j)
	}()
}

// begin counts a start in: errs.ErrUnavailable once Close has begun (the Add would race with Close's Wait).
func (s *Service) begin() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("lbsync: shutting down: %w", errs.ErrUnavailable)
	}
	s.jobs.Add(1)
	return nil
}

// Wait waits for the running syncs.
func (s *Service) Wait() { s.jobs.Wait() }

// Close refuses every later sync (errs.ErrUnavailable), interrupts the running one (it fails as interrupted: what
// an incremental sync stored stays, a full or range sync's swap is all or nothing) and waits for it. serve calls it
// when the HTTP shutdown begins, and again before it closes the database: a second call only waits.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	for _, cancel := range s.running {
		cancel()
	}
	s.mu.Unlock()
	s.jobs.Wait()
}

// validate checks a request (field paths and rules, never values): the mode; a range sync's from and to, both
// required, from ≥ 0, to after from and below listen.MaxListenedAt; no from or to for any other mode.
func validate(req Request) error {
	var fields []errs.FieldError
	switch req.Mode {
	case persistence.SyncIncremental, persistence.SyncFull:
		if !req.From.IsZero() {
			fields = append(fields, errs.FieldError{Path: "/from", Rule: "rangeOnly"})
		}
		if !req.To.IsZero() {
			fields = append(fields, errs.FieldError{Path: "/to", Rule: "rangeOnly"})
		}
	case persistence.SyncRange:
		if req.From.IsZero() {
			fields = append(fields, errs.FieldError{Path: "/from", Rule: "required"})
		} else if req.From.Unix() < 0 {
			fields = append(fields, errs.FieldError{Path: "/from", Rule: "minimum"})
		}
		switch {
		case req.To.IsZero():
			fields = append(fields, errs.FieldError{Path: "/to", Rule: "required"})
		case req.To.Unix() > listen.MaxListenedAt:
			fields = append(fields, errs.FieldError{Path: "/to", Rule: "maximum"})
		case !req.From.IsZero() && req.To.Unix() <= req.From.Unix():
			fields = append(fields, errs.FieldError{Path: "/to", Rule: "afterFrom"})
		}
	default:
		fields = append(fields, errs.FieldError{Path: "/mode", Rule: "enum"})
	}
	if len(fields) > 0 {
		return &errs.ValidationError{Fields: fields}
	}
	return nil
}
