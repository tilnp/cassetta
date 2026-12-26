package rewind

import (
	"context"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Warm reads what the newest available year, month and week and all time are made of into the cache, the history they share first (ADR-0033):
// it runs after a job that changed the statistics and at a start, so the first one to open Rewind doesn't wait. It is no
// caller's request, so no role applies; the same data serves the admin and guests. Before setup it does nothing. What is
// done when ctx ends stays.
func (s *Service) Warm(ctx context.Context) error {
	today, err := s.period.Today(ctx)
	if err != nil {
		return err
	}
	for _, kind := range []timeframe.Kind{timeframe.Year, timeframe.Month, timeframe.Week, timeframe.AllTime} {
		if _, err := s.data(ctx, rewind.Newest(kind, today), today); err != nil {
			return err
		}
	}
	return nil
}
