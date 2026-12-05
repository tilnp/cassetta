// Package health reports liveness and readiness (ADR-0021). Readiness checks the database and its migration
// version, never ListenBrainz: the stats work from the local database when ListenBrainz is down.
package health

import (
	"context"
	"errors"
	"log/slog"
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
	LastSync *LastSync // nil before the first sync (always nil until M6)
}

// DefaultTimeout bounds one readiness check, well inside Docker's HEALTHCHECK timeout.
const DefaultTimeout = 2 * time.Second

// Service checks readiness.
type Service struct {
	store   persistence.HealthStore
	logger  *slog.Logger
	Timeout time.Duration
}

// NewService returns a Service. A nil logger discards the reasons for not being ready.
func NewService(store persistence.HealthStore, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{store: store, logger: logger, Timeout: DefaultTimeout}
}

var errMigrationsNotCurrent = errors.New("database migration version differs from the binary's")

// Ready reports whether the database answers and its migrations match the binary. The reason for a failure goes to
// the log only; the response says nothing but the status.
func (s *Service) Ready(ctx context.Context) Report {
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	if err := s.check(ctx); err != nil {
		s.logger.LogAttrs(ctx, slog.LevelWarn, "not ready", slog.String("err", err.Error()))
		return Report{Ready: false}
	}
	return Report{Ready: true}
}

func (s *Service) check(ctx context.Context) error {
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
