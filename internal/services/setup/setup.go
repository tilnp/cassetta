// Package setup is the first-run setup (ADR-0015 amendment, ADR-0016): the admin names the ListenBrainz account.
package setup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/account"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Service runs the first-run setup.
type Service struct {
	store persistence.AccountStore
	now   func() time.Time
	log   *slog.Logger
}

// NewService returns a Service. A nil now is time.Now; a nil logger discards.
func NewService(store persistence.AccountStore, now func() time.Time, logger *slog.Logger) *Service {
	if now == nil {
		now = time.Now
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{store: store, now: now, log: logger}
}

// Complete reports whether setup is done: an account is current.
func (s *Service) Complete(ctx context.Context) (bool, error) {
	_, err := s.store.CurrentAccount(ctx)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, errs.ErrNotFound):
		return false, nil
	default:
		return false, fmt.Errorf("setup: status: %w", err)
	}
}

// Run makes lbUsername the current account. Admin only (errs.ErrUnauthorized); an invalid name is a
// *errs.ValidationError naming /lbUsername; errs.ErrConflict once an account is current. The store's partial unique
// index decides between concurrent setups: one succeeds, the others conflict. The log never names the account.
func (s *Service) Run(ctx context.Context, lbUsername string) (persistence.Account, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return persistence.Account{}, fmt.Errorf("setup: %w", err)
	}
	if rule := account.UsernameRule(lbUsername); rule != "" {
		return persistence.Account{}, &errs.ValidationError{Fields: []errs.FieldError{{Path: "/lbUsername", Rule: rule}}}
	}
	a, err := s.store.CreateAccount(ctx, lbUsername, true, s.now())
	if err != nil {
		return persistence.Account{}, fmt.Errorf("setup: %w", err)
	}
	s.log.InfoContext(ctx, "setup complete", slog.Int64("account", a.ID))
	return a, nil
}
