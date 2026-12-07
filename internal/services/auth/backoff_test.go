package auth_test

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/services/auth"
)

func newBackoff(c *clock, maxClients int) *auth.Backoff { return auth.NewBackoff(c.Now, maxClients) }

// attempt registers an attempt and returns the wait it was refused with (0: allowed).
func attempt(b *auth.Backoff, key string) time.Duration { return b.Begin(key) }

// ADR-0015 amendment: five attempts go through at once; from the fifth on, each makes the next wait 1 s, doubling,
// at most 15 minutes.
func TestBackoffSchedule(t *testing.T) {
	c := &clock{now: t0}
	b := newBackoff(c, 100)
	for i := 1; i <= 5; i++ {
		if w := attempt(b, "a"); w != 0 {
			t.Fatalf("attempt %d waits %v, want 0", i, w)
		}
	}
	want := time.Second
	for i := 6; i <= 30; i++ {
		if w := attempt(b, "a"); w != want {
			t.Fatalf("attempt %d right away waits %v, want %v", i, w, want)
		}
		c.Set(c.Now().Add(want - time.Millisecond))
		if w := attempt(b, "a"); w != time.Millisecond {
			t.Fatalf("attempt %d a millisecond early waits %v, want 1ms", i, w)
		}
		c.Set(c.Now().Add(time.Millisecond))
		if w := attempt(b, "a"); w != 0 {
			t.Fatalf("attempt %d after its wait is refused for %v", i, w)
		}
		want = min(2*want, auth.BackoffMax)
	}
	if auth.BackoffMax != 15*time.Minute {
		t.Fatalf("BackoffMax = %v, want 15m", auth.BackoffMax)
	}
}

// A refused attempt isn't counted: hammering while waiting doesn't make the wait longer.
func TestRefusedAttemptsDontCount(t *testing.T) {
	c := &clock{now: t0}
	b := newBackoff(c, 100)
	for range 5 {
		attempt(b, "a")
	}
	for range 1000 { // refused: the 5th made the next one wait 1 s
		if attempt(b, "a") == 0 {
			t.Fatal("an attempt during the wait went through")
		}
	}
	c.Set(t0.Add(time.Second))
	if w := attempt(b, "a"); w != 0 {
		t.Fatalf("after the 1 s wait: %v", w)
	}
	if w := attempt(b, "a"); w != 2*time.Second {
		t.Fatalf("the next wait is %v, want 2s (the 6th attempt's): refused attempts were counted", w)
	}
}

func TestSuccessClearsTheClient(t *testing.T) {
	c := &clock{now: t0}
	b := newBackoff(c, 100)
	for range 5 {
		attempt(b, "a")
	}
	b.Succeed("a")
	for i := 1; i <= 5; i++ {
		if w := attempt(b, "a"); w != 0 {
			t.Fatalf("attempt %d after a success waits %v", i, w)
		}
	}
}

func TestClientsAreIndependent(t *testing.T) {
	c := &clock{now: t0}
	b := newBackoff(c, 100)
	for range 10 {
		attempt(b, "a")
	}
	if w := attempt(b, "b"); w != 0 {
		t.Fatalf("another client waits %v", w)
	}
}

// A client is forgotten 24 hours after its last attempt, not before.
func TestClientsAreForgotten(t *testing.T) {
	c := &clock{now: t0}
	b := newBackoff(c, 100)
	for range 20 {
		attempt(b, "a")
		c.Set(c.Now().Add(auth.BackoffMax))
	}
	last := c.Now().Add(-auth.BackoffMax)
	c.Set(last.Add(auth.ForgetAfter - time.Second))
	if attempt(b, "a"); attempt(b, "a") == 0 {
		t.Fatal("a client was forgotten before 24 h")
	}
	c.Set(c.Now().Add(auth.ForgetAfter))
	for i := 1; i <= 5; i++ {
		if w := attempt(b, "a"); w != 0 {
			t.Fatalf("attempt %d after 24 h waits %v: not forgotten", i, w)
		}
	}
}

