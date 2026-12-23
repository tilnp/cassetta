package lbsync

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClock is a Clock the test moves: After's channel fires once Advance reaches its deadline, and each After
// reports its deadline on waits, so the test knows where the scheduler waits.
type fakeClock struct {
	mu      sync.Mutex
	now     time.Time
	pending []fakeTimer
	waits   chan time.Time
}

type fakeTimer struct {
	at time.Time
	ch chan time.Time
}

func newFakeClock(now time.Time) *fakeClock {
	return &fakeClock{now: now, waits: make(chan time.Time, 100)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	at := c.now.Add(d)
	if d <= 0 {
		ch <- c.now
	} else {
		c.pending = append(c.pending, fakeTimer{at: at, ch: ch})
	}
	c.waits <- at
	return ch
}

// Advance moves the clock to t and fires the timers due by then.
func (c *fakeClock) Advance(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
	kept := c.pending[:0]
	for _, p := range c.pending {
		if !p.at.After(t) {
			p.ch <- t
		} else {
			kept = append(kept, p)
		}
	}
	c.pending = kept
}

// SetBack corrects the wall clock to t, before now. No time passes: a real timer runs on the monotonic clock, so what was
// left of each pending one still is.
func (c *fakeClock) SetBack(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := t.Sub(c.now)
	c.now = t
	for i := range c.pending {
		c.pending[i].at = c.pending[i].at.Add(d)
	}
}

// configBox is a schedule the test changes.
type configBox struct {
	mu  sync.Mutex
	cfg ScheduleConfig
	err error
}

func (b *configBox) set(cfg ScheduleConfig) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cfg, b.err = cfg, nil
}

func (b *configBox) get(context.Context) (ScheduleConfig, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cfg, b.err
}

type schedFixture struct {
	clock  *fakeClock
	config *configBox
	ran    chan time.Time // the clock's time at each run
	sched  *Scheduler
	log    *syncBuffer
}

func newSchedFixture(t *testing.T, now time.Time, cfg ScheduleConfig, maxWait time.Duration) schedFixture {
	t.Helper()
	return newSchedFixtureWith(t, now, &configBox{cfg: cfg}, maxWait)
}

func newSchedFixtureWith(t *testing.T, now time.Time, box *configBox, maxWait time.Duration) schedFixture {
	t.Helper()
	f := schedFixture{clock: newFakeClock(now), config: box, ran: make(chan time.Time, 10), log: &syncBuffer{}}
	run := func(ctx context.Context) error {
		f.ran <- f.clock.Now()
		return ctx.Err()
	}
	f.sched = NewScheduler(f.config.get, run, SchedulerOptions{
		Clock: f.clock, MaxWait: maxWait, RetryWait: time.Minute, Logger: slog.New(slog.NewJSONHandler(f.log, nil)),
	})
	f.sched.Start()
	t.Cleanup(f.sched.Close)
	return f
}

// nextWait is the deadline of the scheduler's next wait.
func (f schedFixture) nextWait(t *testing.T) time.Time {
	t.Helper()
	select {
	case at := <-f.clock.waits:
		return at
	case <-time.After(5 * time.Second):
		t.Fatal("the scheduler doesn't wait")
		return time.Time{}
	}
}

func (f schedFixture) noWait(t *testing.T) {
	t.Helper()
	select {
	case at := <-f.clock.waits:
		t.Fatalf("the scheduler waits until %v", at)
	case <-time.After(50 * time.Millisecond):
	}
}

func (f schedFixture) mustRun(t *testing.T) time.Time {
	t.Helper()
	select {
	case at := <-f.ran:
		return at
	case <-time.After(5 * time.Second):
		t.Fatal("no run")
		return time.Time{}
	}
}

func (f schedFixture) noRun(t *testing.T) {
	t.Helper()
	select {
	case at := <-f.ran:
		t.Fatalf("a run at %v", at)
	case <-time.After(50 * time.Millisecond):
	}
}

