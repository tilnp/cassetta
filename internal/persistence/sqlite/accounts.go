package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// CreateAccount adds an account. A taken username, or a second current account, is errs.ErrConflict.
func (s *Store) CreateAccount(ctx context.Context, lbUsername string, current bool, now time.Time) (persistence.Account, error) {
	q, err := s.writer(ctx)
	if err != nil {
		return persistence.Account{}, err
	}
	id, err := q.CreateAccount(ctx, sqlcgen.CreateAccountParams{
		LbUsername: lbUsername, CreatedAt: now.Unix(), IsCurrent: boolInt(current),
	})
	if isUniqueViolation(err) {
		return persistence.Account{}, fmt.Errorf("sqlite: create account: %w", errs.ErrConflict)
	}
	if err != nil {
		return persistence.Account{}, fmt.Errorf("sqlite: create account: %w", err)
	}
	return persistence.Account{ID: id, LBUsername: lbUsername, CreatedAt: time.Unix(now.Unix(), 0), IsCurrent: current}, nil
}

// CurrentAccount is the current account; errs.ErrNotFound when there is none.
func (s *Store) CurrentAccount(ctx context.Context) (persistence.Account, error) {
	a, err := s.read.CurrentAccount(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.Account{}, fmt.Errorf("sqlite: current account: %w", errs.ErrNotFound)
	}
	if err != nil {
		return persistence.Account{}, fmt.Errorf("sqlite: current account: %w", err)
	}
	return persistence.Account{
		ID: a.ID, LBUsername: a.LbUsername, CreatedAt: time.Unix(a.CreatedAt, 0), IsCurrent: a.IsCurrent == 1,
	}, nil
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
