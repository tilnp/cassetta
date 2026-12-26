// Package timezone changes the configured timezone (ADR-0014): every listen's local_ts is rebuilt in one
// transaction under the global job lock (ADR-0017).
package timezone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Store is what a rebuild writes through.
type Store interface {
	persistence.Writer
	persistence.Maintainer
}

// Locker is the global job lock (joblock.Lock).
type Locker interface {
	TryAcquire() (release func() error, err error)
}

// Service changes the timezone.
type Service struct {
	store Store
	lock  Locker
	log   *slog.Logger

	mu     sync.Mutex
	status Status
	closed bool           // Close has begun: no new change starts
	jobs   sync.WaitGroup // a change's job; Add only under mu, while not closed
	kick   chan struct{}  // wakes EnsureRulesAtStartup's wait after a change

	onChange func()                      // see OnChange
	covers   func(context.Context) error // see ComputeCovers
	warm     func(context.Context) error // see WarmWith
	closing  context.Context             // ends when Close begins
	stop     context.CancelFunc
}

// NewService returns the timezone service.
func NewService(store Store, lock Locker, log *slog.Logger) *Service {
	closing, stop := context.WithCancel(context.Background())
	return &Service{
		store: store, lock: lock, log: log, status: Status{State: StateIdle}, kick: make(chan struct{}, 1),
		closing: closing, stop: stop,
	}
}

// invalidZone never quotes the name.
var invalidZone = &errs.ValidationError{Fields: []errs.FieldError{{Path: "/timezone", Rule: "ianaZone"}}}

// Set makes zone, an IANA name, the configured timezone: in one transaction every listen's local_ts is rebuilt with
// domain/time.LocalTS, the setting and the fingerprint of the zone's rules stored and db_generation bumped
// (ADR-0013), then the planner's statistics are refreshed (ADR-0003). It returns a *errs.ValidationError for a name
// that isn't a zone and errs.ErrBusy while another job holds the lock; a failure leaves the old zone, rules and
// values.
func (s *Service) Set(ctx context.Context, zone string) (err error) {
	loc, err := load(zone)
	if err != nil {
		return err
	}
	value, err := json.Marshal(zone)
	if err != nil {
		return fmt.Errorf("timezone: %w", err)
	}
	release, err := s.acquire()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return s.set(ctx, value, loc)
}

// set stores the zone (its JSON value) and rebuilds every local_ts for loc in one transaction, then refreshes the
// planner's statistics. The caller holds the job lock.
func (s *Service) set(ctx context.Context, value json.RawMessage, loc *time.Location) error {
	var changed int
	if err := s.store.Write(ctx, func(tx persistence.Tx) error {
		if err := tx.SetSetting(ctx, persistence.SettingTimezone, value); err != nil {
			return err
		}
		var err error
		changed, err = rebuild(ctx, tx, loc) // period boundaries move with the zone even where no listen changed
		return err
	}); err != nil {
		return fmt.Errorf("timezone: rebuild: %w", err)
	}
	s.log.InfoContext(ctx, "timezone rebuild", "listens", changed)
	s.afterRebuild(ctx)
	s.computeCovers(ctx)
	if s.onChange != nil {
		s.onChange()
	}
	return nil
}

// OnChange registers fn, called after each committed change of the zone: it wakes the sync scheduler, whose runs
// follow the zone (ADR-0017). Register it before the service is used.
func (s *Service) OnChange(fn func()) { s.onChange = fn }

// ComputeCovers registers fn (art.Service.Recompute), called after each committed change of the zone, under the job lock: a
// tie between covers goes to what was heard first in local time (ADR-0022). Close cancels it. Register it before the service
// is used. A rebuild at startup (EnsureRules) doesn't call it: the startup computes the covers itself.
func (s *Service) ComputeCovers(fn func(context.Context) error) { s.covers = fn }

// computeCovers calls the registered function. A failure is only logged, as a warning unless a shutdown cut it off: the zone is
// changed, and the next job or start computes the covers.
func (s *Service) computeCovers(ctx context.Context) {
	s.followUp(ctx, s.covers, "computing the covers after the timezone change failed")
}

// WarmWith registers fn, which reads the statistics that are opened first into the result cache (ADR-0033): the job of a committed change
// calls it last, once the job lock is free. Close cancels it, a failure is only logged. Register it before the service is used.
func (s *Service) WarmWith(fn func(context.Context) error) { s.warm = fn }

// followUp calls fn, if there is one, until Close begins, and logs its failure as msg.
func (s *Service) followUp(ctx context.Context, fn func(context.Context) error, msg string) {
	if fn == nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.closing, cancel)()
	if err := fn(ctx); err != nil {
		level := slog.LevelWarn
		if s.closing.Err() != nil { // not when it only took too long
			level = slog.LevelInfo
		}
		s.log.Log(ctx, level, msg, "err", err.Error())
	}
}

