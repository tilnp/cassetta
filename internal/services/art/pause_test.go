package art

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
)

var errDown = fmt.Errorf("status 500: %w", caaclient.ErrUpstream)

// answers makes the stub give one error after the other, then pictures.
func answers(errs ...error) *stubArchive {
	next := make(chan error, len(errs))
	for _, err := range errs {
		next <- err
	}
	return &stubArchive{answer: func(string, caaclient.Size) ([]byte, error) {
		select {
		case err := <-next:
			return nil, err
		default:
			return stubPicture, nil
		}
	}}
}

// asks asks for a cover and reports whether the archive got a request for it.
func asks(t *testing.T, f *fetcher, a *stubArchive, n int) bool {
	t.Helper()
	before := a.requests()
	_, _ = f.get(t.Context(), mbidN(n), caaclient.Small)
	return a.requests() > before
}

// A 429 or a 503 pauses every fetch for as long as the archive says, or 5 min when it names no time.
func TestABusyArchivePausesEveryFetch(t *testing.T) {
	for after, want := range map[time.Duration]time.Duration{
		0: 5 * time.Minute, 90 * time.Second: 90 * time.Second, time.Hour: time.Hour,
		2 * time.Hour: time.Hour, // the client caps it too
	} {
		t.Run(after.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := answers(&caaclient.BusyError{RetryAfter: after})
				f, log := testFetcher(t, a)
				if _, err := f.get(t.Context(), mbidN(0), caaclient.Small); !errors.Is(err, errNoneNow) {
					t.Fatalf("%v, want errNoneNow", err)
				}
				start := time.Now()
				if asks(t, f, a, 1) || time.Since(start) != 0 {
					t.Errorf("asked during the pause, or waited %v", time.Since(start))
				}
				time.Sleep(want - time.Second)
				if asks(t, f, a, 2) {
					t.Errorf("asked a second before %v were over", want)
				}
				time.Sleep(time.Second)
				if !asks(t, f, a, 3) {
					t.Errorf("not asked after %v", want)
				}
				if got := strings.Count(log.String(), "pause"); got != 1 {
					t.Errorf("the pause is in the log %d times, want once: %s", got, log)
				}
			})
		})
	}
}

// The cover that got the 503 waits 10 min more than the others: when only its own host is busy, it doesn't start the next pause
// before they had their turn, however long the pause is.
func TestABusyCoverLetsTheOthersGoFirst(t *testing.T) {
	for _, after := range []time.Duration{time.Minute, 10 * time.Minute, time.Hour} {
		t.Run(after.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := &stubArchive{answer: func(mbid string, _ caaclient.Size) ([]byte, error) {
					if mbid == mbidN(0) {
						return nil, &caaclient.BusyError{RetryAfter: after}
					}
					return stubPicture, nil
				}}
				f, _ := testFetcher(t, a)
				if !asks(t, f, a, 0) {
					t.Fatal("the archive wasn't asked")
				}
				time.Sleep(after)
				if asks(t, f, a, 0) {
					t.Error("asked for the busy cover again right after the pause")
				}
				if !asks(t, f, a, 1) {
					t.Error("another cover had no turn after the pause")
				}
				time.Sleep(10 * time.Minute)
				if !asks(t, f, a, 0) {
					t.Error("not asked for the busy cover 10 min after the pause")
				}
			})
		})
	}
}

// A fetch that is held up right before its request (the database is slow to say whether covers are on) sends nothing into a
// pause that began meanwhile.
func TestAPauseStopsAFetchAboutToStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{}
		f, _ := testFetcher(t, a)
		f.allowed = func(context.Context) bool {
			f.pause(time.Hour)
			return true
		}
		if asks(t, f, a, 0) {
			t.Error("asked during the pause")
		}
	})
}

// Fetches that wait for their turn when a pause begins are given up at once; the archive gets no more requests.
func TestAPauseEndsTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := answers(&caaclient.BusyError{RetryAfter: time.Hour})
		a.takes = 100 * time.Millisecond
		f, _ := testFetcher(t, a)
		start := time.Now()
		errs := callers(t, f, 20, mbidN)()
		if got := count(errs, errNoneNow); got != 20 || a.requests() != 1 {
			t.Errorf("%d of 20 without a cover after %d requests; want all, after 1", got, a.requests())
		}
		if waited := time.Since(start); waited > 3*time.Second {
			t.Errorf("they waited %v", waited)
		}
	})
}

