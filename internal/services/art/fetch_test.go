package art

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
)

// stubArchive answers after a delay, on the test's clock, and records when each request started.
type stubArchive struct {
	takes  time.Duration
	answer func(mbid string, size caaclient.Size) ([]byte, error) // default: a picture

	mu      sync.Mutex
	starts  []time.Time
	running int
	most    int // at the same time
}

var stubPicture = caafake.Picture(mbidA, 250)

func (a *stubArchive) Front(ctx context.Context, mbid string, size caaclient.Size) ([]byte, error) {
	a.mu.Lock()
	a.starts = append(a.starts, time.Now())
	a.running++
	a.most = max(a.most, a.running)
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.running--
		a.mu.Unlock()
	}()
	select {
	case <-time.After(a.takes):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if a.answer != nil {
		return a.answer(mbid, size)
	}
	return stubPicture, nil
}

func (a *stubArchive) requests() int { return len(a.started()) }

func (a *stubArchive) started() []time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.starts)
}

func (a *stubArchive) atOnce() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.most
}

// testFetcher is a fetcher on the bubble's clock, closed when the test ends.
func testFetcher(t *testing.T, a *stubArchive) (*fetcher, *bytes.Buffer) {
	t.Helper()
	log := &bytes.Buffer{}
	f := newFetcher(a, &files{dir: filepath.Join(t.TempDir(), "art"), max: maxFiles, now: time.Now},
		func(context.Context) bool { return true }, slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})), time.Now)
	t.Cleanup(f.close)
	return f, log
}

// callers asks for n covers at once and returns the errors in order.
func callers(t *testing.T, f *fetcher, n int, id func(int) string) func() []error {
	t.Helper()
	out := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { _, out[i] = f.get(t.Context(), id(i), caaclient.Small) })
		synctest.Wait() // one after another
	}
	return func() []error { wg.Wait(); return out }
}

func count(errs []error, want error) (n int) {
	for _, err := range errs {
		if errors.Is(err, want) {
			n++
		}
	}
	return n
}

func TestFetchStoresTheCover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{}
		f, _ := testFetcher(t, a)
		got, err := f.get(t.Context(), mbidA, caaclient.Small)
		if err != nil || !bytes.Equal(got, stubPicture) {
			t.Fatalf("%d bytes, %v", len(got), err)
		}
		if stored, ok := f.files.get(mbidA, caaclient.Small); !ok || !bytes.Equal(stored, stubPicture) {
			t.Error("the cover wasn't stored")
		}
	})
}

// Equal requests share one fetch; another size is another cover.
func TestEqualRequestsShareAFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{takes: time.Second}
		f, _ := testFetcher(t, a)
		wait := callers(t, f, 5, func(int) string { return mbidA })
		if _, err := f.get(t.Context(), mbidA, caaclient.Large); err != nil {
			t.Error(err)
		}
		if got := count(wait(), nil); got != 5 {
			t.Errorf("%d of 5 callers got the cover", got)
		}
		if got := a.requests(); got != 2 {
			t.Errorf("%d requests, want one per size", got)
		}
	})
}

// A request that missed the file just before another one's fetch stored it doesn't ask the archive again.
func TestAStoredCoverIsNotFetchedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{}
		f, _ := testFetcher(t, a)
		for range 2 {
			if _, err := f.get(t.Context(), mbidA, caaclient.Small); err != nil {
				t.Fatal(err)
			}
		}
		if got := a.requests(); got != 1 {
			t.Errorf("%d requests, want 1", got)
		}
	})
}

// At most 4 fetches run at once.
func TestAtMostFourFetchesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{takes: 9 * time.Second}
		f, _ := testFetcher(t, a)
		wait := callers(t, f, 12, mbidN)
		wait()
		time.Sleep(time.Minute)
		if a.atOnce() != 4 || a.requests() != 12 {
			t.Errorf("%d at once, %d in all; want 4 and 12", a.atOnce(), a.requests())
		}
	})
}

// At most 2 fetches start per second, also after a pause.
func TestAtMostTwoStartsPerSecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{takes: 10 * time.Millisecond}
		f, _ := testFetcher(t, a)
		callers(t, f, 8, mbidN)()
		time.Sleep(time.Minute)
		callers(t, f, 4, func(i int) string { return mbidN(100 + i) })()
		starts := a.started()
		for i := 1; i < len(starts); i++ {
			if gap := starts[i].Sub(starts[i-1]); gap < 500*time.Millisecond {
				t.Errorf("fetch %d started %v after the one before", i, gap)
			}
		}
		if len(starts) != 12 {
			t.Errorf("%d fetches, want 12", len(starts))
		}
	})
}