// Attempts are registered when they begin, so parallel guesses count: of 20 at once, 5 go through.
func TestParallelAttemptsCount(t *testing.T) {
	b := newBackoff(&clock{now: t0}, 100)
	var allowed atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 20 {
		wg.Go(func() {
			<-start
			if attempt(b, "a") == 0 {
				allowed.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	if n := allowed.Load(); n != 5 {
		t.Fatalf("%d of 20 parallel attempts went through, want 5", n)
	}
}

// At most maxClients are tracked: a new client drops the least recently seen one, never an active one.
func TestBoundedClients(t *testing.T) {
	c := &clock{now: t0}
	b := newBackoff(c, 3)
	for i, key := range []string{"old", "mid", "new"} {
		c.Set(t0.Add(time.Duration(i) * time.Minute))
		for range 10 {
			attempt(b, key)
		}
	}
	c.Set(t0.Add(time.Hour))
	attempt(b, "fourth")
	if n := b.Len(); n != 3 {
		t.Fatalf("%d clients tracked, want 3", n)
	}
	// "mid" kept its count: the attempt after this one waits.
	attempt(b, "mid")
	if w := attempt(b, "mid"); w == 0 {
		t.Fatal("a recently seen client was dropped")
	}
	// "old" starts over: five attempts at once go through.
	for i := 1; i <= 5; i++ {
		if w := attempt(b, "old"); w != 0 {
			t.Fatalf("attempt %d of the dropped client waits %v", i, w)
		}
	}
	for i := range 1000 {
		attempt(b, fmt.Sprint("x", i))
		if n := b.Len(); n > 3 {
			t.Fatalf("%d clients tracked, want at most 3", n)
		}
	}
}

// ADR-0015 amendment: the client dropped is the least recently seen, and a refused attempt is seen too: a client
// that keeps trying while it waits is not the first one forgotten (its count would start over).
func TestRefusedAttemptsKeepAClientTracked(t *testing.T) {
	c := &clock{now: t0}
	at := func(ms int) { c.Set(t0.Add(time.Duration(ms) * time.Millisecond)) }
	b := newBackoff(c, 3)
	for range auth.FreeAttempts + 1 {
		attempt(b, "hammer")
	}
	at(1000)
	if w := attempt(b, "hammer"); w != 0 { // its last attempt let through: it waits 2 s from here
		t.Fatalf("the attempt after the first wait waits %v", w)
	}
	at(1500)
	attempt(b, "quiet1")
	at(1750)
	attempt(b, "quiet2")
	at(2000)
	if w := attempt(b, "hammer"); w == 0 {
		t.Fatal("the client doesn't wait")
	}
	at(2500)
	attempt(b, "newcomer")
	if w := attempt(b, "hammer"); w == 0 {
		t.Fatal("the client seen last was dropped and starts over")
	}
	for i := 1; i <= auth.FreeAttempts+1; i++ { // the least recently seen, quiet1, was dropped instead
		if w := attempt(b, "quiet1"); w != 0 {
			t.Fatalf("attempt %d of the dropped client waits %v", i, w)
		}
	}
}

// Thousands of attempts over months never overflow the wait.
func TestBackoffNeverOverflows(t *testing.T) {
	c := &clock{now: t0}
	b := newBackoff(c, 10)
	for range 5000 {
		if w := attempt(b, "a"); w < 0 || w > auth.BackoffMax {
			t.Fatalf("wait %v outside [0, %v]", w, auth.BackoffMax)
		}
		c.Set(c.Now().Add(auth.BackoffMax))
	}
	if w := attempt(b, "a"); w != 0 {
		t.Fatalf("after waiting the maximum: %v", w)
	}
	if w := attempt(b, "a"); w != auth.BackoffMax {
		t.Fatalf("wait %v, want the maximum", w)
	}
}
