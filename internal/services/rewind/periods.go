package rewind

import (
	"context"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// Periods are the periods the caller may open and which of them have listens; none for a guest to whom no kind is open. Without an
// account or listens each kind has its newest available period only.
func (s *Service) Periods(ctx context.Context) ([]rewind.Offer, error) {
	return stats.Answer(ctx, s.results, func(ctx context.Context) ([]rewind.Offer, error) {
		v, err := s.period.RewindViewer(ctx)
		if err != nil {
			return nil, err
		}
		if len(v.Openings()) == 0 {
			return v.Offers(nil), nil
		}
		acct, err := s.store.CurrentAccount(ctx)
		if errors.Is(err, errs.ErrNotFound) { // before setup
			return v.Offers(nil), nil
		}
		if err != nil {
			return nil, fmt.Errorf("rewind: the current account: %w", err)
		}
		h, err := s.history(ctx, acct.ID)
		if err != nil {
			return nil, err
		}
		return v.Offers(h.Days), nil
	})
}
