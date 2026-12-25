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
// errs.ErrUnavailable once Close has begun; errs.ErrSetupRequired without a current account; *errs.RateLimitedError
// past the rate limit (ADR-0020); errs.ErrBusy while any job holds the job lock, the rate-limit token given back.
// The account synced is the one read under the lock. Then the run is recorded as running and Start returns it, while the
// job syncs without ctx's cancellation but with its values, holding the job lock until it has ended.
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
	if _, err := s.currentAccount(ctx); err != nil {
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
	acct, err := s.currentAccount(ctx) // again: a restore that just ended may have replaced it (ADR-0019)
	if err != nil {
		return Run{}, err
	}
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

// launch runs a recorded job in the background without ctx's cancellation (see runTracked).
func (s *Service) launch(ctx context.Context, j *job, release func() error) {
	go func() {
		defer s.jobs.Done()
		s.runTracked(context.WithoutCancel(ctx), j, release)
	}()
}

// RunScheduled runs a scheduled sync, incremental (ADR-0017), and returns once it has ended: nothing before setup
// (no current account); errs.ErrUnavailable once Close has begun; while any job holds the job lock, a skipped run is
// recorded instead. The scheduler calls it: no rate limit.
func (s *Service) RunScheduled(ctx context.Context) error {
	if err := s.begin(); err != nil {
		return err
	}
	defer s.jobs.Done()
	acct, err := s.currentAccount(ctx)
	if errors.Is(err, errs.ErrSetupRequired) {
		return nil
	}
	if err != nil {
		return err
	}
	release, err := s.lock.TryAcquire()
	if errors.Is(err, errs.ErrBusy) {
		id, err := s.store.CreateSyncRun(ctx, acct.ID, persistence.SyncIncremental, persistence.SyncSkipped, s.opts.Now())
		if err != nil {
			return err
		}
		s.opts.Logger.InfoContext(ctx, "scheduled sync skipped: another job runs", "run", id)
		return nil
	}
	if err != nil {
		return fmt.Errorf("lbsync: %w", err)
	}
	var j *job
	if acct, err = s.currentAccount(ctx); err == nil { // again, as in Start
		j, err = s.newJob(ctx, acct, Request{Mode: persistence.SyncIncremental})
	}
	if err != nil {
		_ = release() // nothing ran under it
		return err
	}
	s.runTracked(ctx, j, release)
	return nil
}

// currentAccount is the account to sync; without one (before setup), errs.ErrSetupRequired.
func (s *Service) currentAccount(ctx context.Context) (persistence.Account, error) {
	acct, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return persistence.Account{}, fmt.Errorf("lbsync: %w", errs.ErrSetupRequired)
	}
	return acct, err
}

// runTracked runs a recorded job, interruptible by Close, releases the job lock after it, then warms the totals if
// it changed listens.
func (s *Service) runTracked(ctx context.Context, j *job, release func() error) {
	jctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.running[j.id] = cancel
	if s.closed { // Close found nothing to interrupt while the run was recorded
		cancel()
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.running, j.id)
		s.mu.Unlock()
		cancel()
	}()
	changed := false
	defer func() { // after the release below
		if changed {
			s.warm(jctx, j.id)
		}
	}()
	defer func() {
		if err := release(); err != nil {
			s.opts.Logger.WarnContext(jctx, "releasing the job lock failed", "run", j.id, "err", err.Error())
		}
	}()
	changed = s.run(jctx, j)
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
// an incremental sync stored stays, a full or range sync's swap is all or nothing; one already in its follow-up work
// keeps its outcome, see run) and waits for it. serve calls it when the HTTP shutdown begins, and again before it closes
// the database: a second call only waits.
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
		if req.From != nil {
			fields = append(fields, errs.FieldError{Path: "/from", Rule: "rangeOnly"})
		}
		if req.To != nil {
			fields = append(fields, errs.FieldError{Path: "/to", Rule: "rangeOnly"})
		}
	case persistence.SyncRange:
		if req.From == nil {
			fields = append(fields, errs.FieldError{Path: "/from", Rule: "required"})
		} else if req.From.Unix() < 0 {
			fields = append(fields, errs.FieldError{Path: "/from", Rule: "minimum"})
		}
		switch {
		case req.To == nil:
			fields = append(fields, errs.FieldError{Path: "/to", Rule: "required"})
		case req.To.Unix() > listen.MaxListenedAt:
			fields = append(fields, errs.FieldError{Path: "/to", Rule: "maximum"})
		case req.From != nil && req.To.Unix() <= req.From.Unix():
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