// It fires at NextRun, once, then waits for the following run.
func TestSchedulerFiresAtNextRun(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, lj)
	f := newSchedFixture(t, now, ScheduleConfig{Enabled: true, IntervalHours: 6, Zone: lj}, 48*time.Hour)
	noon := time.Date(2026, 6, 10, 12, 0, 0, 0, lj)
	if at := f.nextWait(t); !at.Equal(noon) {
		t.Fatalf("waits until %v, want %v", at, noon)
	}
	f.clock.Advance(noon.Add(-time.Second))
	f.noRun(t)
	f.clock.Advance(noon)
	if at := f.mustRun(t); !at.Equal(noon) {
		t.Fatalf("ran at %v", at)
	}
	if at := f.nextWait(t); !at.Equal(noon.Add(6 * time.Hour)) {
		t.Fatalf("then waits until %v", at)
	}
	f.noRun(t)
}

// A long wait is cut into MaxWait pieces, rechecking the clock each time; the run still comes at NextRun.
func TestSchedulerRechecksTheClock(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, lj)
	f := newSchedFixture(t, now, ScheduleConfig{Enabled: true, IntervalHours: 24, Zone: lj}, time.Hour)
	if at := f.nextWait(t); !at.Equal(now.Add(time.Hour)) {
		t.Fatalf("waits until %v", at)
	}
	midnight := time.Date(2026, 6, 11, 0, 0, 0, 0, lj)
	f.clock.Advance(midnight.Add(-10 * time.Minute)) // a suspend: past the hour
	if at := f.nextWait(t); !at.Equal(midnight) {
		t.Fatalf("waits until %v, want the run time", at)
	}
	f.noRun(t)
	f.clock.Advance(midnight.Add(time.Minute)) // late: runs at once
	if at := f.mustRun(t); !at.Equal(midnight.Add(time.Minute)) {
		t.Fatalf("ran at %v", at)
	}
}

// ADR-0017: a clock that was ahead when the run was planned, then corrected, doesn't stop the scheduled syncs: the next
// recheck plans again, logs it, and the sync runs at the next scheduled time of the corrected clock.
func TestSchedulerPlansAgainAfterTheClockIsSetBack(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	ahead := time.Date(2026, 6, 12, 7, 30, 0, 0, lj)
	f := newSchedFixture(t, ahead, ScheduleConfig{Enabled: true, IntervalHours: 6, Zone: lj}, time.Hour)
	f.nextWait(t)
	now := time.Date(2026, 6, 10, 9, 15, 0, 0, lj)
	f.clock.SetBack(now)
	f.clock.Advance(now.Add(time.Hour)) // the recheck: 10:15
	if at, want := f.nextWait(t), now.Add(2*time.Hour); !at.Equal(want) {
		t.Fatalf("waits until %v, want the next recheck at %v", at, want)
	}
	log := f.log.String()
	for _, want := range []string{
		`"msg":"the clock was set back: planning the next sync again"`,
		`"msg":"next scheduled sync","at":"2026-06-10T12:00:00+02:00"`,
	} {
		if strings.Count(log, want) != 1 {
			t.Fatalf("want one %s in the log:\n%s", want, log)
		}
	}
	noon := time.Date(2026, 6, 10, 12, 0, 0, 0, lj)
	f.clock.Advance(now.Add(2 * time.Hour))
	if at := f.nextWait(t); !at.Equal(noon) {
		t.Fatalf("waits until %v, want %v", at, noon)
	}
	f.noRun(t)
	f.clock.Advance(noon)
	if at := f.mustRun(t); !at.Equal(noon) {
		t.Fatalf("ran at %v, want %v", at, noon)
	}
}

