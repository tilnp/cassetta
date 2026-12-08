package lbclient_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/lbfake"
)

// LB's rule: at most one call per second. The first request goes at once, each next one a second after the last.
func TestRequestsAreAtLeastASecondApart(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob")
	clk := newClock()
	c := serve(t, fake, clk, 0)
	for range 3 {
		if _, err := c.Listens(t.Context(), "rob", 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := clk.Waits(); !reflect.DeepEqual(got, []time.Duration{time.Second, time.Second}) {
		t.Fatalf("waits %v, want 1s, 1s", got)
	}
}

// Time spent elsewhere counts: a request a second after the last one waits no more.
func TestPacingCountsTheTimeSinceTheLastRequest(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob")
	clk := newClock()
	c := serve(t, fake, clk, 0)
	if _, err := c.Listens(t.Context(), "rob", 0); err != nil {
		t.Fatal(err)
	}
	_ = clk.Sleep(t.Context(), 1500*time.Millisecond) // the caller's own work
	if _, err := c.Listens(t.Context(), "rob", 0); err != nil {
		t.Fatal(err)
	}
	if got := clk.Waits(); len(got) != 1 {
		t.Fatalf("waits %v, want only the caller's", got)
	}
}

// An exhausted window (X-RateLimit-Remaining: 0) waits X-RateLimit-Reset-In before the next request, at most
// MaxRateLimitWait.
func TestAnExhaustedWindowWaitsForItsReset(t *testing.T) {
	for _, tc := range []struct {
		resetIn int
		want    time.Duration
	}{{7, 7 * time.Second}, {0, time.Second}, {600, time.Minute}} {
		fake := lbfake.New()
		fake.AddUser("rob")
		fake.SetRemaining(0, tc.resetIn)
		clk := newClock()
		c := serve(t, fake, clk, 0)
		for range 2 {
			if _, err := c.Listens(t.Context(), "rob", 0); err != nil {
				t.Fatal(err)
			}
		}
		if got := clk.Waits(); !reflect.DeepEqual(got, []time.Duration{tc.want}) {
			t.Errorf("Reset-In %d: waits %v, want %v", tc.resetIn, got, tc.want)
		}
	}
}
