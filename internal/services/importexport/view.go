package importexport

import (
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Status is an import's state.
type Status string

// The states of an import.
const (
	StatusQueued  Status = Status(persistence.ImportQueued)
	StatusRunning Status = Status(persistence.ImportRunning)
	StatusOK      Status = Status(persistence.ImportOK)
	StatusFailed  Status = Status(persistence.ImportFailed)
)

// Progress is what an import has done so far (ADR-0018).
type Progress struct {
	Listens  int64 // listen lines read
	Inserted int64 // new listens stored
	Rejected map[listen.Reason]int64
}

// Duplicates are the listens read that were already stored: Listens − Inserted − the rejected ones.
func (p Progress) Duplicates() int64 {
	d := p.Listens - p.Inserted
	for _, n := range p.Rejected {
		d -= n
	}
	return max(d, 0)
}

// Job is an import as its admin sees it.
type Job struct {
	ID         int64
	AccountID  int64
	Status     Status
	Bytes      int64 // the upload's size
	Total      int64 // the listen lines the verify pass counted; meaningful when Counted
	Counted    bool
	Progress   Progress
	Error      string // an error class (Class…); "" unless failed
	CreatedAt  time.Time
	FinishedAt time.Time // zero while it runs
}

// jobOf is the stored import as a Job.
func jobOf(j persistence.ImportJob) Job {
	return Job{
		ID: j.ID, AccountID: j.AccountID, Status: Status(j.Status), Bytes: j.Bytes, Total: j.Total, Counted: j.Counted,
		Progress: Progress{Listens: j.Listens, Inserted: j.Inserted, Rejected: j.Rejected},
		Error:    j.Error, CreatedAt: j.CreatedAt, FinishedAt: j.FinishedAt,
	}
}
