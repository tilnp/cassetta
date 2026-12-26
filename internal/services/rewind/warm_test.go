package rewind_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

// counted counts the snapshots Rewind reads; before runs before each.
type counted struct {
	rewind.Store
	n      int
	before func()
}

func (c *counted) RewindSnapshot(ctx context.Context, fn func(persistence.RewindTx) error) error {
	c.n++
	if c.before != nil {
		c.before()
	}
	return c.Store.RewindSnapshot(ctx, fn)
}

// After Warm the newest available periods are read from the cache, for a guest as for the admin, also the list of periods; a past one
// needs its own listens only, not the history again.
func TestRewindIsWarm(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2024-05-01 10:00", "Alpha", "One", "LP"), f.play("2025-11-20 10:00", "Alpha", "One", "LP"), f.play("2025-12-27 10:00", "Alpha", "One", "LP"))
	f.guests(everything)
	c := &counted{Store: f.store}
	f.serve(c)
	warm := func(want int) {
		t.Helper()
		c.n = 0
		if err := f.svc.Warm(t.Context()); err != nil { // as a guest: a job has no role
			t.Fatal(err)
		}
		if c.n != want {
			t.Errorf("warming read %d snapshots, want %d", c.n, want)
		}
	}
	warm(5) // the history and four periods
	warm(0)
	for _, role := range []access.Role{access.Guest, access.Admin} {
		ctx := access.WithRole(t.Context(), role)
		for _, address := range []string{"2025", "2025-11", "2025-W52", "all"} {
			if f.open(ctx, address).Main.Plays == 0 {
				t.Errorf("%s is empty", address)
			}
		}
		f.periods(ctx)
	}
	if c.n != 0 {
		t.Errorf("the warm periods read %d snapshots", c.n)
	}
	f.open(admin(t), "2024")
	if c.n != 1 {
		t.Errorf("a past year read %d snapshots, want its own", c.n)
	}
	f.add(f.play("2025-12-31 10:00", "Alpha", "One", "LP"))
	warm(5)
	f.now = f.now.Add(24 * time.Hour) // 1 January: the year is final, December is new, all time has a day more; the week is the same
	warm(3)
}

func TestWarmBeforeSetupAndCutOff(t *testing.T) {
	f := newFixtureWithoutAccount(t)
	if err := f.svc.Warm(t.Context()); err != nil {
		t.Errorf("before setup: %v", err)
	}
	f = newFixture(t)
	f.add(f.play("2025-06-14 10:00", "Alpha", "One", "LP"))
	ctx, stop := context.WithCancel(t.Context())
	c := &counted{Store: f.store, before: stop} // a shutdown while the history is read
	f.serve(c)
	if err := f.svc.Warm(ctx); !errors.Is(err, context.Canceled) || c.n != 1 {
		t.Errorf("a shutdown: %v after %d reads, want it to end at once", err, c.n)
	}
}
