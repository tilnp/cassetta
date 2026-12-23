package boundwait_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

var errOther = errors.New("the wait itself failed")

// wait blocks until its context ends, as a statement that waits for the database's writer does.
func wait(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }

func canceled(parent context.Context) context.Context {
	ctx, cancel := context.WithCancel(parent)
	cancel()
	return ctx
}

func TestDo(t *testing.T) {
	live := t.Context()
	for _, c := range []struct {
		name          string
		ctx, stopping context.Context
		limit         time.Duration
		fn            func(context.Context) error
		want          error // nil: no error
		unavailable   bool
	}{
		{"done in time", live, live, time.Hour, func(context.Context) error { return nil }, nil, false},
		{"no stopping context", live, nil, time.Hour, func(context.Context) error { return nil }, nil, false},
		{"the limit", live, live, 20 * time.Millisecond, wait, boundwait.ErrLimit, true},
		{"the limit without a stopping context", live, nil, 20 * time.Millisecond, wait, boundwait.ErrLimit, true},
		{"stopping", live, canceled(live), time.Hour, wait, boundwait.ErrStopping, true},
		{"the client hangs up", canceled(live), live, time.Hour, wait, context.Canceled, false},
		{"the client hangs up while stopping", canceled(live), canceled(live), time.Hour, wait, context.Canceled, false},
		{"another error", live, live, time.Hour, func(context.Context) error { return errOther }, errOther, false},
		// What was done is done, even if the wait's end came at the same moment.
		{
			"done as the limit passes", live, live, time.Millisecond,
			func(ctx context.Context) error { <-ctx.Done(); return nil }, nil, false,
		},
		{
			"done as the server stops", live, canceled(live), time.Hour,
			func(ctx context.Context) error { <-ctx.Done(); return nil }, nil, false,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			err := boundwait.Do(c.ctx, c.stopping, c.limit, c.fn)
			if !errors.Is(err, c.want) || (c.want == nil) != (err == nil) {
				t.Fatalf("Do = %v, want %v", err, c.want)
			}
			if errors.Is(err, errs.ErrUnavailable) != c.unavailable {
				t.Fatalf("Do = %v: ErrUnavailable is %v, want %v", err, !c.unavailable, c.unavailable)
			}
			if c.unavailable && errors.Is(err, context.Canceled) {
				t.Fatalf("Do = %v: it must not look like a client's hang-up", err)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Fatalf("Do took %v", d)
			}
		})
	}
}

// A stop that comes while fn waits ends the wait at once.
func TestDoEndsWhenTheServerStops(t *testing.T) {
	stopping, stop := context.WithCancel(t.Context())
	waiting := make(chan struct{})
	errc := make(chan error, 1)
	go func() {
		errc <- boundwait.Do(t.Context(), stopping, time.Hour, func(ctx context.Context) error {
			close(waiting)
			return wait(ctx)
		})
	}()
	<-waiting
	stop()
	select {
	case err := <-errc:
		if !errors.Is(err, boundwait.ErrStopping) {
			t.Fatalf("Do = %v, want ErrStopping", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Do still waits 5 s after the stop")
	}
}