// A request waits at most 10 s; the fetch goes on, and the next request finds the cover.
func TestARequestWaitsTenSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{takes: 15 * time.Second}
		f, _ := testFetcher(t, a)
		start := time.Now()
		_, err := f.get(t.Context(), mbidA, caaclient.Small)
		if waited := time.Since(start); !errors.Is(err, errNoneNow) || waited != 10*time.Second {
			t.Errorf("%v after %v, want errNoneNow after 10 s", err, waited)
		}
		time.Sleep(6 * time.Second)
		if _, ok := f.files.get(mbidA, caaclient.Small); !ok {
			t.Error("the fetch ended with the wait")
		}
	})
}

// A caller who leaves doesn't end the fetch, not for the others and not when nobody waits.
func TestACallerWhoLeavesDoesNotEndTheFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{takes: 2 * time.Second}
		f, _ := testFetcher(t, a)
		ctx, leave := context.WithCancel(t.Context())
		left := make(chan error, 1)
		go func() { _, err := f.get(ctx, mbidA, caaclient.Small); left <- err }()
		synctest.Wait()
		leave()
		if err := <-left; !errors.Is(err, context.Canceled) {
			t.Errorf("the caller who left: %v", err)
		}
		time.Sleep(3 * time.Second)
		if _, ok := f.files.get(mbidA, caaclient.Small); !ok || a.requests() != 1 {
			t.Errorf("stored %v after %d requests, want the cover after one", ok, a.requests())
		}
	})
}

// At most 32 requests wait, and at most 32 fetches are unfinished: one over it is turned away at once.
func TestAtMost32Wait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{takes: time.Hour}
		f, _ := testFetcher(t, a)
		same := callers(t, f, 32, func(int) string { return mbidA })
		start := time.Now()
		if _, err := f.get(t.Context(), mbidA, caaclient.Small); !errors.Is(err, errNoneNow) || time.Since(start) != 0 {
			t.Errorf("the 33rd: %v after %v, want errNoneNow at once", err, time.Since(start))
		}
		same()
		time.Sleep(time.Hour)      // the fetch was given up long ago
		callers(t, f, 32, mbidN)() // they leave after 10 s; their fetches are still queued
		if _, err := f.get(t.Context(), mbidN(40), caaclient.Small); !errors.Is(err, errNoneNow) {
			t.Errorf("a 33rd fetch: %v, want errNoneNow", err)
		}
		f.mu.Lock()
		calls, waiting := len(f.calls), f.waiting
		f.mu.Unlock()
		if calls > 32 || waiting != 0 {
			t.Errorf("%d fetches, %d waiting; want at most 32 and none", calls, waiting)
		}
	})
}

// A 404 is stored: the archive isn't asked about the release again, in neither size.
func TestAMissingCoverIsNotFetchedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{answer: func(string, caaclient.Size) ([]byte, error) { return nil, caaclient.ErrNoCover }}
		f, log := testFetcher(t, a)
		for _, size := range []caaclient.Size{caaclient.Small, caaclient.Large, caaclient.Small} {
			if _, err := f.get(t.Context(), mbidA, size); !errors.Is(err, errNoneNow) {
				t.Errorf("size %d: %v, want errNoneNow", size, err)
			}
		}
		if got := a.requests(); got != 1 {
			t.Errorf("%d requests, want 1", got)
		}
		if !f.files.missing(mbidA) || strings.Contains(log.String(), "WARN") {
			t.Errorf("noted: %v; log %q", f.files.missing(mbidA), log)
		}
	})
}

// A cover that can't be stored is served all the same, with a warning that names neither the release nor a path.
func TestACoverThatCannotBeStored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{}
		f, log := testFetcher(t, a)
		f.files.dir = "/dev/null/art"
		if got, err := f.get(t.Context(), mbidA, caaclient.Small); err != nil || !bytes.Equal(got, stubPicture) {
			t.Errorf("%d bytes, %v", len(got), err)
		}
		if s := log.String(); !strings.Contains(s, "WARN") || strings.Contains(s, mbidA) || strings.Contains(s, "/dev/null") {
			t.Errorf("log %q, want a warning that names no file", s)
		}
	})
}

// A panic in a fetch, which decodes what the archive sent, ends neither the server nor the other fetches.
func TestAFetchThatPanics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{answer: func(mbid string, _ caaclient.Size) ([]byte, error) {
			if mbid == mbidA {
				panic("secret " + mbid)
			}
			return stubPicture, nil
		}}
		f, log := testFetcher(t, a)
		if _, err := f.get(t.Context(), mbidA, caaclient.Small); !errors.Is(err, errNoneNow) {
			t.Errorf("%v, want errNoneNow", err)
		}
		if _, err := f.get(t.Context(), mbidB, caaclient.Small); err != nil {
			t.Errorf("the next one: %v", err)
		}
		if s := log.String(); !strings.Contains(s, "ERROR") || strings.Contains(s, "secret") || strings.Contains(s, mbidA) {
			t.Errorf("log %q, want an error without the panic's value", s)
		}
	})
}
