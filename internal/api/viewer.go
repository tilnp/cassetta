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
	open := make([]gen.ViewerRewind, len(v.Rewind))
	for i, o := range v.Rewind {
		open[i].Kind = gen.RewindKind(o.Kind)
		if o.From != nil {
			from := o.From.String()
			open[i].From = &from
		}
	}
	return gen.GetViewer200JSONResponse{
		Timeframes: kindsOut[gen.TimeframeKind](v.Timeframes), Heatmap: v.Heatmap, CustomRangeWholeMonths: v.CustomRangeWholeMonths,
		TopListLimit: v.TopListLimit, Rewind: open, Today: date(v.Today),
	}, nil
}
