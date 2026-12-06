package persistence

import (
	"context"
	"time"
)

// Account is a ListenBrainz account (ADR-0016): the only place the LB username lives.
type Account struct {
	ID         int64
	LBUsername string
	CreatedAt  time.Time
	IsCurrent  bool
}

// AccountStore creates and finds accounts.
type AccountStore interface {
	// CreateAccount adds an account; errs.ErrConflict when the username exists, or when current is set and
	// another account is current.
	CreateAccount(ctx context.Context, lbUsername string, current bool, now time.Time) (Account, error)
	// CurrentAccount is the current account; errs.ErrNotFound before setup.
	CurrentAccount(ctx context.Context) (Account, error)
}
