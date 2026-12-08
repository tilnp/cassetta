package lbsync

import (
	"context"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Run reads a sync; errs.ErrNotFound when there is none. Admin only.
func (s *Service) Run(ctx context.Context, id int64) (Run, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Run{}, fmt.Errorf("lbsync: %w", err)
	}
	r, err := s.store.SyncRun(ctx, id)
	if err != nil {
		return Run{}, err
	}
	return runOf(r), nil
}

// Runs lists the current account's latest syncs, newest first, at most limit; none before setup. Admin only.
func (s *Service) Runs(ctx context.Context, limit int) ([]Run, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return nil, fmt.Errorf("lbsync: %w", err)
	}
	acct, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return []Run{}, nil
	}
	if err != nil {
		return nil, err
	}
	stored, err := s.store.SyncRuns(ctx, acct.ID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Run, len(stored))
	for i, r := range stored {
		out[i] = runOf(r)
	}
	return out, nil
}
