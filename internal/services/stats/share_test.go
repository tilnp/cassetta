package stats_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// held is a store whose totals wait until they are let go, or until their context ends.
type held struct {
	stats.Store
	reads, ended atomic.Int64 // begun, and ended by their context
	free         chan struct{}
	fail         func() error // nil: the store's totals
}

func (h *held) Totals(ctx context.Context, r persistence.StatsRange) (persistence.Totals, error) {
	h.reads.Add(1)
	select {
	case <-h.free:
	case <-ctx.Done():
		h.ended.Add(1)
		return persistence.Totals{}, errors.New("interrupted (9)")
	}
	if h.fail != nil {
		return persistence.Totals{}, h.fail()
	}
	return h.Store.Totals(ctx, r)
}

// inBubble runs test in a synctest bubble with a service over a held store of one listen.
func inBubble(t *testing.T, test func(t *testing.T, f *fixture, h *held, svc *stats.Service)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.add(f.play("2025-06-15 10:00", "Alpha", "Song", ""))
		h := &held{Store: f.store, free: make(chan struct{})}
		test(t, f, h, stats.NewService(h, period.NewService(f.store, period.Options{}), stats.Options{Now: func() time.Time { return f.now }}))
	})
}

type totals struct {
	stats.Totals
	err error
}

// ask asks for the totals n times at once and returns once every request waits.
func ask(ctx context.Context, svc *stats.Service, q stats.Query, n int) <-chan totals {
	answers := make(chan totals, n)
	for range n {
		go func() { got, err := svc.Totals(ctx, q); answers <- totals{got, err} }()
	}
	synctest.Wait()
	return answers
}

func wantOnePlay(t *testing.T, answers <-chan totals, n int) {
	t.Helper()
	for range n {
		if got := <-answers; got.err != nil || got.Plays != 1 {
			t.Errorf("got %d plays, %v; want 1", got.Plays, got.err)
		}
	}
}

// Requests for one statistic at the same time read it once, whoever asks (ADR-0013).
func TestEqualReadsAreShared(t *testing.T) {
	last24 := stats.Query{Timeframe: timeframe.Last24Hours}
	for name, c := range map[string]struct {
		q     stats.Query
		again int64 // the reads after a further request
	}{
		"kept":                        {allTime, 1},
		"the last 24 hours, not kept": {last24, 2},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, _ *fixture, h *held, svc *stats.Service) {
				answers := ask(admin(t), svc, c.q, 20)
				if n := h.reads.Load(); n != 1 {
					t.Errorf("20 equal requests: %d reads, want 1", n)
				}
				close(h.free)
				wantOnePlay(t, answers, 20)
				wantOnePlay(t, ask(admin(t), svc, c.q, 1), 1)
				if n := h.reads.Load(); n != c.again {
					t.Errorf("%d reads after a further request, want %d", n, c.again)
				}
			})
		})
	}
}

// A request that comes after a write isn't answered with a read that began before it.
func TestAReadFromBeforeAWriteIsNotShared(t *testing.T) {
	inBubble(t, func(t *testing.T, f *fixture, h *held, svc *stats.Service) {
		before := ask(admin(t), svc, allTime, 1)
		f.exec("UPDATE settings SET value = CAST(value AS INTEGER) + 1 WHERE key = 'db_generation'")
		after := ask(admin(t), svc, allTime, 1)
		if n := h.reads.Load(); n != 2 {
			t.Errorf("%d reads, want one from before the write and one from after it", n)
		}
		close(h.free)
		wantOnePlay(t, before, 1)
		wantOnePlay(t, after, 1)
	})
}