// A run that came while the clock was ahead doesn't hold up the runs of the corrected clock (ADR-0017), whether it was
// corrected while the next run was waited for or during the run itself.
func TestSchedulerRunsOnAfterARunWithTheClockAhead(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	slot := time.Date(2026, 6, 12, 12, 0, 0, 0, lj)
	now := time.Date(2026, 6, 10, 9, 15, 0, 0, lj)
	noon := time.Date(2026, 6, 10, 12, 0, 0, 0, lj)
	cfg := ScheduleConfig{Enabled: true, IntervalHours: 6, Zone: lj}
	t.Run("while waiting", func(t *testing.T) {
		f := newSchedFixture(t, slot.Add(-time.Minute), cfg, time.Hour)
		f.nextWait(t)
		f.clock.Advance(slot)
		f.mustRun(t)
		f.nextWait(t)
		f.clock.SetBack(now)
		f.clock.Advance(now.Add(time.Hour))
		if at, want := f.nextWait(t), now.Add(2*time.Hour); !at.Equal(want) {
			t.Fatalf("waits until %v, want %v", at, want)
		}
		f.clock.Advance(noon)
		if at := f.mustRun(t); !at.Equal(noon) {
			t.Fatalf("ran at %v, want %v", at, noon)
		}
	})
	t.Run("during the run", func(t *testing.T) {
		clock, ran := newFakeClock(slot.Add(-time.Minute)), make(chan time.Time, 10)
		first := true
		sched := NewScheduler(func(context.Context) (ScheduleConfig, error) { return cfg, nil }, func(context.Context) error {
			ran <- clock.Now()
			if first {
				clock.SetBack(now)
			}
			first = false
			return nil
		}, SchedulerOptions{Clock: clock, MaxWait: 48 * time.Hour})
		sched.Start()
		t.Cleanup(sched.Close)
		f := schedFixture{clock: clock, ran: ran}
		f.nextWait(t)
		clock.Advance(slot)
		f.mustRun(t)
		if at := f.nextWait(t); !at.Equal(noon) {
			t.Fatalf("waits until %v, want %v", at, noon)
		}
		clock.Advance(noon)
		if at := f.mustRun(t); !at.Equal(noon) {
			t.Fatalf("ran at %v, want %v", at, noon)
		}
	})
}

// A clock set back by less than an interval after a run (an NTP step) doesn't run the same scheduled time twice.
func TestSchedulerRunsAScheduledTimeOnce(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	noon := time.Date(2026, 6, 10, 12, 0, 0, 0, lj)
	for _, back := range []time.Duration{2 * time.Second, 5 * time.Hour} {
		t.Run(back.String(), func(t *testing.T) {
			f := newSchedFixture(t, noon.Add(-time.Minute), ScheduleConfig{Enabled: true, IntervalHours: 6, Zone: lj}, time.Hour)
			f.nextWait(t)
			f.clock.Advance(noon)
			f.mustRun(t)
			f.nextWait(t)
			f.clock.SetBack(noon.Add(-back))
			for now := noon.Add(-back); now.Before(noon.Add(5 * time.Hour)); {
				now = now.Add(time.Hour)
				f.clock.Advance(now)
				f.nextWait(t)
			}
			f.noRun(t)
			evening := noon.Add(6 * time.Hour)
			f.clock.Advance(evening)
			if at := f.mustRun(t); !at.Equal(evening) {
				t.Fatalf("ran at %v, want %v", at, evening)
			}
			if log := f.log.String(); strings.Contains(log, "set back") {
				t.Fatalf("planned again:\n%s", log)
			}
		})
	}
}

// Nor does one set back by a moment while the run is under way: the time that is next by the clock again just ran.
func TestSchedulerRunsAScheduledTimeOnceWhenSetBackDuringTheRun(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	noon := time.Date(2026, 6, 10, 12, 0, 0, 0, lj)
	clock, ran := newFakeClock(noon.Add(-time.Minute)), make(chan time.Time, 10)
	sched := NewScheduler(func(context.Context) (ScheduleConfig, error) {
		return ScheduleConfig{Enabled: true, IntervalHours: 6, Zone: lj}, nil
	}, func(context.Context) error {
		ran <- clock.Now()
		clock.SetBack(clock.Now().Add(-2 * time.Second))
		return nil
	}, SchedulerOptions{Clock: clock, MaxWait: 48 * time.Hour})
	sched.Start()
	t.Cleanup(sched.Close)
	f := schedFixture{clock: clock, ran: ran}
	f.nextWait(t)
	clock.Advance(noon)
	f.mustRun(t)
	if at, want := f.nextWait(t), noon.Add(6*time.Hour); !at.Equal(want) {
		t.Fatalf("waits until %v, want %v", at, want)
	}
	f.noRun(t)
}

