package art

import (
	"context"
	"errors"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Locker is the global job lock (joblock.Lock).
type Locker interface {
	TryAcquire() (release func() error, err error)
}

// RecomputeAtStartup computes the covers, under the job lock, when they weren't at the current db_generation: after an
// upgrade from a version without covers, or a job that was killed or cut off before it did. While another job holds the
// lock, it waits delay(n) after the n-th try; that job computes them at its own end, so there may be nothing left by then.
// It returns when the covers are up to date, when computing them failed (logged; the next job or start tries again) or
// when ctx ends.
func (s *Service) RecomputeAtStartup(ctx context.Context, lock Locker, delay func(tries int) time.Duration) {
	for tries := 1; ; tries++ {
		err := s.recomputeLeftovers(ctx, lock)
		switch {
		case err == nil || ctx.Err() != nil:
			return
		case !errors.Is(err, errs.ErrBusy):
			s.log.WarnContext(ctx, "computing the covers at startup failed", "err", err.Error())
			return
		}
		s.log.InfoContext(ctx, "covers left to compute: waiting for another job to end", "tries", tries)
		t := time.NewTimer(delay(tries))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// recomputeLeftovers computes the covers under the job lock if they are out of date and there is an account.
func (s *Service) recomputeLeftovers(ctx context.Context, lock Locker) (err error) {
	if _, stale, err := s.stale(ctx); err != nil || !stale {
		return err
	}
	if _, err := s.store.CurrentAccount(ctx); errors.Is(err, errs.ErrNotFound) {
		return nil // before setup
	}
	release, err := lock.TryAcquire()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return s.Recompute(ctx)
}
