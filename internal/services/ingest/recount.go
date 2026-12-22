package ingest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// recountPage is how many queued values one transaction of a recount takes at most, and recountHold how long it goes on
// taking them: there is one writer, so anything else that writes (a sign-in) waits for it.
const (
	recountPage = 100
	recountHold = 200 * time.Millisecond
)

// Recount recounts the display names and compilation flags the stored batches queued (stale_entities) and takes them
// off the queue, in short transactions: a canceled one keeps what it did and leaves the rest for the next. db_generation
// moves only when a value changed (ADR-0013). A value that can't be recounted stays queued and holds up no other; the
// first such error is returned. A panic is returned as an error: a job calls it above no handler's recovery. The caller
// holds the job lock.
func (s *Service) Recount(ctx context.Context) (err error) {
	defer func() {
		if v := recover(); v != nil { // logged without its value, which may quote a listen (ADR-0020)
			s.log.ErrorContext(ctx, "the recount panicked", "panic", fmt.Sprintf("%T", v), "stack", string(debug.Stack()))
			err = errPanicked
		}
	}()
	var (
		after, before    persistence.Stale // before: the value a transaction failed at, until the recount is past it
		counted, changed int
		failed           error
	)
	for {
		p, err := s.recountSome(ctx, after, before)
		if f := (*failedValue)(nil); errors.As(err, &f) && ctx.Err() == nil {
			failed, before = cmp.Or(failed, f.err), f.value
			continue // the values before it once more, then on after it
		}
		if err != nil {
			return errors.Join(err, failed)
		}
		counted, changed = counted+p.counted, changed+p.changed
		if p.last == after {
			break
		}
		if after = p.last; after == before {
			before = persistence.Stale{}
		}
	}
	if counted > 0 {
		s.log.InfoContext(ctx, "names recounted", "values", counted, "changed", changed)
	}
	return failed
}

// errPanicked is a recount that panicked: a bug.
var errPanicked = errors.New("ingest: the recount panicked")

// recounted is what one transaction of a recount did.
type recounted struct {
	last             persistence.Stale // the last value done with; the one it started after when there was none
	counted, changed int
}

// failedValue is a value that couldn't be recounted.
type failedValue struct {
	value persistence.Stale
	err   error
}

func (f *failedValue) Error() string { return f.err.Error() }
func (f *failedValue) Unwrap() error { return f.err }

// recountSome recounts the next values after after in one transaction. A value that fails (*failedValue) ends it and
// rolls it back: SQLite may have done so itself (a full disk), and what came after would then be stored piecemeal. The
// caller calls it again with that value as before: it then stops there, done with it, so each value is recounted at
// most twice for one that fails.
func (s *Service) recountSome(ctx context.Context, after, before persistence.Stale) (recounted, error) {
	var p recounted
	err := s.store.Write(ctx, func(tx persistence.Tx) error {
		p = recounted{last: after}
		values, err := tx.NextStale(ctx, after, recountPage)
		if err != nil || len(values) == 0 {
			return err
		}
		cfg, err := loadConfig(ctx, tx)
		if err != nil {
			return err
		}
		start := s.now()
		for _, v := range values {
			p.last = v
			if v == before {
				break
			}
			changed, err := recount(ctx, tx, cfg.rules, v)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return &failedValue{value: v, err: err}
			}
			if err := tx.DropStale(ctx, v); err != nil {
				return err
			}
			p.counted++
			if changed {
				p.changed++
			}
			if s.now().Sub(start) >= recountHold {
				break
			}
		}
		if p.changed > 0 {
			tx.StatsChanged()
		}
		return nil
	})
	if err != nil {
		return recounted{}, err
	}
	return p, nil
}

// recount recounts one queued value and reports whether it changed.
func recount(ctx context.Context, tx persistence.Tx, rules credits.Rules, v persistence.Stale) (bool, error) {
	switch v.What {
	case persistence.StaleArtistName:
		return recountName(ctx, tx, rules, persistence.KindArtist, v.ID)
	case persistence.StaleTrackTitle:
		return recountName(ctx, tx, rules, persistence.KindTrack, v.ID)
	case persistence.StaleRelease:
		return recountName(ctx, tx, rules, persistence.KindRelease, v.ID)
	case persistence.StaleCompilation:
		return recountCompilation(ctx, tx, rules, v.ID)
	}
	return false, fmt.Errorf("ingest: unknown stale value %q", v.What) // the table's CHECK lists them all
}

// Locker is the global job lock (joblock.Lock).
type Locker interface {
	TryAcquire() (release func() error, err error)
}

// RecountAtStartup recounts what a job that was killed or cut off by a shutdown left in the queue, if anything, under
// the job lock. While another job holds it, it waits delay(n) after the n-th try; that job recounts at its own end, so
// there may be nothing left by then. It returns when the queue is empty, when a recount failed (logged; the next job or
// start tries again) or when ctx ends.
func (s *Service) RecountAtStartup(ctx context.Context, lock Locker, delay func(tries int) time.Duration) {
	for tries := 1; ; tries++ {
		err := s.recountLeftovers(ctx, lock)
		switch {
		case err == nil || ctx.Err() != nil:
			return
		case !errors.Is(err, errs.ErrBusy):
			s.log.WarnContext(ctx, "recounting names at startup failed", "err", err.Error())
			return
		}
		s.log.InfoContext(ctx, "names left to recount: waiting for another job to end", "tries", tries)
		t := time.NewTimer(delay(tries))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// recountLeftovers recounts under the job lock if anything is queued.
func (s *Service) recountLeftovers(ctx context.Context, lock Locker) (err error) {
	var queued []persistence.Stale
	if err := s.store.Write(ctx, func(tx persistence.Tx) error {
		var err error
		queued, err = tx.NextStale(ctx, persistence.Stale{}, 1)
		return err
	}); err != nil || len(queued) == 0 {
		return err
	}
	release, err := lock.TryAcquire()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return s.Recount(ctx)
}
