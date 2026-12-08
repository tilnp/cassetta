package lbsync

import (
	"context"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// CleanUp prepares the syncs at startup, before the server listens (ADR-0017): the runs a crash left running fail
// as interrupted, and the staging of every run that isn't running is deleted. It does so under the job lock; while
// another process holds the lock, a sync there may own those runs and CleanUp leaves them.
func (s *Service) CleanUp(ctx context.Context) error {
	release, err := s.lock.TryAcquire()
	if errors.Is(err, errs.ErrBusy) {
		s.opts.Logger.WarnContext(ctx, "the job lock is held: interrupted syncs are left for the next start")
		return nil
	}
	if err != nil {
		return fmt.Errorf("lbsync: %w", err)
	}
	defer func() { _ = release() }()
	failed, err := s.store.FailInterruptedSyncs(ctx, ClassInterrupted, s.opts.Now())
	if err != nil {
		return fmt.Errorf("lbsync: %w", err)
	}
	cleared, err := s.store.ClearStaleStaging(ctx)
	if err != nil {
		return fmt.Errorf("lbsync: %w", err)
	}
	if failed > 0 || cleared > 0 {
		s.opts.Logger.InfoContext(ctx, "interrupted syncs cleaned up", "runs", failed, "staged", cleared)
	}
	return nil
}
