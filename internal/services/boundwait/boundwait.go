// Package boundwait bounds how long a request waits for something the server has too few of, such as a slot for a
// password verification or the database's one writer (ADR-0015): up to a limit, and no longer than the server runs.
package boundwait

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// WriterLimit is how long a request waits for the database's writer (ADR-0015). An import batch can hold it for 13 to 17 s
// (measured), so a shorter limit would fail requests during a normal import; a longer one would run into the server's
// 60 s to answer, after which the answer is lost anyway.
const WriterLimit = 30 * time.Second

// stopGrace is how long a write that begins only after the server was told to stop may take: a free writer needs
// milliseconds, and the server has 8 s to stop.
const stopGrace = time.Second

// Why Do ended a wait. Both are errs.ErrUnavailable, the generic 503.
var (
	ErrLimit    = fmt.Errorf("the wait took too long: %w", errs.ErrUnavailable)
	ErrStopping = fmt.Errorf("the server is stopping: %w", errs.ErrUnavailable)
)

// Do runs fn, which waits for something, under a context that ends after limit or once stopping is done (the server was
// told to stop; nil: never). When its context ends, fn must stop waiting and return the context's error; work that must not
// be cut off belongs after Do, or on a context of its own.
//
// It returns nil when fn does: what was done counts, even if the wait ended at the same moment. A wait that was
// ended is ErrLimit or ErrStopping, or ctx's error when ctx itself has ended (the client hung up). Any other error of fn
// is returned as it is, also after the end: a write that has the writer goes on and can fail for its own reason.
func Do(ctx, stopping context.Context, limit time.Duration, fn func(context.Context) error) error {
	wctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer time.AfterFunc(limit, func() { cancel(ErrLimit) }).Stop()
	if stopping != nil {
		defer context.AfterFunc(stopping, func() { cancel(ErrStopping) })()
	}
	err := fn(wctx)
	if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return err // nil too
	}
	if cause := context.Cause(wctx); errors.Is(cause, ErrLimit) || errors.Is(cause, ErrStopping) {
		return fmt.Errorf("%w (%v)", cause, err) //nolint:errorlint // err is a cancellation, which must not read as the client's
	}
	return err
}

// Write is Do for a write that waits for the database's writer. A request that waits when the server is told to stop is
// refused at once; one that comes to its write only later, such as a login whose password was still being verified, gets
// it done if the writer is free (ADR-0015).
func Write(ctx, stopping context.Context, limit time.Duration, fn func(context.Context) error) error {
	if stopping != nil && stopping.Err() != nil {
		return Do(ctx, nil, min(limit, stopGrace), fn)
	}
	return Do(ctx, stopping, limit, fn)
}