// The longest gap a correction leaves (owner, 2026-12-23; ADR-0017): set back late in the wait to before the time that ran,
// the clock comes by it again, it is skipped, and the next one runs, under three intervals after the last.
func TestSchedulerRunsWithinThreeIntervalsOfACorrection(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	noon := time.Date(2026, 6, 10, 12, 0, 0, 0, lj)
	f := newSchedFixture(t, noon.Add(-time.Minute), ScheduleConfig{Enabled: true, IntervalHours: 6, Zone: lj}, time.Hour)
	f.nextWait(t)
	f.clock.Advance(noon)
	f.mustRun(t)
	f.nextWait(t)
	var passed time.Duration // since the run, by the monotonic clock
	advance := func(d time.Duration) {
		f.clock.Advance(f.clock.Now().Add(d))
		passed += d
	}
	for range 5 {
		advance(time.Hour)
		f.nextWait(t)
	}
	advance(59 * time.Minute) // 17:59
	f.clock.SetBack(time.Date(2026, 6, 10, 6, 1, 0, 0, lj))
	advance(time.Minute)
	f.nextWait(t)
	for f.clock.Now().Before(noon.Add(5 * time.Hour)) {
		advance(time.Hour)
		f.nextWait(t)
	}
	f.noRun(t)
	advance(noon.Add(6 * time.Hour).Sub(f.clock.Now()))
	if at, want := f.mustRun(t), noon.Add(6*time.Hour); !at.Equal(want) || passed >= 18*time.Hour {
		t.Fatalf("ran at %v, %v after the last run; want %v, under 18 h", at, passed, want)
	}
}

// Without a correction a recheck plans nothing again: one plan is logged per run, and the config isn't read again, so a
// read that fails then can't lose the run.
func TestSchedulerRecheckKeepsThePlan(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	now := time.Date(2026, 6, 10, 9, 15, 0, 0, lj)
	f := newSchedFixture(t, now, ScheduleConfig{Enabled: true, IntervalHours: 6, Zone: lj}, time.Hour)
	f.nextWait(t)
	f.config.mu.Lock()
	f.config.err = errors.New("database gone")
	f.config.mu.Unlock()
	for i := range 2 {
		f.clock.Advance(now.Add(time.Duration(i+1) * time.Hour))
		f.nextWait(t)
	}
	if log := f.log.String(); strings.Count(log, `"msg"`) != 1 {
		t.Fatalf("want one line, the plan:\n%s", log)
	}
	noon := time.Date(2026, 6, 10, 12, 0, 0, 0, lj)
	f.clock.Advance(noon)
	if at := f.mustRun(t); !at.Equal(noon) {
		t.Fatalf("ran at %v, want %v", at, noon)
	}
}

// Off, nothing runs and nothing waits but a Wake.
func TestSchedulerOff(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, lj)
	f := newSchedFixture(t, now, ScheduleConfig{Enabled: false, IntervalHours: 1, Zone: lj}, 48*time.Hour)
	f.noWait(t)
	f.clock.Advance(now.Add(72 * time.Hour))
	f.noRun(t)
}

