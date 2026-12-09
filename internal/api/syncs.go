package api

import (
	"context"
	"strconv"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/services/lbsync"
)

// Syncer runs and reads ListenBrainz syncs (ADR-0017); services/lbsync implements it.
type Syncer interface {
	Start(ctx context.Context, req lbsync.Request) (lbsync.Run, error)
	Run(ctx context.Context, id int64) (lbsync.Run, error)
	Runs(ctx context.Context, limit int) ([]lbsync.Run, error)
}

// defaultSyncLimit is how many syncs GET /api/syncs lists without a limit (the spec's default).
const defaultSyncLimit = 20

func (s strictServer) StartSync(ctx context.Context, req gen.StartSyncRequestObject) (gen.StartSyncResponseObject, error) {
	if s.syncs == nil {
		return nil, errs.ErrUnavailable
	}
	run, err := s.syncs.Start(ctx, lbsync.Request{Mode: lbsync.Mode(req.Body.Mode), From: req.Body.From, To: req.Body.To})
	if err != nil {
		return nil, err
	}
	location := "/api/syncs/" + strconv.FormatInt(run.ID, 10)
	return gen.StartSync202JSONResponse{Body: syncRun(run), Headers: gen.StartSync202ResponseHeaders{Location: &location}}, nil
}

func (s strictServer) ListSyncs(ctx context.Context, req gen.ListSyncsRequestObject) (gen.ListSyncsResponseObject, error) {
	if s.syncs == nil {
		return nil, errs.ErrUnavailable
	}
	limit := defaultSyncLimit
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	runs, err := s.syncs.Runs(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := gen.SyncList{Syncs: make([]gen.SyncRun, len(runs))}
	for i, r := range runs {
		out.Syncs[i] = syncRun(r)
	}
	return gen.ListSyncs200JSONResponse(out), nil
}

func (s strictServer) GetSync(ctx context.Context, req gen.GetSyncRequestObject) (gen.GetSyncResponseObject, error) {
	if s.syncs == nil {
		return nil, errs.ErrUnavailable
	}
	run, err := s.syncs.Run(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetSync200JSONResponse(syncRun(run)), nil
}

// syncErrors name the service's error classes in the API; an unknown class is internal.
var syncErrors = map[string]gen.SyncError{
	lbsync.ClassUnreachable:   gen.SyncErrorUnreachable,
	lbsync.ClassRateLimited:   gen.SyncErrorRateLimited,
	lbsync.ClassUpstream:      gen.SyncErrorUpstream,
	lbsync.ClassUserNotFound:  gen.SyncErrorUserNotFound,
	lbsync.ClassVanishedGuard: gen.SyncErrorVanishedGuard,
	lbsync.ClassCountMismatch: gen.SyncErrorCountMismatch,
	lbsync.ClassInterrupted:   gen.SyncErrorInterrupted,
	lbsync.ClassInternal:      gen.SyncErrorInternal,
}

// syncRun is a sync in the API's form.
func syncRun(r lbsync.Run) gen.SyncRun {
	out := gen.SyncRun{
		Id: r.ID, Mode: gen.SyncRunMode(r.Mode), Status: gen.SyncRunStatus(r.Status), StartedAt: r.StartedAt.UTC(),
		Fetched: r.Fetched, Inserted: r.Inserted, Updated: r.Updated, Vanished: r.Vanished,
		Rejected: gen.Rejections{
			Malformed:            r.Rejected[listen.ReasonMalformed],
			MissingMsid:          r.Rejected[listen.ReasonMissingMSID],
			FractionalListenedAt: r.Rejected[listen.ReasonFractional],
			InvalidListenedAt:    r.Rejected[listen.ReasonInvalidListenedAt],
			BlankArtistName:      r.Rejected[listen.ReasonBlankArtist],
			BlankTrackName:       r.Rejected[listen.ReasonBlankTrack],
		},
	}
	if !r.FinishedAt.IsZero() {
		f := r.FinishedAt.UTC()
		out.FinishedAt = &f
	}
	if r.Error != "" {
		e, ok := syncErrors[r.Error]
		if !ok {
			e = gen.SyncErrorInternal
		}
		out.Error = &e
	}
	if r.Reconciled {
		out.Reconciliation = &gen.Reconciliation{
			LbCount: r.LBCount, LocalCount: r.LocalCount, Mismatch: r.Mismatch, LbBehind: r.LBBehind,
		}
	}
	return out
}
