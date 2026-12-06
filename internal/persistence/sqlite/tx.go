package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Tx is one write transaction (persistence.Tx).
type Tx struct {
	tx           *sql.Tx
	q            *sqlcgen.Queries
	statsChanged bool
}

// StatsChanged makes the commit bump db_generation once.
func (t *Tx) StatsChanged() { t.statsChanged = true }

// Write runs fn in one transaction on the writer (BEGIN IMMEDIATE, ADR-0003). It commits when fn returns nil,
// bumping db_generation first if fn called StatsChanged; it rolls back on an error or a panic.
func (s *Store) Write(ctx context.Context, fn func(persistence.Tx) error) error {
	return s.write(ctx, func(t *Tx) error { return fn(t) })
}

// write is Write for the store's own methods, which use the concrete Tx.
func (s *Store) write(ctx context.Context, fn func(*Tx) error) error {
	q, err := s.writer(ctx)
	if err != nil {
		return err
	}
	tx, err := s.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // after a commit this does nothing
	t := &Tx{tx: tx, q: q.WithTx(tx)}
	if err := fn(t); err != nil {
		return err
	}
	if t.statsChanged {
		if err := t.q.BumpGeneration(ctx); err != nil {
			return fmt.Errorf("sqlite: bump db_generation: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit: %w", err)
	}
	return nil
}

// DBGeneration reads db_generation from the read pool; 0 before the first bump of a database never seeded.
func (s *Store) DBGeneration(ctx context.Context) (int64, error) {
	v, err := setting(ctx, s.read, persistence.SettingDBGeneration)
	if errors.Is(err, errs.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	g, err := strconv.ParseInt(string(v), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("sqlite: db_generation is not an integer: %w", err)
	}
	return g, nil
}
