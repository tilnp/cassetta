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
	tx, err := s.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // after a commit this does nothing
	t := &Tx{tx: tx, q: sqlcgen.New(&txStmts{tx: tx, stmts: map[string]*sql.Stmt{}})}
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

// finish is write for the short writes of a request, whose ctx bounds only the wait for the writer (ADR-0015): the pool's
// connection and SQLite's write lock, which another process may hold. Once the transaction has begun, it runs to its end,
// on the context fn gets. So an error means that nothing was stored, and a client is never told that a write failed that
// was committed as its wait ended. Not for long transactions: nothing could interrupt them.
func (s *Store) finish(ctx context.Context, fn func(context.Context, *Tx) error) error {
	// database/sql rolls a transaction back when the context it began with ends, so that one follows ctx only until then.
	tctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	detach := context.AfterFunc(ctx, cancel)
	defer detach()
	begun := false
	err := s.write(tctx, func(t *Tx) error {
		if begun = detach(); !begun {
			return ctx.Err() // it ended as the transaction began
		}
		return fn(tctx, t)
	})
	if err != nil && !begun && ctx.Err() != nil { // tctx says "canceled" also for a deadline
		return fmt.Errorf("sqlite: wait for the writer: %w", ctx.Err())
	}
	if !begun && isBusy(err) { // another process held the lock for all of busy_timeout
		return fmt.Errorf("%w: %w", errs.ErrUnavailable, err)
	}
	return err
}

// WriteShort is finish for the services (persistence.ShortWriter).
func (s *Store) WriteShort(ctx context.Context, fn func(context.Context, persistence.Tx) error) error {
	return s.finish(ctx, func(ctx context.Context, t *Tx) error { return fn(ctx, t) })
}

// DBGeneration reads db_generation from the read pool; 0 before the first bump of a database never seeded.
func (s *Store) DBGeneration(ctx context.Context) (int64, error) { return dbGeneration(ctx, s.read) }

func dbGeneration(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
	v, err := setting(ctx, q, persistence.SettingDBGeneration)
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

// txStmts runs a transaction's queries through statements it prepares once per query text, so a bulk write
// (a timezone rebuild calls one statement per listen) neither parses a statement per call nor keeps one per call:
// a statement prepared outside the transaction and called through tx.StmtContext would leave a copy in the
// transaction until it ends. database/sql closes these statements with the transaction.
type txStmts struct {
	tx    *sql.Tx
	stmts map[string]*sql.Stmt
}

func (d *txStmts) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	if st, ok := d.stmts[query]; ok {
		return st, nil
	}
	st, err := d.tx.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	d.stmts[query] = st
	return st, nil
}

func (d *txStmts) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	st, err := d.PrepareContext(ctx, query) //nolint:sqlclosecheck // cached; closed with the transaction
	if err != nil {
		return nil, err
	}
	return st.ExecContext(ctx, args...)
}

func (d *txStmts) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	st, err := d.PrepareContext(ctx, query) //nolint:sqlclosecheck // cached; closed with the transaction
	if err != nil {
		return nil, err
	}
	return st.QueryContext(ctx, args...)
}

func (d *txStmts) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	st, err := d.PrepareContext(ctx, query) //nolint:sqlclosecheck // cached; closed with the transaction
	if err != nil {
		return d.tx.QueryRowContext(ctx, query, args...) // fails the same way, inside the Row
	}
	return st.QueryRowContext(ctx, args...)
}
