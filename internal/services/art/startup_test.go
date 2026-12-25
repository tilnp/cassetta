package art

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// fakeLock is a job lock that another job holds for the first busy tries.
type fakeLock struct{ busy, taken, released int }

func (l *fakeLock) TryAcquire() (func() error, error) {
	if l.busy > 0 {
		l.busy--
		return nil, errs.ErrBusy
	}
	l.taken++
	return func() error { l.released++; return nil }, nil
}

// Covers that weren't computed at the current db_generation (an upgrade, a killed job) are at startup, under the job lock:
// it waits while another job holds it. When they are up to date, or before setup, it takes no lock.
func TestRecomputeAtStartup(t *testing.T) {
	f := newFixture(t)
	f.ingest(heard(100, "Alpha", "Song", "First", mbid1))
	lock := &fakeLock{busy: 2}
	var waits []int
	delay := func(n int) time.Duration { waits = append(waits, n); return time.Millisecond }
	f.svc.RecomputeAtStartup(t.Context(), lock, delay)
	f.wantCovers("album First: "+mbid1, "track Song: "+mbid1, "artist Alpha: "+mbid1)
	if lock.taken != 1 || lock.released != 1 || !slices.Equal(waits, []int{1, 2}) {
		t.Fatalf("lock %+v, waits %v; want it taken and released once after two waits", lock, waits)
	}
	f.svc.RecomputeAtStartup(t.Context(), lock, delay)
	if lock.taken != 1 {
		t.Fatal("the lock was taken with nothing to do")
	}
}

// A failure is logged and left to the next job or start.
func TestRecomputeAtStartupGivesUpOnAFailure(t *testing.T) {
	f := newFixture(t)
	f.ingest(heard(100, "Alpha", "Song", "First", mbid1))
	f.svc.store = &countingStore{Store: f.store, fail: errors.New("boom")}
	lock := &fakeLock{}
	f.svc.RecomputeAtStartup(t.Context(), lock, func(int) time.Duration { t.Error("retried"); return 0 })
	if lock.taken != 1 || lock.released != 1 || !strings.Contains(f.log.String(), `"level":"WARN","msg":"computing the covers at startup failed"`) {
		t.Fatalf("lock %+v, log %s", lock, f.log)
	}
}

// A shutdown ends the wait for the lock at once.
func TestRecomputeAtStartupStopsOnShutdown(t *testing.T) {
	f := newFixture(t)
	f.ingest(heard(100, "Alpha", "Song", "First", mbid1))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.svc.RecomputeAtStartup(ctx, &fakeLock{busy: 99}, func(int) time.Duration { cancel(); return time.Hour })
	if len(f.covers()) != 0 || strings.Contains(f.log.String(), `"level":"WARN"`) {
		t.Fatalf("covers %q, log %s; want none, no warning", f.covers(), f.log)
	}
}
