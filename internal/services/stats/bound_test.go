package stats_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// ends are the ways a statistic that isn't answered yet ends, and how long after that it does (ADR-0013).
var ends = []struct {
	name string
	end  func(hangUp, stop context.CancelFunc)
	want error
	took time.Duration
}{
	{"the limit", func(_, _ context.CancelFunc) {}, errs.ErrUnavailable, stats.AnswerLimit},
	{"a shutdown", func(_, stop context.CancelFunc) { stop() }, errs.ErrUnavailable, 0},
	{"the client hangs up", func(hangUp, _ context.CancelFunc) { hangUp() }, context.Canceled, 0},
}

// endedRead runs read, which must block, on a service over store, ends it as end i says and checks how and when it ended.
// It needs a synctest bubble.
func (f *fixture) endedRead(t *testing.T, i int, store stats.Store, read func(*stats.Service, context.Context, stats.Query) error) {
	t.Helper()
	c := ends[i]
	stopping, stop := context.WithCancel(t.Context())
	defer stop()
	ctx, hangUp := context.WithCancel(admin(t))
	defer hangUp()
	svc := stats.NewService(store, period.NewService(f.store, period.Options{}), stats.Options{Stopping: stopping})
	errc := make(chan error, 1)
	go func() { errc <- read(svc, ctx, allTime) }()
	synctest.Wait()
	select {
	case err := <-errc:
		t.Fatalf("the read returned %v without waiting", err)
	default:
	}
	start := time.Now()
	c.end(hangUp, stop)
	err := <-errc
	if took := time.Since(start); took != c.took {
		t.Errorf("the read ended after %v, want %v", took, c.took)
	}
	if !errors.Is(err, c.want) || errors.Is(err, context.Canceled) != errors.Is(c.want, context.Canceled) {
		t.Errorf("got %v, want %v", err, c.want)
	}
}

// A statistic that waits for one of the database's read connections ends with the server, with its time to answer and with
// its client.
func TestAStatisticWaitingForAConnectionEnds(t *testing.T) {
	for name, read := range operations {
		for i, c := range ends {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					f := newFixture(t)
					for range f.db.Read.Stats().MaxOpenConnections {
						conn, err := f.db.Read.Conn(t.Context())
						if err != nil {
							t.Fatal(err)
						}
						defer func() { _ = conn.Close() }()
					}
					f.endedRead(t, i, f.store, read)
				})
			})
		}
	}
}

// interrupted is a store whose totals run until their context ends, and then fail as SQLite does, not with the context's
// error.
type interrupted struct{ stats.Store }

func (interrupted) Totals(ctx context.Context, _ persistence.StatsRange) (persistence.Totals, error) {
	<-ctx.Done()
	return persistence.Totals{}, errors.New("interrupted (9)")
}

// A statistic whose query runs ends the same ways.
func TestAStatisticThatRunsEnds(t *testing.T) {
	for i, c := range ends {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFixture(t)
				f.endedRead(t, i, interrupted{f.store}, operations["Totals"])
			})
		})
	}
}

// The 503 of a statistic that took too long can still be sent.
func TestTheAnswerLimitFitsTheWriteTimeout(t *testing.T) {
	if stats.AnswerLimit+5*time.Second > api.WriteTimeout {
		t.Fatalf("a statistic may take %v of the server's %v to answer", stats.AnswerLimit, api.WriteTimeout)
	}
}
