package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/period"
)

// ViewerService answers what the caller may use; services/period implements it.
type ViewerService interface {
	Viewer(ctx context.Context) (period.Viewer, error)
}

func (s strictServer) GetViewer(ctx context.Context, _ gen.GetViewerRequestObject) (gen.GetViewerResponseObject, error) {
	if s.viewer == nil {
		return nil, errs.ErrUnavailable
	}
	v, err := s.viewer.Viewer(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetViewer200JSONResponse{
		Timeframes: kindsOut(v.Timeframes), Heatmap: v.Heatmap, CustomRangeWholeMonths: v.CustomRangeWholeMonths,
		TopListLimit: v.TopListLimit, Today: date(v.Today),
	}, nil
}
