package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

func (s strictServer) GetTopArtists(context.Context, gen.GetTopArtistsRequestObject) (gen.GetTopArtistsResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) GetTopTracks(context.Context, gen.GetTopTracksRequestObject) (gen.GetTopTracksResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) GetTopReleases(context.Context, gen.GetTopReleasesRequestObject) (gen.GetTopReleasesResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) GetHeatmap(context.Context, gen.GetHeatmapRequestObject) (gen.GetHeatmapResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) GetTotals(context.Context, gen.GetTotalsRequestObject) (gen.GetTotalsResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) GetStreaks(context.Context, gen.GetStreaksRequestObject) (gen.GetStreaksResponseObject, error) {
	return nil, errs.ErrUnavailable
}
