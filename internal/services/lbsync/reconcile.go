package lbsync

import (
	"context"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/persistence"
)

// mismatch is ADR-0017's reconciliation with LB's listen-count, one-sided (question 27): the stored and the rejected
// listens fall short of LB's count by more than max(5, 0.1 % of it). LB's count is cached and lags, so more here
// than it counts is lbBehind, never a mismatch.
func mismatch(lbCount, localCount, rejected int64) bool {
	d := lbCount - localCount - rejected
	return d > 5 && d > lbCount/1000 // d × 1000 > lbCount, without overflow for an absurd count
}

// lbBehind is how far LB's listen-count is below the stored and the rejected listens; 0 when it isn't.
func lbBehind(lbCount, localCount, rejected int64) int64 {
	if d := lbCount - localCount - rejected; d < 0 {
		return -d
	}
	return 0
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
// leaves the run ok and unreconciled (nil). A mismatch is logged with the counts as a warning, LB's count behind at
// info.
func (s *Service) reconcile(ctx context.Context, j *job) *persistence.Reconciliation {
	lb, err := s.lb.ListenCount(ctx, j.account.LBUsername)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "the sync is unreconciled: LB's listen-count failed", "run", j.id,
			"class", errorClass(err), "reason", lbclient.Reason(err))
		return nil
	}
	local, err := s.store.CountListens(ctx, j.account.ID)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "the sync is unreconciled: counting the listens failed", "run", j.id,
			"err", err.Error())
		return nil
	}
	rejected := total(j.counts.Rejected)
	if mismatch(lb, local, rejected) {
		s.opts.Logger.WarnContext(ctx, "sync reconciliation mismatch", "run", j.id, "lbCount", lb,
			"localCount", local, "rejected", rejected)
	} else if behind := lbBehind(lb, local, rejected); behind > 0 {
		s.opts.Logger.InfoContext(ctx, "sync reconciliation: LB's listen-count is behind", "run", j.id,
			"lbCount", lb, "localCount", local, "rejected", rejected, "lbBehind", behind)
	}
	return &persistence.Reconciliation{LBCount: lb, LocalCount: local}
}
