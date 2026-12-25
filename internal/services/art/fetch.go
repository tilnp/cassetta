package art

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
)

// Limits of fetching (ADR-0022).
const (
	waitLimit  = 10 * time.Second       // a request's wait for a cover
	maxWaiting = 32                     // requests that wait, and fetches that haven't ended
	maxRunning = 4                      // fetches at once
	startEvery = 500 * time.Millisecond // 2 fetches start per second
	fetchLimit = 30 * time.Second       // one fetch, its redirects included
)

// errNoneNow means there is no cover to show now, whatever the reason: the archive has none, is slow or down, or too many
// requests wait already.
var errNoneNow = errors.New("art: no cover now")

// Archive is where covers come from (caaclient.Client). Its errors wrap caaclient's classes and quote nothing.
type Archive interface {
	Front(ctx context.Context, release string, size caaclient.Size) ([]byte, error)
}

// fetcher gets covers from the archive when they are first shown and stores them. A fetch belongs to no request: it goes on
// when the one that started it leaves, so the next one finds the cover.
type fetcher struct {
	archive Archive
	files   *files
	log     *slog.Logger
	now     func() time.Time
	slots   chan struct{} // one per running fetch

	ctx    context.Context // ends every fetch
	cancel context.CancelFunc
	wg     sync.WaitGroup // the fetches

	mu      sync.Mutex
	calls   map[string]*call // by coverName
	waiting int              // requests
	next    time.Time        // when the next fetch may start
}

// call is a fetch and what came of it, readable once done is closed.
type call struct {
	done chan struct{}
	data []byte
	err  error
}

func newFetcher(archive Archive, files *files, log *slog.Logger, now func() time.Time) *fetcher {
	ctx, cancel := context.WithCancel(context.Background())
	return &fetcher{
		archive: archive, files: files, log: log, now: now, slots: make(chan struct{}, maxRunning),
		ctx: ctx, cancel: cancel, calls: map[string]*call{},
	}
}

// close ends the running fetches and waits for them.
func (f *fetcher) close() {
	f.cancel()
	f.wg.Wait()
}

// get fetches a cover that isn't stored, or joins the fetch that already does. The error is errNoneNow, or ctx's when the
// caller left.
func (f *fetcher) get(ctx context.Context, mbid string, size caaclient.Size) ([]byte, error) {
	c, err := f.join(mbid, size)
	if err != nil {
		return nil, err
	}
	defer func() {
		f.mu.Lock()
		f.waiting--
		f.mu.Unlock()
	}()
	limit := time.NewTimer(waitLimit)
	defer limit.Stop()
	select {
	case <-c.done:
		return c.data, c.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-limit.C:
		return nil, errNoneNow
	}
}

// join counts the caller in and returns the cover's fetch, started if there is none.
func (f *fetcher) join(mbid string, size caaclient.Size) (*call, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.waiting >= maxWaiting {
		return nil, errNoneNow
	}
	key := coverName(mbid, size)
	c, ok := f.calls[key]
	if !ok {
		if len(f.calls) >= maxWaiting {
			return nil, errNoneNow
		}
		c = &call{done: make(chan struct{})}
		f.calls[key] = c
		f.wg.Go(func() {
			c.data, c.err = f.fetch(mbid, size)
			f.mu.Lock()
			delete(f.calls, key)
			f.mu.Unlock()
			close(c.done)
		})
	}
	f.waiting++
	return c, nil
}

// fetch gets one cover once it is its turn, and stores it or that there is none.
func (f *fetcher) fetch(mbid string, size caaclient.Size) (data []byte, err error) {
	defer func() {
		if v := recover(); v != nil { // logged without its value, which may quote the archive's answer (ADR-0020)
			f.log.Error("fetching a cover panicked", "panic", fmt.Sprintf("%T", v), "stack", string(debug.Stack()))
			data, err = nil, errNoneNow
		}
	}()
	select {
	case f.slots <- struct{}{}:
		defer func() { <-f.slots }()
	case <-f.ctx.Done():
		return nil, errNoneNow
	}
	// Another fetch may have stored it since the caller looked.
	if data, ok := f.files.get(mbid, size); ok {
		return data, nil
	}
	if f.files.missing(mbid) || !f.turn() {
		return nil, errNoneNow
	}
	ctx, cancel := context.WithTimeout(f.ctx, fetchLimit)
	defer cancel()
	data, err = f.archive.Front(ctx, mbid, size)
	switch {
	case err == nil:
		if err := f.files.put(mbid, size, data); err != nil {
			f.log.Warn("a cover could not be stored", "err", err.Error())
		}
		return data, nil
	case errors.Is(err, caaclient.ErrNoCover):
		if err := f.files.setMissing(mbid); err != nil {
			f.log.Warn("a missing cover could not be noted", "err", err.Error())
		}
	case f.ctx.Err() == nil:
		f.log.Warn("a cover could not be fetched", "err", err.Error())
	}
	return nil, errNoneNow
}

// turn waits until the next fetch may start; false when the fetcher was closed.
func (f *fetcher) turn() bool {
	f.mu.Lock()
	wait := max(0, f.next.Sub(f.now()))
	f.next = f.now().Add(wait + startEvery)
	f.mu.Unlock()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-t.C:
		return f.ctx.Err() == nil
	case <-f.ctx.Done():
		return false
	}
}
