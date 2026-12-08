package persistence

import (
	"context"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// ImportStatus is an export import's status (import_jobs.status).
type ImportStatus string

// Import statuses. An import is created running; queued is in the schema for later use.
const (
	ImportQueued  ImportStatus = "queued"
	ImportRunning ImportStatus = "running"
	ImportOK      ImportStatus = "ok"
	ImportFailed  ImportStatus = "failed"
)

// ImportJob is an export import (import_jobs, ADR-0018).
type ImportJob struct {
	ID        int64
	AccountID int64
	Status    ImportStatus
	Bytes     int64 // the upload's size
	Total     int64 // the listens the verify pass counted; meaningful when Counted
	Counted   bool
	ImportProgress
	Error      string // an error class, never input or a library's text; "" unless failed
	CreatedAt  time.Time
	FinishedAt time.Time // zero while it runs
}

// ImportProgress is what an import has done so far: the report (ADR-0018). Duplicates are Listens − Inserted − the
// rejected, never stored.
type ImportProgress struct {
	Listens  int64 // listen lines read
	Inserted int64
	Rejected map[listen.Reason]int64 // per reason; nil when none
}

// ImportStore keeps the import jobs. Each call is one write or read of its own, never inside Writer.Write.
type ImportStore interface {
	// CreateImportJob records a running import of an upload of bytes bytes into the account.
	CreateImportJob(ctx context.Context, accountID, bytes int64, now time.Time) (int64, error)
	// SetImportTotal stores the listens the verify pass counted.
	SetImportTotal(ctx context.Context, id, total int64) error
	// UpdateImportProgress stores a running import's progress.
	UpdateImportProgress(ctx context.Context, id int64, p ImportProgress) error
	// FinishImportJob ends a running import with status ok or failed (with an error class) and its final progress;
	// errs.ErrNotFound when no running import has the id.
	FinishImportJob(ctx context.Context, id int64, status ImportStatus, errClass string, p ImportProgress, now time.Time) error
	// ImportJob reads an import; errs.ErrNotFound when there is none.
	ImportJob(ctx context.Context, id int64) (ImportJob, error)
	// FailInterruptedImports fails every import still queued or running with errClass (at startup: their process
	// is gone) and returns how many.
	FailInterruptedImports(ctx context.Context, errClass string, now time.Time) (int, error)
}
