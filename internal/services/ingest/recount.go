package ingest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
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
		after            persistence.Stale
		counted, changed int
		failed           error
	)
	for {
		p, err := s.recountSome(ctx, after)
		if err != nil {
			return err
		}
		counted, changed, failed = counted+p.counted, changed+p.changed, cmp.Or(failed, p.failed)
		if p.last == after {
			break
		}
		after = p.last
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
	last             persistence.Stale // the last value taken; the one it started after when there was none
	counted, changed int
	failed           error // the first value that couldn't be recounted
}

// recountSome recounts the next values after after in one transaction.
func (s *Service) recountSome(ctx context.Context, after persistence.Stale) (recounted, error) {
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
			changed, err := recount(ctx, tx, cfg.rules, v)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				p.failed = cmp.Or(p.failed, err)
				continue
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
