package art

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// At a shutdown every waiting request is answered at once with errs.ErrUnavailable (a 503), whether its fetch runs or waits
// for its turn; close returns when no fetch runs any more, and later requests are turned away.
func TestCloseAnswersTheWaiting(t *testing.T) {
	for range 20 { // which channel is ready first is random
		synctest.Test(t, func(t *testing.T) {
			a := &stubArchive{takes: time.Minute}
			f, log := testFetcher(t, a)
			wait := callers(t, f, 10, mbidN)
			time.Sleep(time.Second)
			start := time.Now()
			f.close()
			a.mu.Lock()
			running := a.running
			a.mu.Unlock()
			if running != 0 {
				t.Errorf("%d fetches run after close", running)
			}
			if got := count(wait(), errs.ErrUnavailable); got != 10 || time.Since(start) != 0 {
				t.Errorf("%d of 10 got ErrUnavailable after %v, want all at once", got, time.Since(start))
			}
			before := a.requests()
			if _, err := f.get(t.Context(), mbidN(20), caaclient.Small); !errors.Is(err, errs.ErrUnavailable) || a.requests() != before {
				t.Errorf("a request after close: %v, want ErrUnavailable and no fetch", err)
			}
			if log.Len() != 0 { // a shutdown is no failure of the archive
				t.Errorf("log %q", log)
			}
			f.close() // again: nothing happens
		})
	}
}

// Requests that come while the service closes race with it, not with each other (-race).
func TestCloseDuringRequests(t *testing.T) {
	a := &stubArchive{}
	f, _ := testFetcher(t, a)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if _, err := f.get(t.Context(), mbidN(i), caaclient.Small); err != nil && !errors.Is(err, errs.ErrUnavailable) {
				t.Errorf("%v", err)
			}
		})
	}
	f.close()
	wg.Wait()
}

// The service passes it on, and still serves what is stored.
func TestCoverAtAShutdown(t *testing.T) {
	f := newCoverFixture(t)
	release := persistence.KindRelease
	if _, err := f.cover(t.Context(), release, f.address(release, mbidA)); err != nil {
		t.Fatal(err)
	}
	f.svc.Close()
	if _, err := f.cover(t.Context(), release, f.address(release, mbidA)); err != nil {
		t.Errorf("a stored cover: %v", err)
	}
	if _, err := f.svc.Cover(t.Context(), release, f.ids[release], caaclient.Large, f.address(release, mbidA)); !errors.Is(err, errs.ErrUnavailable) || strings.Contains(err.Error(), mbidA) {
		t.Errorf("one that isn't: %v, want ErrUnavailable", err)
	}
}
