// Package ratelimit limits how often an operation runs (ADR-0020): a token bucket.
package ratelimit

import (
	"sync"
	"time"
)

// Bucket allows a burst of takes, then one per interval. Safe for concurrent use.
type Bucket struct {
	mu    sync.Mutex
	burst time.Duration // burst-1 intervals: how far ahead of now the bucket may be drawn
	every time.Duration
	now   func() time.Time
	next  time.Time // when the bucket is full again (GCRA's theoretical arrival time)
}

// New returns a full bucket of burst takes (at least 1) that refills one per every.
func New(burst int, every time.Duration, now func() time.Time) *Bucket {
	return &Bucket{burst: time.Duration(max(burst, 1)-1) * every, every: every, now: now}
}

// Take takes a token and returns 0, or returns how long until the next one is free and takes nothing.
func (b *Bucket) Take() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	next := b.next
	if next.Before(now) {
		next = now
	}
	if ahead := next.Sub(now); ahead > b.burst {
		return ahead - b.burst
	}
	b.next = next.Add(b.every)
	return 0
}

// Refund gives back a token that Take took for an operation that then did not run. It never fills the bucket past
// its burst: Take treats any refill time before now as now.
func (b *Bucket) Refund() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.next = b.next.Add(-b.every)
}
