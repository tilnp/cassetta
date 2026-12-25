package api

import (
	"context"
	"io"
	"time"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/backup"
)

// Restores replaces everything with an uploaded backup (ADR-0019); services/backup implements it.
type Restores interface {
	Start(ctx context.Context, body io.Reader, confirm backup.Confirmations) (backup.Restore, error)
	// Restore is the running restore or the last one.
	Restore(ctx context.Context) (backup.Restore, error)
}

func (s strictServer) StartRestore(ctx context.Context, req gen.StartRestoreRequestObject) (gen.StartRestoreResponseObject, error) {
	if s.restores == nil {
		return nil, errs.ErrUnavailable
	}
	r, err := s.restores.Start(ctx, req.Body, backup.Confirmations{
		Replace:          req.Params.ConfirmReplace != nil && *req.Params.ConfirmReplace,
		UsernameMismatch: req.Params.ConfirmUsernameMismatch != nil && *req.Params.ConfirmUsernameMismatch,
	})
	if err != nil {
		return nil, err
	}
	location := "/api/restore"
	return gen.StartRestore202JSONResponse{Body: restoreJSON(r), Headers: gen.StartRestore202ResponseHeaders{Location: &location}}, nil
}

func (s strictServer) GetRestore(ctx context.Context, _ gen.GetRestoreRequestObject) (gen.GetRestoreResponseObject, error) {
	if s.restores == nil {
		return nil, errs.ErrUnavailable
	}
	r, err := s.restores.Restore(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetRestore200JSONResponse(restoreJSON(r)), nil
}

// restoreErrors name the service's error classes in the API; an unknown class is internal.
var restoreErrors = map[string]gen.RestoreError{
	backup.ClassInvalidBackup:  gen.RestoreErrorInvalidBackup,
	backup.ClassTooLarge:       gen.RestoreErrorTooLarge,
	backup.ClassNotEnoughSpace: gen.RestoreErrorNotEnoughSpace,
	backup.ClassAccountChanged: gen.RestoreErrorAccountChanged,
	backup.ClassInterrupted:    gen.RestoreErrorInterrupted,
	backup.ClassInternal:       gen.RestoreErrorInternal,
}

// restoreJSON is a restore in the API's form.
func restoreJSON(r backup.Restore) gen.Restore {
	out := gen.Restore{
		Status: gen.RestoreStatus(r.Status), Total: r.Total, Listens: r.Listens,
		BackupTime: timeOrNull(r.BackupTime), StartedAt: timeOrNull(r.StartedAt), FinishedAt: timeOrNull(r.FinishedAt),
	}
	if r.Error != "" {
		e, ok := restoreErrors[r.Error]
		if !ok {
			e = gen.RestoreErrorInternal
		}
		out.Error = &e
	}
	return out
}

// timeOrNull is t in UTC, nil for the zero time.
func timeOrNull(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}
