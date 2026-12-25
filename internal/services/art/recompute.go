package art

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"strconv"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// batchSize is how many changed covers one transaction stores at most: there is one writer, so anything else that writes
// (a sign-in) waits for it.
const batchSize = 1000

// errPanicked is a computation that panicked: a bug.
var errPanicked = errors.New("art: computing the covers panicked")

// Recompute computes which cover belongs to every album, track and artist from the current account's listens (ADR-0022)
// and stores what changed, in short transactions. It does nothing when the covers were computed at the current
// db_generation. One that was canceled or failed keeps what it stored and leaves covers_generation behind, so the next
// one computes them again. The caller holds the job lock, so no listen changes meanwhile. A panic is returned as an
// error: a job calls it above no handler's recovery.
func (s *Service) Recompute(ctx context.Context) (err error) {
	defer func() {
		if v := recover(); v != nil { // logged without its value, which may quote a listen (ADR-0020)
			s.log.ErrorContext(ctx, "computing the covers panicked", "panic", fmt.Sprintf("%T", v), "stack", string(debug.Stack()))
			err = errPanicked
		}
	}()
	generation, stale, err := s.stale(ctx)
	if err != nil || !stale {
		return err
	}
	account, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) { // before setup
		return nil
	}
	if err != nil {
		return err
	}
	start, changed := time.Now(), 0
	// Albums first: tracks and artists choose among the albums that have a cover.
	for _, kind := range []persistence.Kind{persistence.KindRelease, persistence.KindTrack, persistence.KindArtist} {
		n, batches, err := s.recomputeKind(ctx, kind, account.ID)
		if err != nil {
			return fmt.Errorf("art: covers of kind %s: %w", kind, err)
		}
		changed, generation = changed+n, generation+batches // each batch bumps it once
	}
	done, err := s.markComputed(ctx, generation)
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "covers computed", "changed", changed, "complete", done, "ms", time.Since(start).Milliseconds())
	return nil
}

// stale reads db_generation and whether the covers were computed at another one.
func (s *Service) stale(ctx context.Context) (generation int64, stale bool, err error) {
	generation, err = s.store.DBGeneration(ctx)
	if err != nil {
		return 0, false, err
	}
	v, err := s.store.Setting(ctx, persistence.SettingCoversGeneration)
	if errors.Is(err, errs.ErrNotFound) {
		return generation, true, nil
	}
	return generation, string(v) != strconv.FormatInt(generation, 10), err
}

// markComputed stores that the covers were computed at generation, unless something else moved db_generation meanwhile:
// it reports whether it did.
func (s *Service) markComputed(ctx context.Context, generation int64) (done bool, err error) {
	want := strconv.FormatInt(generation, 10)
	err = s.store.Write(ctx, func(tx persistence.Tx) error {
		now, err := tx.Setting(ctx, persistence.SettingDBGeneration)
		if errors.Is(err, errs.ErrNotFound) {
			now, err = json.RawMessage("0"), nil
		}
		if done = string(now) == want; err != nil || !done {
			return err
		}
		return tx.SetSetting(ctx, persistence.SettingCoversGeneration, now)
	})
	return done && err == nil, err
}

// recomputeKind chooses the cover of every entity of a kind and stores those that changed.
func (s *Service) recomputeKind(ctx context.Context, kind persistence.Kind, account int64) (changed int, batches int64, err error) {
	var pending []persistence.CoverChange
	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		if err := s.store.ReplaceCovers(ctx, kind, pending); err != nil {
			return err
		}
		changed, batches, pending = changed+len(pending), batches+1, pending[:0]
		return nil
	}
	e := entity{kind: kind}
	add := func() error {
		if c, ok := e.change(); ok {
			pending = append(pending, c)
		}
		if len(pending) >= s.batch {
			return flush()
		}
		return nil
	}
	err = s.store.EachCover(ctx, kind, account, func(r persistence.CoverRow) error {
		if r.EntityID != e.id {
			if err := add(); err != nil {
				return err
			}
			e = entity{kind: kind, id: r.EntityID}
		}
		e.take(r)
		return nil
	})
	if err == nil {
		err = errors.Join(add(), flush())
	}
	return changed, batches, err
}

// entity gathers one entity's rows, keeping only its cover now and the best candidate so far.
type entity struct {
	kind    persistence.Kind
	id      int64 // 0: none yet
	current *persistence.CoverCandidate
	best    *persistence.CoverCandidate
}

func (e *entity) take(r persistence.CoverRow) {
	if r.Current {
		e.current = &r.CoverCandidate
		return
	}
	from := []persistence.CoverCandidate{r.CoverCandidate}
	if e.best != nil {
		from = append(from, *e.best)
	}
	if best, ok := choose(slices.Values(from)); ok {
		e.best = &best
	}
}

// change is what to store for the entity, if anything.
func (e *entity) change() (persistence.CoverChange, bool) {
	switch now, best := e.current, e.best; {
	case e.id == 0, now == nil && best == nil:
		return persistence.CoverChange{}, false
	case best == nil:
		return persistence.CoverChange{EntityID: e.id}, true
	case e.kind == persistence.KindRelease:
		return persistence.CoverChange{EntityID: e.id, MBID: best.MBID}, now == nil || now.MBID != best.MBID
	default:
		return persistence.CoverChange{EntityID: e.id, ReleaseID: best.ReleaseID}, now == nil || now.ReleaseID != best.ReleaseID
	}
}
