package persistence

import (
	"context"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// SyncMode is how a sync fetches (sync_runs.mode, ADR-0017).
type SyncMode string

// Sync modes.
const (
	SyncIncremental SyncMode = "incremental" // back to the newest stored listen minus the lookback, upserted
	SyncFull        SyncMode = "full"        // everything, staged and swapped in
	SyncRange       SyncMode = "range"       // a time range, staged and swapped in
)

// SyncStatus is a sync run's state (sync_runs.status).
type SyncStatus string

// Sync statuses. A run is created running, or skipped when the job lock was taken (a scheduled run).
const (
	SyncRunning SyncStatus = "running"
	SyncOK      SyncStatus = "ok"
	SyncFailed  SyncStatus = "failed"
	SyncSkipped SyncStatus = "skipped"
)

// SyncCounts are what a run has done so far.
type SyncCounts struct {
	Fetched  int64 // distinct listens LB sent
	Inserted int64
	Updated  int64 // stored listens whose LB mapping changed, re-resolved
	Vanished int64 // stored listens LB no longer has: removed by a swap, or the count the guard refused
	Rejected map[listen.Reason]int64
}

// Reconciliation is a full sync's check against LB's listen-count (ADR-0006).
type Reconciliation struct {
	LBCount    int64 // LB's listen-count, read after the swap
	LocalCount int64 // the account's listens after the swap
}

// SyncRun is a sync (sync_runs).
type SyncRun struct {
	ID         int64
	AccountID  int64
	Mode       SyncMode
	Status     SyncStatus
	StartedAt  time.Time
	FinishedAt time.Time // zero while it runs
	SyncCounts
	Reconciliation *Reconciliation // nil unless a full sync reconciled
	Error          string          // an error class when failed, never upstream text or personal data
}

// SyncStore keeps the sync runs. Each call is one write or read of its own, never inside Writer.Write.
type SyncStore interface {
	// CreateSyncRun records a run of the account: running, or skipped (finished at once).
	CreateSyncRun(ctx context.Context, accountID int64, mode SyncMode, status SyncStatus, now time.Time) (int64, error)
	// UpdateSyncProgress stores a running run's counts.
	UpdateSyncProgress(ctx context.Context, id int64, c SyncCounts) error
	// FinishSyncRun ends a running run with status ok or failed (with an error class), its counts and, for a full
	// sync, its reconciliation (nil: none); errs.ErrNotFound when no running run has the id.
	FinishSyncRun(ctx context.Context, id int64, status SyncStatus, errClass string, c SyncCounts, r *Reconciliation, now time.Time) error
	// SyncRun reads a run; errs.ErrNotFound when there is none.
	SyncRun(ctx context.Context, id int64) (SyncRun, error)
	// SyncRuns lists the account's latest runs, newest first, at most limit.
	SyncRuns(ctx context.Context, accountID int64, limit int) ([]SyncRun, error)
	// LastSync is the latest finished run that wasn't skipped, of any account (ADR-0021); found is false before
	// the first.
	LastSync(ctx context.Context) (r SyncRun, found bool, err error)
	// FailInterruptedSyncs fails every run still running with errClass (at startup: their process is gone) and
	// returns how many.
	FailInterruptedSyncs(ctx context.Context, errClass string, now time.Time) (int, error)
}
