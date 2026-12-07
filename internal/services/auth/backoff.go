package auth

import (
	"sync"
	"time"
)

// Login backoff (ADR-0015 amendment).
const (
	// FreeAttempts go through at once; from the next one on, each attempt makes the one after it wait.
	FreeAttempts = 4
	BackoffBase  = time.Second      // the first wait, doubling per attempt
	BackoffMax   = 15 * time.Minute // the longest wait
	ForgetAfter  = 24 * time.Hour   // a client is forgotten this long after its last attempt
	MaxClients   = 10_000           // clients tracked at most; the least recently seen is dropped
)

// maxShift keeps BackoffBase << shift far from overflowing; it is already past BackoffMax.
const maxShift = 20

// Backoff limits login attempts per client key. Every attempt counts from the moment it begins, until Succeed
// clears the client, so attempts made in parallel count too. A refused attempt is not counted. There is no lockout
// of the account: a client only ever waits for itself.
type Backoff struct {
	mu      sync.Mutex
	clients map[string]*client
	now     func() time.Time
	max     int
}

type client struct {
	attempts int
	until    time.Time // no attempt before this
	last     time.Time // the last attempt that was let through
	seen     time.Time // the last attempt, refused ones included: the least recently seen client is dropped first
}

// NewBackoff returns a Backoff tracking at most maxClients clients.
func NewBackoff(now func() time.Time, maxClients int) *Backoff {
	return &Backoff{clients: map[string]*client{}, now: now, max: max(1, maxClients)}
}

// Begin registers an attempt of key and returns 0, or refuses it and returns how long the client must still wait.
func (b *Backoff) Begin(key string) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	c, ok := b.clients[key]
	if ok && !now.Before(c.last.Add(ForgetAfter)) {
		ok = false // forgotten: start over
	}
	if !ok {
		if _, tracked := b.clients[key]; !tracked {
			b.makeRoom(now)
		}
		c = &client{}
		b.clients[key] = c
	}
	c.seen = now
	if wait := c.until.Sub(now); wait > 0 {
		return wait
	}
	c.attempts++
	c.last = now
	if c.attempts > FreeAttempts {
		c.until = now.Add(delay(c.attempts - FreeAttempts - 1))
	}
	return 0
}

// delay is the wait after the n-th attempt beyond the free ones (n from 0).
func delay(n int) time.Duration {
	if n >= maxShift {
		return BackoffMax
	}
	return min(BackoffBase<<n, BackoffMax)
}

// Succeed forgets key: a successful login clears its count.
func (b *Backoff) Succeed(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.clients, key)
}

// makeRoom drops forgotten clients and, if the map is still full, the least recently seen one.
func (b *Backoff) makeRoom(now time.Time) {
	if len(b.clients) < b.max {
		return
	}
	var oldest string
	var oldestAt time.Time
	for k, c := range b.clients {
		if !now.Before(c.last.Add(ForgetAfter)) {
			delete(b.clients, k)
			continue
		}
		if oldest == "" || c.seen.Before(oldestAt) {
			oldest, oldestAt = k, c.seen
		}
	}
	if len(b.clients) >= b.max {
		delete(b.clients, oldest)
	}
}
