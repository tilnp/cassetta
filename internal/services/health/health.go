// Package health reports liveness and readiness (ADR-0021). Readiness checks the database and its migration
// version, never ListenBrainz: the stats work from the local database when ListenBrainz is down.
package health

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
)

// LastSync is the latest finished sync that wasn't skipped.
type LastSync struct {
	At time.Time
	OK bool
}

// Report is the readiness of the server.
type Report struct {
	Ready    bool
	LastSync *LastSync // nil before the first sync
}

// DefaultTimeout bounds one readiness check, well inside Docker's HEALTHCHECK timeout.
const DefaultTimeout = 2 * time.Second

// Service checks readiness.
type Service struct {
	store   persistence.HealthStore
	logger  *slog.Logger
	holds   atomic.Int64
	Timeout time.Duration
}

// NewService returns a Service. A nil logger discards the reasons for not being ready.
func NewService(store persistence.HealthStore, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{store: store, logger: logger, Timeout: DefaultTimeout}
}

var (
	errMigrationsNotCurrent = errors.New("database migration version differs from the binary's")
	errHeld                 = errors.New("a startup job is running")
)

// Hold keeps the server not ready until release is called: a startup job, such as the rebuild of local_ts after a
// change of the zone's rules (ADR-0014), must finish before /readyz reports ready. Calling release again does
// nothing.
func (s *Service) Hold() (release func()) {
	s.holds.Add(1)
	return sync.OnceFunc(func() { s.holds.Add(-1) })
}

// Ready reports whether no startup job holds readiness, the database answers and its migrations match the binary,
// and the latest finished sync that wasn't skipped: ListenBrainz's state never makes the server unready. The
// reason for a failure goes to the log only; the response says nothing but the status.
func (s *Service) Ready(ctx context.Context) Report {
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	if err := s.check(ctx); err != nil {
		s.logger.LogAttrs(ctx, slog.LevelWarn, "not ready", slog.String("err", err.Error()))
		return Report{Ready: false}
	}
	run, found, err := s.store.LastSync(ctx)
	if err != nil {
		s.logger.LogAttrs(ctx, slog.LevelWarn, "not ready", slog.String("err", err.Error()))
		return Report{Ready: false}
	}
	rep := Report{Ready: true}
	if found {
		rep.LastSync = &LastSync{At: run.FinishedAt, OK: run.Status == persistence.SyncOK}
	}
	return rep
}

func (s *Service) check(ctx context.Context) error {
	if s.holds.Load() > 0 {
		return errHeld
	}
	if err := s.store.Ping(ctx); err != nil {
		return err
	}
	ok, err := s.store.MigrationsCurrent(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errMigrationsNotCurrent
	}
	return nil
}
