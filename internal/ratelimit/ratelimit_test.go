package ratelimit_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/ratelimit"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time              { return c.t }
func (c *clock) add(d time.Duration)         { c.t = c.t.Add(d) }
func newClock() *clock                       { return &clock{t: time.Unix(1_700_000_000, 0)} }
func take(b *ratelimit.Bucket) time.Duration { return b.Take() }

func TestBucketAllowsABurstThenOnePerInterval(t *testing.T) {
	c := newClock()
	b := ratelimit.New(3, 10*time.Minute, c.now)
	for i := range 3 {
		if wait := take(b); wait != 0 {
			t.Fatalf("take %d of the burst: wait %v", i+1, wait)
		}
	}
	if wait := take(b); wait != 10*time.Minute {
		t.Fatalf("past the burst: wait %v, want 10m", wait)
	}
	c.add(4 * time.Minute)
	if wait := take(b); wait != 6*time.Minute {
		t.Fatalf("4 minutes later: wait %v, want 6m (a refused take costs nothing)", wait)
	}
	c.add(6 * time.Minute)
	if wait := take(b); wait != 0 {
		t.Fatalf("one interval later: wait %v, want a token", wait)
	}
	if wait := take(b); wait != 10*time.Minute {
		t.Fatalf("right after: wait %v, want 10m", wait)
	}
	c.add(time.Hour) // refills up to the burst, not beyond
	for i := range 3 {
		if wait := take(b); wait != 0 {
			t.Fatalf("after an hour, take %d: wait %v", i+1, wait)
		}
	}
	if wait := take(b); wait == 0 {
		t.Fatal("the bucket held more than its burst")
	}
}

// Concurrent takes: exactly the burst gets through.
func TestBucketIsSafeForConcurrentUse(t *testing.T) {
	b := ratelimit.New(5, time.Hour, newClock().now)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if b.Take() == 0 {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 5 {
		t.Fatalf("%d takes got through, want 5", ok.Load())
	}
}