// A schedule change and a zone change take effect at Wake, without a restart.
func TestSchedulerWakesOnChanges(t *testing.T) {
	lj, utc := zone(t, "Europe/Ljubljana"), zone(t, "UTC")
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, utc)
	f := newSchedFixture(t, now, ScheduleConfig{Enabled: false, IntervalHours: 24, Zone: utc}, 48*time.Hour)
	f.noWait(t)

	f.config.set(ScheduleConfig{Enabled: true, IntervalHours: 24, Zone: utc}) // switched on
	f.sched.Wake()
	if at, want := f.nextWait(t), time.Date(2026, 6, 11, 0, 0, 0, 0, utc); !at.Equal(want) {
		t.Fatalf("on: waits until %v, want %v", at, want)
	}
	f.config.set(ScheduleConfig{Enabled: true, IntervalHours: 24, Zone: lj}) // the zone changed
	f.sched.Wake()
	if at, want := f.nextWait(t), time.Date(2026, 6, 11, 0, 0, 0, 0, lj); !at.Equal(want) {
		t.Fatalf("new zone: waits until %v, want %v", at, want)
	}
	f.config.set(ScheduleConfig{Enabled: true, IntervalHours: 1, Zone: lj}) // the interval changed
	f.sched.Wake()
	if at, want := f.nextWait(t), time.Date(2026, 6, 10, 11, 0, 0, 0, utc); !at.Equal(want) {
		t.Fatalf("hourly: waits until %v, want %v", at, want)
	}
	f.config.set(ScheduleConfig{Enabled: false, IntervalHours: 1, Zone: lj}) // switched off
	f.sched.Wake()
	f.noWait(t)
	f.clock.Advance(now.Add(48 * time.Hour))
	f.noRun(t)
}

// A config that can't be read is read again after RetryWait; nothing runs meanwhile.
func TestSchedulerRetriesTheConfig(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, lj)
	f := newSchedFixtureWith(t, now, &configBox{err: errors.New("database gone")}, 48*time.Hour)
	if at := f.nextWait(t); !at.Equal(now.Add(time.Minute)) {
		t.Fatalf("waits until %v, want a minute", at)
	}
	f.config.set(ScheduleConfig{Enabled: true, IntervalHours: 1, Zone: lj})
	f.clock.Advance(now.Add(time.Minute))
	if at, want := f.nextWait(t), time.Date(2026, 6, 10, 11, 0, 0, 0, lj); !at.Equal(want) {
		t.Fatalf("waits until %v, want %v", at, want)
	}
	f.noRun(t)
}

// Close ends the loop, interrupting a run in progress, and a second Close only waits.
func TestSchedulerClose(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, lj)
	clock := newFakeClock(now)
	started := make(chan struct{})
	var runErr error
	sched := NewScheduler(func(context.Context) (ScheduleConfig, error) {
		return ScheduleConfig{Enabled: true, IntervalHours: 1, Zone: lj}, nil
	}, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		runErr = ctx.Err()
		return runErr
	}, SchedulerOptions{Clock: clock, MaxWait: 48 * time.Hour, Logger: slog.New(slog.DiscardHandler)})
	sched.Start()
	<-clock.waits
	clock.Advance(now.Add(time.Hour))
	<-started
	sched.Close()
	if !errors.Is(runErr, context.Canceled) {
		t.Fatalf("the run ended with %v, want it interrupted", runErr)
	}
	sched.Close()
	sched.Wake() // after Close: nothing
}

// Close before Start returns at once.
func TestSchedulerCloseUnstarted(_ *testing.T) {
	sched := NewScheduler(func(context.Context) (ScheduleConfig, error) { return ScheduleConfig{}, nil },
		func(context.Context) error { return nil }, SchedulerOptions{})
	sched.Close()
}

// Each plan is logged: the next run's time, or that the sync is off.
func TestSchedulerLogsItsPlan(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, lj)
	f := newSchedFixture(t, now, ScheduleConfig{Enabled: true, IntervalHours: 6, Zone: lj}, 48*time.Hour)
	f.nextWait(t)
	if log := f.log.String(); !strings.Contains(log, `"msg":"next scheduled sync","at":"2026-06-10T12:00:00+02:00"`) {
		t.Fatalf("log %s", log)
	}
	f.config.set(ScheduleConfig{Enabled: false, IntervalHours: 6, Zone: lj})
	f.sched.Wake()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(f.log.String(), `"msg":"scheduled syncs are off"`) {
		if time.Now().After(deadline) {
			t.Fatalf("log %s", f.log)
		}
		time.Sleep(time.Millisecond)
	}
}
