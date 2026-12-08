package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// errBadRejected never quotes the stored value.
var errBadRejected = errors.New("sqlite: import_jobs.rejected is not a JSON object of counts")

// CreateImportJob records a running import.
func (s *Store) CreateImportJob(ctx context.Context, accountID, bytes int64, now time.Time) (int64, error) {
	id, err := s.writeQ.CreateImportJob(ctx, sqlcgen.CreateImportJobParams{AccountID: accountID, Bytes: bytes, CreatedAt: now.Unix()})
	if err != nil {
		return 0, fmt.Errorf("sqlite: create import job: %w", err)
	}
	return id, nil
}

// SetImportTotal stores the listens the verify pass counted.
func (s *Store) SetImportTotal(ctx context.Context, id, total int64) error {
	if err := s.writeQ.SetImportTotal(ctx, sqlcgen.SetImportTotalParams{Total: sql.NullInt64{Int64: total, Valid: true}, ID: id}); err != nil {
		return fmt.Errorf("sqlite: set import total: %w", err)
	}
	return nil
}

// UpdateImportProgress stores a running import's progress; a finished import keeps its report.
func (s *Store) UpdateImportProgress(ctx context.Context, id int64, p persistence.ImportProgress) error {
	rejected, err := rejectedJSON(p.Rejected)
	if err != nil {
		return err
	}
	if err := s.writeQ.UpdateImportProgress(ctx, sqlcgen.UpdateImportProgressParams{
		Listens: p.Listens, Inserted: p.Inserted, Rejected: rejected, ID: id,
	}); err != nil {
		return fmt.Errorf("sqlite: update import progress: %w", err)
	}
	return nil
}

// FinishImportJob ends a running import; errs.ErrNotFound when no running import has the id.
func (s *Store) FinishImportJob(ctx context.Context, id int64, status persistence.ImportStatus, errClass string,
	p persistence.ImportProgress, now time.Time,
) error {
	rejected, err := rejectedJSON(p.Rejected)
	if err != nil {
		return err
	}
	n, err := s.writeQ.FinishImportJob(ctx, sqlcgen.FinishImportJobParams{
		Status: string(status), Error: nullString(errClass), Listens: p.Listens, Inserted: p.Inserted,
		Rejected: rejected, FinishedAt: sql.NullInt64{Int64: now.Unix(), Valid: true}, ID: id,
	})
	if err != nil {
		return fmt.Errorf("sqlite: finish import job: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("sqlite: finish import job: no running import: %w", errs.ErrNotFound)
	}
	return nil
}

// ImportJob reads an import; errs.ErrNotFound when there is none.
func (s *Store) ImportJob(ctx context.Context, id int64) (persistence.ImportJob, error) {
	r, err := s.read.ImportJob(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return persistence.ImportJob{}, fmt.Errorf("sqlite: import job: %w", errs.ErrNotFound)
	}
	if err != nil {
		return persistence.ImportJob{}, fmt.Errorf("sqlite: import job: %w", err)
	}
	j := persistence.ImportJob{
		ID: r.ID, AccountID: r.AccountID, Status: persistence.ImportStatus(r.Status), Bytes: r.Bytes,
		Total: r.Total.Int64, Counted: r.Total.Valid, Error: r.Error.String, CreatedAt: time.Unix(r.CreatedAt, 0),
		ImportProgress: persistence.ImportProgress{Listens: r.Listens, Inserted: r.Inserted},
	}
	if r.FinishedAt.Valid {
		j.FinishedAt = time.Unix(r.FinishedAt.Int64, 0)
	}
	if r.Rejected.Valid {
		if err := json.Unmarshal([]byte(r.Rejected.String), &j.Rejected); err != nil {
			return persistence.ImportJob{}, errBadRejected
		}
	}
	return j, nil
}

// FailInterruptedImports fails every import still queued or running.
func (s *Store) FailInterruptedImports(ctx context.Context, errClass string, now time.Time) (int, error) {
	n, err := s.writeQ.FailInterruptedImports(ctx, sqlcgen.FailInterruptedImportsParams{
		Error: nullString(errClass), FinishedAt: sql.NullInt64{Int64: now.Unix(), Valid: true},
	})
	if err != nil {
		return 0, fmt.Errorf("sqlite: fail interrupted imports: %w", err)
	}
	return int(n), nil
}

// rejectedJSON stores the counts per reason as a JSON object (keys sorted), NULL when there are none.
func rejectedJSON(rejected map[listen.Reason]int64) (sql.NullString, error) {
	if len(rejected) == 0 {
		return sql.NullString{}, nil
	}
	b, err := json.Marshal(rejected)
	if err != nil {
		return sql.NullString{}, fmt.Errorf("sqlite: import rejections: %w", err)
	}
	return sql.NullString{String: string(b), Valid: true}, nil
}
