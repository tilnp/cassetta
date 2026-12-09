package lbsync

import (
	"context"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// mismatch is ADR-0017's reconciliation: LB's listen-count against the stored and the rejected listens, off by
// more than max(5, 0.1 % of LB's count) either way.
func mismatch(lbCount, localCount, rejected int64) bool {
	d := lbCount - localCount - rejected
	if d < 0 {
		d = -d
	}
	return d > 5 && d > lbCount/1000 // d × 1000 > lbCount, without overflow for an absurd count
}

// total is the number of rejected listens.
func total(rejected map[listen.Reason]int64) int64 {
	var n int64
	for _, v := range rejected {
		n += v
	}
	return n
}

// reconcile reads LB's listen-count after a full sync's swap, and the account's listens (ADR-0017). Either failing
// leaves the run ok and unreconciled (nil). A mismatch is logged with the counts.
func (s *Service) reconcile(ctx context.Context, j *job) *persistence.Reconciliation {
	lb, err := s.lb.ListenCount(ctx, j.account.LBUsername)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "the sync is unreconciled: LB's listen-count failed", "run", j.id,
			"class", errorClass(err))
		return nil
	}
	local, err := s.store.CountListens(ctx, j.account.ID)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "the sync is unreconciled: counting the listens failed", "run", j.id,
			"err", err.Error())
		return nil
	}
	if rejected := total(j.counts.Rejected); mismatch(lb, local, rejected) {
		s.opts.Logger.WarnContext(ctx, "sync reconciliation mismatch", "run", j.id, "lbCount", lb,
			"localCount", local, "rejected", rejected)
	}
	return &persistence.Reconciliation{LBCount: lb, LocalCount: local}
}