// EnsureRules makes every local_ts follow this binary's rules for the configured zone (ADR-0014). Under the job lock
// it compares the stored timezone_rules with domain/time.Fingerprint of the zone; when they are absent, don't decode
// or aren't Same, every local_ts is rebuilt, the new fingerprint stored and db_generation bumped in one transaction,
// then the planner's statistics are refreshed. Rules that are Same write nothing. It reports whether it rebuilt;
// errs.ErrBusy while another job holds the lock; an error for a stored zone that isn't one, which it never quotes.
// serve runs it at startup, before /readyz reports ready.
func (s *Service) EnsureRules(ctx context.Context) (rebuilt bool, err error) {
	release, err := s.acquire()
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, release()) }()
	var changed int
	var old, current domaintime.ZoneRules
	if err := s.store.Write(ctx, func(tx persistence.Tx) error {
		loc, err := storedZone(ctx, tx)
		if err != nil {
			return err
		}
		current = domaintime.Fingerprint(loc)
		v, err := tx.Setting(ctx, persistence.SettingTimezoneRules)
		switch {
		case errors.Is(err, errs.ErrNotFound):
		case err != nil:
			return err
		case json.Unmarshal(v, &old) == nil && old.Same(current):
			return nil
		}
		rebuilt = true
		changed, err = rebuild(ctx, tx, loc)
		return err
	}); err != nil {
		return false, fmt.Errorf("timezone: rules: %w", err)
	}
	if !rebuilt {
		return false, nil
	}
	s.log.InfoContext(ctx, "timezone rules changed, local_ts rebuilt", "listens", changed,
		"old_tzdata", old.TZData, "old_go", old.Go, "tzdata", current.TZData, "go", current.Go)
	s.afterRebuild(ctx)
	return true, nil
}

// EnsureRulesAtStartup runs EnsureRules until it succeeds or ctx ends, and returns nil or ctx's error. After the
// n-th failure (errs.ErrBusy while another job holds the lock, or a database error) it logs it and waits delay(n).
// A stored zone that isn't one is logged as an error naming the repair; it is retried too, so setting a valid zone
// makes the server ready without a restart.
func (s *Service) EnsureRulesAtStartup(ctx context.Context, delay func(failures int) time.Duration) error {
	for failures := 1; ; failures++ {
		_, err := s.EnsureRules(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, errStoredZone) { // waiting doesn't heal it: say what does
			s.log.ErrorContext(ctx, "the timezone setting is not an IANA zone: the server is not ready until it is set to one",
				"failures", failures)
		} else {
			s.log.WarnContext(ctx, "timezone rules check failed, retrying", "err", err.Error(),
				"busy", errors.Is(err, errs.ErrBusy), "failures", failures)
		}
		t := time.NewTimer(delay(failures))
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		case <-s.kick: // a timezone change finished: try again now
			t.Stop()
		}
	}
}

// StartupBackoff is EnsureRulesAtStartup's delay after the n-th failure: 1 s, doubling, at most a minute.
func StartupBackoff(failures int) time.Duration {
	if failures < 1 || failures > 7 {
		return time.Minute
	}
	return min(time.Second<<(failures-1), time.Minute)
}

// errStoredZone is a timezone setting that doesn't name a zone; it never quotes the value.
var errStoredZone = errors.New("the timezone setting is not an IANA zone")

// storedZone loads the zone of the timezone setting.
func storedZone(ctx context.Context, tx persistence.Tx) (*time.Location, error) {
	v, err := tx.Setting(ctx, persistence.SettingTimezone)
	if err != nil {
		return nil, fmt.Errorf("read the timezone setting: %w", err)
	}
	var zone string
	if json.Unmarshal(v, &zone) != nil {
		return nil, errStoredZone
	}
	loc, err := domaintime.LoadZone(zone)
	if err != nil {
		return nil, errStoredZone
	}
	return loc, nil
}

// rebuild rewrites every local_ts for loc, stores loc's fingerprint and marks the transaction stats-changing. It
// returns how many listens changed.
func rebuild(ctx context.Context, tx persistence.Tx, loc *time.Location) (int, error) {
	rules, err := json.Marshal(domaintime.Fingerprint(loc))
	if err != nil {
		return 0, err
	}
	changed, err := tx.RebuildLocalTS(ctx, func(ts int64) int64 { return domaintime.LocalTS(ts, loc) })
	if err != nil {
		return 0, err
	}
	if err := tx.SetSetting(ctx, persistence.SettingTimezoneRules, rules); err != nil {
		return 0, err
	}
	tx.StatsChanged()
	return changed, nil
}

// acquire takes the job lock; release wraps its error.
func (s *Service) acquire() (release func() error, err error) {
	unlock, err := s.lock.TryAcquire()
	if err != nil {
		return nil, fmt.Errorf("timezone: %w", err)
	}
	return func() error {
		if err := unlock(); err != nil {
			return fmt.Errorf("timezone: release the job lock: %w", err)
		}
		return nil
	}, nil
}

// afterRebuild refreshes the planner's statistics after a committed rebuild. A failure is logged: the rebuild is
// committed and correct; only the planner works from older statistics until the next refresh.
func (s *Service) afterRebuild(ctx context.Context) {
	if err := s.store.AfterBulkWrite(ctx, persistence.BulkTimezone); err != nil {
		s.log.WarnContext(ctx, "planner statistics not refreshed after the timezone rebuild", "err", err.Error())
	}
}

// load resolves an IANA zone name (domaintime.LoadZone).
func load(zone string) (*time.Location, error) {
	loc, err := domaintime.LoadZone(zone)
	if err != nil {
		return nil, invalidZone
	}
	return loc, nil
}