// A caller who leaves gets its answer at once and doesn't end the read for the others; the last one who leaves does, and
// the next request reads again.
func TestASharedReadEndsWithItsLastCaller(t *testing.T) {
	inBubble(t, func(t *testing.T, _ *fixture, h *held, svc *stats.Service) {
		first, leaveFirst := context.WithCancel(admin(t))
		defer leaveFirst()
		second, leaveSecond := context.WithCancel(admin(t))
		defer leaveSecond()
		one, two, three := ask(first, svc, allTime, 1), ask(second, svc, allTime, 1), ask(admin(t), svc, allTime, 1)

		leaveFirst() // it began the read
		if got := <-one; !errors.Is(got.err, context.Canceled) {
			t.Errorf("the caller who left got %v", got.err)
		}
		synctest.Wait()
		if h.reads.Load() != 1 || h.ended.Load() != 0 {
			t.Errorf("%d reads, %d ended, though two callers still wait", h.reads.Load(), h.ended.Load())
		}
		h.free <- struct{}{}
		wantOnePlay(t, two, 1)
		wantOnePlay(t, three, 1)

		other := q("year", "2025")
		four, five := ask(first, svc, other, 1), ask(second, svc, other, 1) // the first has left already
		if got := <-four; !errors.Is(got.err, context.Canceled) {
			t.Errorf("a caller who was gone got %v", got.err)
		}
		leaveSecond()
		if got := <-five; !errors.Is(got.err, context.Canceled) {
			t.Errorf("the last caller got %v", got.err)
		}
		synctest.Wait()
		if h.ended.Load() != 1 {
			t.Errorf("%d reads ended with their last caller, want 1", h.ended.Load())
		}
		again := ask(admin(t), svc, other, 1)
		close(h.free)
		wantOnePlay(t, again, 1)
	})
}

// An error or a panic of the read reaches every caller, isn't kept, and doesn't end the server.
func TestAFailedSharedReadReachesEveryCaller(t *testing.T) {
	for name, fail := range map[string]func() error{
		"error": func() error { return errors.New("disk I/O error") },
		"panic": func() error { panic("disk I/O error") },
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, _ *fixture, h *held, svc *stats.Service) {
				h.fail = fail
				answers := ask(admin(t), svc, allTime, 5)
				if n := h.reads.Load(); n != 1 {
					t.Fatalf("%d reads, want 1", n)
				}
				close(h.free)
				for range 5 {
					if got := <-answers; got.err == nil || !strings.Contains(got.err.Error(), "disk I/O error") {
						t.Errorf("got %v, want the read's failure", got.err)
					}
				}
				h.fail = nil
				wantOnePlay(t, ask(admin(t), svc, allTime, 1), 1)
			})
		})
	}
}

// lingering is a store whose totals go on for a second after their context has ended, as a query does until SQLite sees it.
type lingering struct {
	stats.Store
	running atomic.Int64
}

func (l *lingering) Totals(ctx context.Context, _ persistence.StatsRange) (persistence.Totals, error) {
	l.running.Add(1)
	defer l.running.Add(-1)
	<-ctx.Done()
	time.Sleep(time.Second)
	return persistence.Totals{}, ctx.Err()
}

// Close waits for the reads that run on after their last caller has left, so the database can be closed after it; a later
// request is refused.
func TestCloseWaitsForTheReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		l := &lingering{Store: f.store}
		svc := stats.NewService(l, period.NewService(f.store, period.Options{}), stats.Options{})
		ctx, cancel := context.WithCancel(t.Context())
		warmed := make(chan error, 1)
		go func() { warmed <- svc.WarmTotals(ctx) }()
		synctest.Wait()
		cancel()
		if err := <-warmed; !errors.Is(err, context.Canceled) || l.running.Load() != 1 {
			t.Fatalf("WarmTotals = %v with %d reads running, want it to leave its read", err, l.running.Load())
		}
		svc.Close()
		if n := l.running.Load(); n != 0 {
			t.Errorf("%d reads run after Close", n)
		}
		if _, err := svc.Totals(admin(t), allTime); !errors.Is(err, errs.ErrUnavailable) {
			t.Errorf("a request after Close got %v, want ErrUnavailable", err)
		}
	})
}
