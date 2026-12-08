package api

import (
	"context"
	"io"
	"strconv"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/services/importexport"
)

// Importer imports ListenBrainz exports (ADR-0018); services/importexport implements it.
type Importer interface {
	Start(ctx context.Context, body io.Reader, confirmUsernameMismatch bool) (importexport.Job, error)
	Job(ctx context.Context, id int64) (importexport.Job, error)
}

func (s strictServer) StartImport(ctx context.Context, req gen.StartImportRequestObject) (gen.StartImportResponseObject, error) {
	if s.imports == nil {
		return nil, errs.ErrUnavailable
	}
	confirm := req.Params.ConfirmUsernameMismatch != nil && *req.Params.ConfirmUsernameMismatch
	j, err := s.imports.Start(ctx, req.Body, confirm)
	if err != nil {
		return nil, err
	}
	location := "/api/imports/" + strconv.FormatInt(j.ID, 10)
	return gen.StartImport202JSONResponse{Body: importJob(j), Headers: gen.StartImport202ResponseHeaders{Location: &location}}, nil
}

func (s strictServer) GetImport(ctx context.Context, req gen.GetImportRequestObject) (gen.GetImportResponseObject, error) {
	if s.imports == nil {
		return nil, errs.ErrUnavailable
	}
	j, err := s.imports.Job(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetImport200JSONResponse(importJob(j)), nil
}

// importErrors name the service's error classes in the API; an unknown class is internal.
var importErrors = map[string]gen.ImportError{
	importexport.ClassInvalidArchive:   gen.ImportErrorInvalidArchive,
	importexport.ClassTooLarge:         gen.ImportErrorTooLarge,
	importexport.ClassLineTooLong:      gen.ImportErrorLineTooLong,
	importexport.ClassTooManyMalformed: gen.ImportErrorTooManyMalformed,
	importexport.ClassInterrupted:      gen.ImportErrorInterrupted,
	importexport.ClassInternal:         gen.ImportErrorInternal,
}

// importJob is an import in the API's form.
func importJob(j importexport.Job) gen.ImportJob {
	p := j.Progress
	out := gen.ImportJob{
		Id: j.ID, Status: gen.ImportJobStatus(j.Status), Bytes: j.Bytes, Listens: p.Listens, Inserted: p.Inserted,
		Duplicates: p.Duplicates(), CreatedAt: j.CreatedAt.UTC(),
		Rejected: gen.Rejections{
			Malformed:            p.Rejected[listen.ReasonMalformed],
			MissingMsid:          p.Rejected[listen.ReasonMissingMSID],
			FractionalListenedAt: p.Rejected[listen.ReasonFractional],
			InvalidListenedAt:    p.Rejected[listen.ReasonInvalidListenedAt],
			BlankArtistName:      p.Rejected[listen.ReasonBlankArtist],
			BlankTrackName:       p.Rejected[listen.ReasonBlankTrack],
		},
	}
	if j.Counted {
		out.Total = &j.Total
	}
	if j.Error != "" {
		e, ok := importErrors[j.Error]
		if !ok {
			e = gen.ImportErrorInternal
		}
		out.Error = &e
	}
	if !j.FinishedAt.IsZero() {
		f := j.FinishedAt.UTC()
		out.FinishedAt = &f
	}
	return out
}
