package art

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"runtime/debug"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

// Limits of fetching (ADR-0022).
const (
	waitLimit  = 10 * time.Second       // a request's wait for a cover
	maxWaiting = 32                     // requests that wait, and fetches that haven't ended
	maxRunning = 4                      // fetches at once
	startEvery = 500 * time.Millisecond // 2 fetches start per second
	fetchLimit = 30 * time.Second       // one fetch, its redirects included
)

// How gently the archive is asked after it failed (ADR-0022).
const (
	busyPause   = 5 * time.Minute  // after a 429 or 503 that names no time
	failPause   = 5 * time.Minute  // after maxFailures in a row
	maxFailures = 5                // in a row; one more after the pause pauses again
	failedFor   = 10 * time.Minute // a cover that couldn't be fetched isn't tried again for as long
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
	slots   chan struct{}                  // one per running fetch
	allowed func(ctx context.Context) bool // asked right before a request is sent: covers may be switched off by then

	ctx    context.Context // ends every fetch
	cancel context.CancelFunc
	wg     sync.WaitGroup // the fetches

	mu      sync.Mutex
	calls   map[string]*call // by coverName
	waiting int              // requests
	next    time.Time        // when the next fetch may start

	pausedUntil time.Time            // no fetch starts before
	failures    int                  // in a row
	failed      map[string]time.Time // by coverName: when to try it again
}

// call is a fetch and what came of it, readable once done is closed.
type call struct {
	done chan struct{}
	data []byte
	err  error
}

func newFetcher(archive Archive, files *files, allowed func(context.Context) bool, log *slog.Logger, now func() time.Time) *fetcher {
	ctx, cancel := context.WithCancel(context.Background())
	return &fetcher{
		archive: archive, files: files, allowed: allowed, log: log, now: now, slots: make(chan struct{}, maxRunning),
		ctx: ctx, cancel: cancel, calls: map[string]*call{}, failed: map[string]time.Time{},
	}
}

// close answers the waiting requests, ends the running fetches and waits for them.
func (f *fetcher) close() {
	f.mu.Lock()
	f.cancel() // under mu, as join looks at it: no fetch is added once wg.Wait runs
	f.mu.Unlock()
	f.wg.Wait()
}

// get fetches a cover that isn't stored, or joins the fetch that already does. The error is errNoneNow,
// boundwait.ErrStopping (a 503) once the fetcher closes, or ctx's when the caller left.
func (f *fetcher) get(ctx context.Context, mbid string, size caaclient.Size) ([]byte, error) {
	if f.archive == nil || f.files.missing(mbid) {
		return nil, errNoneNow
	}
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
		if c.err != nil && f.ctx.Err() != nil {
			return nil, boundwait.ErrStopping
		}
		return c.data, c.err
	case <-f.ctx.Done():
		return nil, boundwait.ErrStopping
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
	if f.ctx.Err() != nil {
		return nil, boundwait.ErrStopping
	}
	if f.waiting >= maxWaiting {
		return nil, errNoneNow
	}
	key := coverName(mbid, size)
	c, ok := f.calls[key]
	if !ok {
		if now := f.now(); len(f.calls) >= maxWaiting || now.Before(f.pausedUntil) || now.Before(f.failed[key]) {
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
			f.failure(coverName(mbid, size))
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
	if data, err := f.files.get(f.ctx, mbid, size); err == nil {
		return data, nil
	} else if !errors.Is(err, errNotStored) {
		return nil, errNoneNow // closed while it waited
	}
	// Paused is asked last: reading the setting can wait for the database, and a pause may begin meanwhile.
	if f.files.missing(mbid) || !f.turn() || !f.allowed(f.ctx) || f.paused() {
		return nil, errNoneNow
	}
	ctx, cancel := context.WithTimeout(f.ctx, fetchLimit)
	defer cancel()
	data, err = f.archive.Front(ctx, mbid, size)
	var busy *caaclient.BusyError
	switch {
	case err == nil:
		f.success()
		if err := f.files.put(mbid, size, data); err != nil {
			f.log.Warn("a cover could not be stored", "err", err.Error())
		}
		return data, nil
	case errors.Is(err, caaclient.ErrNoCover):
		f.success()
		if err := f.files.setMissing(mbid); err != nil {
			f.log.Warn("a missing cover could not be noted", "err", err.Error())
		}
	case f.ctx.Err() != nil: // closed
	case errors.As(err, &busy):
		wait := cmp.Or(min(busy.RetryAfter, caaclient.MaxRetryAfter), busyPause)
		f.putOff(coverName(mbid, size), wait+failedFor) // when only this cover's host is busy, the others go first after the pause
		f.pause(wait)
	default:
		f.log.Warn("a cover could not be fetched", "err", err.Error())
		f.failure(coverName(mbid, size))
	}
	return nil, errNoneNow
}

// success notes that the archive answered as it should: with a cover, or that it has none.
func (f *fetcher) success() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures = 0
}

// putOff lets a cover be tried again only after d.
func (f *fetcher) putOff(key string, d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	maps.DeleteFunc(f.failed, func(_ string, again time.Time) bool { return !now.Before(again) })
	f.failed[key] = now.Add(d)
}

// failure notes that a cover couldn't be fetched, and pauses after the fifth in a row.
func (f *fetcher) failure(key string) {
	f.putOff(key, failedFor)
	f.mu.Lock()
	f.failures++
	down := f.failures >= maxFailures
	f.mu.Unlock()
	if down {
		f.pause(failPause)
	}
}

// pause lets no fetch start for a while: those still waiting for their turn are given up. A longer pause isn't shortened.
func (f *fetcher) pause(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	until := f.now().Add(d)
	if !until.After(f.pausedUntil) {
		return
	}
	f.pausedUntil = until
	f.log.Warn("fetching covers is paused", "seconds", int64(d.Seconds()))
}

// paused says whether no fetch may start now.
func (f *fetcher) paused() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now().Before(f.pausedUntil)
}

// turn waits until the next fetch may start; false when the fetcher was closed or pauses.
func (f *fetcher) turn() bool {
	f.mu.Lock()
	now := f.now()
	if now.Before(f.pausedUntil) { // it takes no turn from a fetch after the pause
		f.mu.Unlock()
		return false
	}
	wait := max(0, f.next.Sub(now))
	f.next = now.Add(wait + startEvery)
	f.mu.Unlock()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-t.C:
	case <-f.ctx.Done():
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ctx.Err() == nil && !f.now().Before(f.pausedUntil)
}
