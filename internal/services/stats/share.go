package stats

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// sharedReads are the reads of statistics that run now: a request for one that runs already waits for it instead of
// reading the same once more (ADR-0013). The zero value is ready to use.
type sharedReads struct {
	mu      sync.Mutex
	calls   map[readKey]*sharedRead
	closed  bool
	running sync.WaitGroup // also the reads without a caller, which calls no longer holds; added to under mu, unless closed
}

// close refuses new reads and waits for the running ones.
func (s *sharedReads) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.running.Wait()
}

// readKey names a read: a request that saw a newer generation needs a read that began after that.
type readKey struct {
	gen int64
	cacheKey
}

type sharedRead struct {
	callers int                // that wait for it; guarded by sharedReads.mu
	cancel  context.CancelFunc // ends it
	done    chan struct{}      // closed once value and err are set
	value   any
	err     error
}

var (
	errReadPanicked = errors.New("stats: a read panicked")
	errClosed       = fmt.Errorf("stats: closed: %w", errs.ErrUnavailable)
)

// do returns the result of read for k, of a call that runs already if there is one. The read runs under a context of its
// own, so a caller whose ctx ends leaves at once (with ctx's error) and the others still get the result; when the last one
// has left, the read is ended. An error reaches every caller, and so does a panic, as an error.
func (s *sharedReads) do(ctx context.Context, k readKey, read func(context.Context) (any, error)) (any, error) {
	s.mu.Lock()
	r, ok := s.calls[k]
	if !ok && s.closed {
		s.mu.Unlock()
		return nil, errClosed
	}
	if !ok {
		rctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		r = &sharedRead{cancel: cancel, done: make(chan struct{})}
		if s.calls == nil {
			s.calls = map[readKey]*sharedRead{}
		}
		s.calls[k] = r
		s.running.Go(func() { s.run(rctx, k, r, read) })
	}
	r.callers++
	s.mu.Unlock()

	select {
	case <-r.done:
		return r.value, r.err
	case <-ctx.Done():
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.callers--; r.callers == 0 {
		s.remove(k, r) // the next request reads anew
		r.cancel()
	}
	return nil, ctx.Err()
}

// run reads for r's callers. The read is in the cache, if it is kept there, before r is no longer found.
func (s *sharedReads) run(ctx context.Context, k readKey, r *sharedRead, read func(context.Context) (any, error)) {
	defer func() {
		if v := recover(); v != nil { // in a goroutine of its own it would end the server
			r.value, r.err = nil, fmt.Errorf("%w: %v\n%s", errReadPanicked, v, debug.Stack())
		}
		s.mu.Lock()
		s.remove(k, r)
		s.mu.Unlock()
		close(r.done)
		r.cancel()
	}()
	r.value, r.err = read(ctx)
}

// remove takes r out of the running reads, unless another one has taken its place. Callers hold mu.
func (s *sharedReads) remove(k readKey, r *sharedRead) {
	if s.calls[k] == r {
		delete(s.calls, k)
	}
}
