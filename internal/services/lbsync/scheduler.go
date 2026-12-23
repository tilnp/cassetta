package lbsync

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// ScheduleConfig is what the scheduler reads before each wait: the sync schedule (settings) and the configured
// zone.
type ScheduleConfig struct {
	Enabled       bool
	IntervalHours int
	Zone          *time.Location
}

// Clock is the scheduler's time: the real one in production, a fake one in tests.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// SchedulerOptions configure the scheduler; zero values take the defaults.
type SchedulerOptions struct {
	Clock     Clock
	MaxWait   time.Duration // the longest wait before the clock is read again: a wall-clock change or a suspend
	RetryWait time.Duration // how long after a failed config read it is read again
	Logger    *slog.Logger
}

// Scheduler defaults.
const (
	DefaultMaxWait   = time.Hour
	DefaultRetryWait = time.Minute
)

// Scheduler runs the scheduled syncs (ADR-0017): at each NextRun of the configured schedule and zone, one at a
// time; Wake makes it read the config again (a schedule or zone change), so no restart is needed.
type Scheduler struct {
	config func(context.Context) (ScheduleConfig, error)
	run    func(context.Context) error
	opts   SchedulerOptions

	wake   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once     // Close
	mu     sync.Mutex    // started
	done   chan struct{} // closed when the loop has ended; nil before Start
}

// NewScheduler returns a scheduler that reads config and calls run (Service.RunScheduled). Start starts it.
func NewScheduler(config func(context.Context) (ScheduleConfig, error), run func(context.Context) error,
	opts SchedulerOptions,
) *Scheduler {
	if opts.Clock == nil {
		opts.Clock = realClock{}
	}
	if opts.MaxWait <= 0 {
		opts.MaxWait = DefaultMaxWait
	}
	if opts.RetryWait <= 0 {
		opts.RetryWait = DefaultRetryWait
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	ctx, cancel := context.WithCancel(context.Background()) //nolint:gosec // Close calls cancel
	return &Scheduler{config: config, run: run, opts: opts, wake: make(chan struct{}, 1), ctx: ctx, cancel: cancel}
}

// Start starts the scheduler's loop; after Close it does nothing.
func (s *Scheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil || s.ctx.Err() != nil {
		return
	}
	s.done = make(chan struct{})
	go s.loop()
}

// Wake makes the scheduler read its config again: the schedule or the zone changed.
func (s *Scheduler) Wake() {
	select {
	case s.wake <- struct{}{}:
	default: // a wake is pending already
	}
}

// Close ends the loop, interrupting a run in progress (its context is canceled), and waits for it.
func (s *Scheduler) Close() {
	s.once.Do(s.cancel)
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}

type waited int

const (
	stopped waited = iota // Close
	due                   // the planned run is due
	woken                 // Wake, the time to read a failed config again, or a clock that was set back
)

// plan is what the scheduler waits for.
type plan struct {
	next    time.Time      // the next run; zero when the sync is off or the config can't be read
	recheck time.Duration  // how long until a config that couldn't be read is read again
	cfg     ScheduleConfig // what next was planned from
}

func (s *Scheduler) loop() {
	defer close(s.done)
	var last time.Time // when the last run was due (see next)
	for {
		p := s.plan(last)
		switch s.wait(p, last) {
		case stopped:
			return
		case due:
			last = p.next
			if err := s.run(s.ctx); err != nil && s.ctx.Err() == nil {
				s.opts.Logger.WarnContext(s.ctx, "scheduled sync failed", "err", err.Error())
			}
		case woken:
		}
	}
}

// plan reads the config and plans the next run.
func (s *Scheduler) plan(last time.Time) plan {
	cfg, err := s.config(s.ctx)
	if err != nil {
		if s.ctx.Err() == nil {
			s.opts.Logger.WarnContext(s.ctx, "the sync schedule can't be read", "err", err.Error())
		}
		return plan{recheck: s.opts.RetryWait}
	}
	if !cfg.Enabled || cfg.Zone == nil {
		s.opts.Logger.InfoContext(s.ctx, "scheduled syncs are off")
		return plan{}
	}
	p := plan{next: s.next(cfg, last), cfg: cfg}
	s.opts.Logger.InfoContext(s.ctx, "next scheduled sync", "at", p.next)
	return p
}

// next is cfg's next run by the clock as it is now, skipping only the scheduled time that already ran (last): a clock
// set back by a moment doesn't run it twice, and one set back further, after a run while it was ahead, doesn't stop the
// syncs until it is there again.
func (s *Scheduler) next(cfg ScheduleConfig, last time.Time) time.Time {
	next := NextRun(s.opts.Clock.Now(), cfg.Zone, cfg.IntervalHours)
	if next.Equal(last) {
		return NextRun(last, cfg.Zone, cfg.IntervalHours)
	}
	return next
}

// wait waits until p.next is due (no run is planned when it is zero), reading the clock again at least every MaxWait;
// or until p.recheck has passed (when it is set), a Wake, or a clock that was set back, by which an earlier run is next:
// woken; or until Close.
func (s *Scheduler) wait(p plan, last time.Time) waited {
	for {
		var timer <-chan time.Time
		switch {
		case !p.next.IsZero():
			d := p.next.Sub(s.opts.Clock.Now())
			if d <= 0 {
				return due
			}
			timer = s.opts.Clock.After(min(d, s.opts.MaxWait))
		case p.recheck > 0:
			timer = s.opts.Clock.After(p.recheck)
		}
		select {
		case <-s.ctx.Done():
			return stopped
		case <-s.wake:
			return woken
		case <-timer:
			if p.next.IsZero() {
				return woken
			}
			// Compared with the planned time, not with an earlier reading of the clock: two time.Now compare by the
			// monotonic clock, which a correction doesn't move.
			if s.next(p.cfg, last).Before(p.next) {
				s.opts.Logger.InfoContext(s.ctx, "the clock was set back: planning the next sync again")
				return woken
			}
		}
	}
}
