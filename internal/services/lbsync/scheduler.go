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
	woken                 // Wake, or the time to read a failed config again
)

func (s *Scheduler) loop() {
	defer close(s.done)
	var last time.Time // when the last run was due: the next is after it, even if the wall clock goes back
	for {
		next, recheck := s.plan(last)
		switch s.wait(next, recheck) {
		case stopped:
			return
		case due:
			last = next
			if err := s.run(s.ctx); err != nil && s.ctx.Err() == nil {
				s.opts.Logger.WarnContext(s.ctx, "scheduled sync failed", "err", err.Error())
			}
		case woken:
		}
	}
}

// plan reads the config: the next run's time, or zero when the sync is off or the config can't be read (recheck
// is then how long until it is read again).
func (s *Scheduler) plan(last time.Time) (next time.Time, recheck time.Duration) {
	cfg, err := s.config(s.ctx)
	if err != nil {
		if s.ctx.Err() == nil {
			s.opts.Logger.WarnContext(s.ctx, "the sync schedule can't be read", "err", err.Error())
		}
		return time.Time{}, s.opts.RetryWait
	}
	if !cfg.Enabled || cfg.Zone == nil {
		s.opts.Logger.InfoContext(s.ctx, "scheduled syncs are off")
		return time.Time{}, 0
	}
	from := s.opts.Clock.Now()
	if from.Before(last) {
		from = last
	}
	next = NextRun(from, cfg.Zone, cfg.IntervalHours)
	s.opts.Logger.InfoContext(s.ctx, "next scheduled sync", "at", next)
	return next, 0
}

// wait waits until next is due (no run is planned when it is zero), reading the clock again at least every
// MaxWait; or until recheck has passed (when it is set) or a Wake: woken; or until Close.
func (s *Scheduler) wait(next time.Time, recheck time.Duration) waited {
	for {
		var timer <-chan time.Time
		switch {
		case !next.IsZero():
			d := next.Sub(s.opts.Clock.Now())
			if d <= 0 {
				return due
			}
			timer = s.opts.Clock.After(min(d, s.opts.MaxWait))
		case recheck > 0:
			timer = s.opts.Clock.After(recheck)
		}
		select {
		case <-s.ctx.Done():
			return stopped
		case <-s.wake:
			return woken
		case <-timer:
			if next.IsZero() {
				return woken
			}
		}
	}
}
