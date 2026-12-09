package lbsync

import (
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Mode is how a sync fetches.
type Mode = persistence.SyncMode

// Status is a run's state.
type Status = persistence.SyncStatus

// Request is a sync to run: its mode and, for a range sync, the listened_at range [From, To); nil when not given
// (the zero instant is a time given).
type Request struct {
	Mode     Mode
	From, To *time.Time
}

// Run is a sync as its admin sees it.
type Run struct {
	ID         int64
	AccountID  int64
	Mode       Mode
	Status     Status
	StartedAt  time.Time
	FinishedAt time.Time // zero while it runs; a skipped run finishes as it starts
	Fetched    int64
	Inserted   int64
	Updated    int64
	Vanished   int64
	Rejected   map[listen.Reason]int64
	Error      string // an error class (Class…); "" unless failed
	// A full sync that ended ok is reconciled with LB's listen-count, unless LB or the count failed then.
	Reconciled bool
	LBCount    int64
	LocalCount int64
	Mismatch   bool  // derived from the counts, never stored: fewer here than LB counts, past the threshold
	LBBehind   int64 // derived likewise: how far LB's count is below what is here (it lags); 0 when it isn't
}

// runOf is the stored run as a Run.
func runOf(r persistence.SyncRun) Run {
	run := Run{
		ID: r.ID, AccountID: r.AccountID, Mode: r.Mode, Status: r.Status, StartedAt: r.StartedAt,
		FinishedAt: r.FinishedAt, Fetched: r.Fetched, Inserted: r.Inserted, Updated: r.Updated, Vanished: r.Vanished,
		Rejected: r.Rejected, Error: r.Error,
	}
	if rec := r.Reconciliation; rec != nil {
		run.Reconciled, run.LBCount, run.LocalCount = true, rec.LBCount, rec.LocalCount
		run.Mismatch = mismatch(rec.LBCount, rec.LocalCount, total(r.Rejected))
		run.LBBehind = lbBehind(rec.LBCount, rec.LocalCount, total(r.Rejected))
	}
	return run
}
