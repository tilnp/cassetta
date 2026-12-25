package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// errBadSyncRejected never quotes the stored value.
var errBadSyncRejected = errors.New("sqlite: sync_runs.rejected is not a JSON object of counts")

// CreateSyncRun records a run: running, or skipped and finished at once.
func (s *Store) CreateSyncRun(ctx context.Context, accountID int64, mode persistence.SyncMode, status persistence.SyncStatus,
	now time.Time,
) (int64, error) {
	var finished sql.NullInt64
	if status == persistence.SyncSkipped {
		finished = sql.NullInt64{Int64: now.Unix(), Valid: true}
	}
	id, err := s.writeQ.CreateSyncRun(ctx, sqlcgen.CreateSyncRunParams{
		AccountID: accountID, Mode: string(mode), Status: string(status), StartedAt: now.Unix(), FinishedAt: finished,
	})
	if err != nil {
		return 0, fmt.Errorf("sqlite: create sync run: %w", err)
	}
	return id, nil
}

// UpdateSyncProgress stores a running run's counts; a finished run keeps its own.
func (s *Store) UpdateSyncProgress(ctx context.Context, id int64, c persistence.SyncCounts) error {
	rejected, err := rejectedJSON(c.Rejected)
	if err != nil {
		return err
	}
	if err := s.writeQ.UpdateSyncProgress(ctx, sqlcgen.UpdateSyncProgressParams{
		Fetched: c.Fetched, Inserted: c.Inserted, Updated: c.Updated, Vanished: c.Vanished, Rejected: rejected, ID: id,
	}); err != nil {
		return fmt.Errorf("sqlite: update sync progress: %w", err)
	}
	return nil
}

// FinishSyncRun ends a running run; errs.ErrNotFound when no running run has the id.
func (s *Store) FinishSyncRun(ctx context.Context, id int64, status persistence.SyncStatus, errClass string,
	c persistence.SyncCounts, r *persistence.Reconciliation, now time.Time,
) error {
	rejected, err := rejectedJSON(c.Rejected)
	if err != nil {
		return err
	}
	p := sqlcgen.FinishSyncRunParams{
		Status: string(status), Error: nullString(errClass), Fetched: c.Fetched, Inserted: c.Inserted,
		Updated: c.Updated, Vanished: c.Vanished, Rejected: rejected,
		FinishedAt: sql.NullInt64{Int64: now.Unix(), Valid: true}, ID: id,
	}
	if r != nil {
		p.LbCount = sql.NullInt64{Int64: r.LBCount, Valid: true}
		p.LocalCount = sql.NullInt64{Int64: r.LocalCount, Valid: true}
	}
	n, err := s.writeQ.FinishSyncRun(ctx, p)
	if err != nil {
		return fmt.Errorf("sqlite: finish sync run: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("sqlite: finish sync run: no running run: %w", errs.ErrNotFound)
	}
	return nil
}

// AddSyncRun stores a run that has ended.
func (s *Store) AddSyncRun(ctx context.Context, r persistence.SyncRun) error {
	rejected, err := rejectedJSON(r.Rejected)
	if err != nil {
		return err
	}
	p := sqlcgen.AddSyncRunParams{
		AccountID: r.AccountID, Mode: string(r.Mode), Status: string(r.Status), StartedAt: r.StartedAt.Unix(),
		FinishedAt: sql.NullInt64{Int64: r.FinishedAt.Unix(), Valid: true}, Fetched: r.Fetched, Inserted: r.Inserted,
		Updated: r.Updated, Vanished: r.Vanished, Rejected: rejected, Error: nullString(r.Error),
	}
	if c := r.Reconciliation; c != nil {
		p.LbCount = sql.NullInt64{Int64: c.LBCount, Valid: true}
		p.LocalCount = sql.NullInt64{Int64: c.LocalCount, Valid: true}
	}
	if err := s.writeQ.AddSyncRun(ctx, p); err != nil {
		return s.writeError(fmt.Errorf("sqlite: add sync run: %w", err))
	}
	return nil
}

// SyncRun reads a run; errs.ErrNotFound when there is none.
func (s *Store) SyncRun(ctx context.Context, id int64) (persistence.SyncRun, error) {
	r, err := s.read.SyncRun(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.SyncRun{}, fmt.Errorf("sqlite: sync run: %w", errs.ErrNotFound)
	}
	if err != nil {
		return persistence.SyncRun{}, fmt.Errorf("sqlite: sync run: %w", err)
	}
	return syncRun(r)
}

// SyncRuns lists the account's latest runs, newest first.
func (s *Store) SyncRuns(ctx context.Context, accountID int64, limit int) ([]persistence.SyncRun, error) {
	rows, err := s.read.SyncRuns(ctx, sqlcgen.SyncRunsParams{AccountID: accountID, Limit: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("sqlite: sync runs: %w", err)
	}
	return syncRuns(rows)
}

func syncRuns(rows []sqlcgen.SyncRun) (out []persistence.SyncRun, err error) {
	out = make([]persistence.SyncRun, len(rows))
	for i, r := range rows {
		if out[i], err = syncRun(r); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// FailInterruptedSyncs fails every run still running.
func (s *Store) FailInterruptedSyncs(ctx context.Context, errClass string, now time.Time) (int, error) {
	n, err := s.writeQ.FailInterruptedSyncs(ctx, sqlcgen.FailInterruptedSyncsParams{
		Error: nullString(errClass), FinishedAt: sql.NullInt64{Int64: now.Unix(), Valid: true},
	})
	if err != nil {
		return 0, fmt.Errorf("sqlite: fail interrupted syncs: %w", err)
	}
	return int(n), nil
}

func syncRun(r sqlcgen.SyncRun) (persistence.SyncRun, error) {
	run := persistence.SyncRun{
		ID: r.ID, AccountID: r.AccountID, Mode: persistence.SyncMode(r.Mode), Status: persistence.SyncStatus(r.Status),
		StartedAt: time.Unix(r.StartedAt, 0), Error: r.Error.String,
		SyncCounts: persistence.SyncCounts{Fetched: r.Fetched, Inserted: r.Inserted, Updated: r.Updated, Vanished: r.Vanished},
	}
	if r.FinishedAt.Valid {
		run.FinishedAt = time.Unix(r.FinishedAt.Int64, 0)
	}
	if r.LbCount.Valid && r.LocalCount.Valid {
		run.Reconciliation = &persistence.Reconciliation{LBCount: r.LbCount.Int64, LocalCount: r.LocalCount.Int64}
	}
	if r.Rejected.Valid {
		if err := json.Unmarshal([]byte(r.Rejected.String), &run.Rejected); err != nil {
			return persistence.SyncRun{}, errBadSyncRejected
		}
	}
	return run, nil
}

// NewestCoveredListenedAt is the newest listened_at a sync of the account is known to have covered (see
// persistence.ListenReader); found is false when there is none.
func (s *Store) NewestCoveredListenedAt(ctx context.Context, accountID, now int64) (int64, bool, error) {
	ts, err := s.read.NewestCoveredListenedAt(ctx, sqlcgen.NewestCoveredListenedAtParams{AccountID: accountID, Now: now})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("sqlite: newest listen: %w", err)
	}
	return ts, true, nil
}

// CountListens is how many listens the account has.
func (s *Store) CountListens(ctx context.Context, accountID int64) (int64, error) {
	n, err := s.read.CountListens(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("sqlite: count listens: %w", err)
	}
	return n, nil
}