// Stored covers are served during a pause (Cover reads the file first), and one stored meanwhile too.
func TestStoredCoversDuringAPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{}
		f, _ := testFetcher(t, a)
		if _, err := f.get(t.Context(), mbidA, caaclient.Small); err != nil {
			t.Fatal(err)
		}
		f.pause(time.Hour)
		if _, ok := f.files.get(mbidA, caaclient.Small); !ok {
			t.Error("a stored cover is gone during a pause")
		}
	})
}

// Any other failure is that cover's alone: it is tried again after 10 min, others at once.
func TestAFailedCoverIsTriedAgainAfterTenMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := answers(errDown)
		f, _ := testFetcher(t, a)
		if !asks(t, f, a, 0) {
			t.Fatal("the archive wasn't asked")
		}
		if asks(t, f, a, 0) {
			t.Error("asked for the failed cover again at once")
		}
		if !asks(t, f, a, 1) {
			t.Error("another cover wasn't asked for")
		}
		time.Sleep(9 * time.Minute)
		if asks(t, f, a, 0) {
			t.Error("asked for the failed cover again after 9 min")
		}
		time.Sleep(time.Minute)
		if !asks(t, f, a, 0) {
			t.Error("not asked for the failed cover after 10 min")
		}
		if _, ok := f.files.get(mbidN(0), caaclient.Small); !ok {
			t.Error("the second try stored nothing")
		}
	})
}

// Five failures in a row pause every fetch for 5 min, whatever failed; a cover or a 404 in between starts the count again.
func TestFiveFailuresInARowPause(t *testing.T) {
	t.Run("in a row", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			a := answers(errDown, caaclient.ErrUnreachable, context.DeadlineExceeded, errDown, errDown, errDown)
			f, log := testFetcher(t, a)
			for i := range 5 {
				if !asks(t, f, a, i) {
					t.Fatalf("cover %d wasn't asked for", i)
				}
			}
			if asks(t, f, a, 5) {
				t.Error("asked after five failures")
			}
			time.Sleep(5 * time.Minute)
			if !asks(t, f, a, 6) { // fails too: the archive is still down
				t.Error("not asked after 5 min")
			}
			if asks(t, f, a, 7) {
				t.Error("a sixth failure in a row didn't pause again")
			}
			time.Sleep(5 * time.Minute)
			if !asks(t, f, a, 8) || !asks(t, f, a, 9) {
				t.Error("the archive is back, but isn't asked")
			}
			if got := strings.Count(log.String(), "pause"); got != 2 {
				t.Errorf("%d pauses in the log, want 2: %s", got, log)
			}
		})
	})
	t.Run("not in a row", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			a := answers(errDown, errDown, errDown, errDown, caaclient.ErrNoCover, errDown, errDown, errDown, errDown)
			f, _ := testFetcher(t, a)
			for i := range 10 {
				if !asks(t, f, a, i) {
					t.Fatalf("cover %d wasn't asked for: a pause after a 404 in between", i)
				}
			}
		})
	})
}

// A missing cover is answered at once, even while every slot is taken by a slow fetch.
func TestAMissingCoverDoesNotWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &stubArchive{takes: 20 * time.Second}
		f, _ := testFetcher(t, a)
		if err := f.files.setMissing(mbidA); err != nil {
			t.Fatal(err)
		}
		wait := callers(t, f, 8, mbidN)
		start := time.Now()
		if _, err := f.get(t.Context(), mbidA, caaclient.Small); !errors.Is(err, errNoneNow) || time.Since(start) != 0 {
			t.Errorf("%v after %v, want errNoneNow at once", err, time.Since(start))
		}
		wait()
	})
}

// The failed covers that are kept in memory go when their 10 min are over.
func TestFailedCoversAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := answers(errDown, errDown)
		f, _ := testFetcher(t, a)
		asks(t, f, a, 0)
		time.Sleep(11 * time.Minute)
		asks(t, f, a, 1)
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.failed) != 1 {
			t.Errorf("%d failed covers kept, want 1", len(f.failed))
		}
	})
}
