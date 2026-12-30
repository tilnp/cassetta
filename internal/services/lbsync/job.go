package lbsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"runtime/debug"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Error classes of a failed sync (sync_runs.error): fixed names, never upstream text or personal data (ADR-0025).
const (
	ClassUnreachable   = "unreachable"    // LB could not be reached, after the retries
	ClassRateLimited   = "rate_limited"   // LB kept answering 429, after the retries
	ClassUpstream      = "upstream"       // LB answered a status or body it shouldn't
	ClassUserNotFound  = "user_not_found" // LB doesn't know the account's username
	ClassVanishedGuard = "vanished_guard" // a full or range sync would have removed too many listens: refused
	ClassCountMismatch = "count_mismatch" // a full sync's swap didn't store the listens fetched: rolled back
	ClassInterrupted   = "interrupted"    // the server stopped while it ran
	ClassInternal      = "internal"       // anything else: the server log has the detail
)

// errorClass names what made a sync fail.
func errorClass(err error) string {
	switch {
	case errors.Is(err, lbclient.ErrUserNotFound):
		return ClassUserNotFound
	case errors.Is(err, errVanishedGuard):
		return ClassVanishedGuard
	case errors.Is(err, errCountMismatch):
		return ClassCountMismatch
	case errors.Is(err, lbclient.ErrRateLimited):
		return ClassRateLimited
	case errors.Is(err, lbclient.ErrUnreachable):
		return ClassUnreachable
	case errors.Is(err, lbclient.ErrUpstream):
		return ClassUpstream
	case errors.Is(err, context.Canceled):
		return ClassInterrupted
	default:
		return ClassInternal
	}
}

// job is a running sync: its run, its account, what it fetches and what it has done.
type job struct {
	id      int64
	account persistence.Account
	mode    Mode
	window  lbclient.Window // a full or range sync's walk
	from    int64           // a full or range sync's listened_at range [from, to): what the swap replaces
	to      int64
	skipped []int64 // the seconds the walk couldn't fetch whole: their stored listens are kept
	copies  copies  // the malformed listens of those seconds whose identity reads
	started time.Time
	counts  persistence.SyncCounts
}

// newJob records a running sync of acct. A full sync's range is every listened_at; a range sync's is the
// request's, in whole seconds.
func (s *Service) newJob(ctx context.Context, acct persistence.Account, req Request) (*job, error) {
	j := &job{account: acct, mode: req.Mode, to: math.MaxInt64}
	if req.Mode == persistence.SyncRange {
		j.from, j.to = req.From.Unix(), req.To.Unix()
		j.window = lbclient.Window{Before: j.to, Since: j.from}
	}
	j.started = s.opts.Now()
	id, err := s.store.CreateSyncRun(ctx, acct.ID, req.Mode, persistence.SyncRunning, j.started)
	if err != nil {
		return nil, err
	}
	j.id = id
	return j, nil
}

// finishTimeout bounds storing a sync's outcome and, on its own, the follow-up step before it (see followUp): neither
// can use up the other's time.
const finishTimeout = 30 * time.Second

// warmTimeout bounds the warm-up after a sync: seconds at 1M listens, longer on a small machine.
const warmTimeout = 2 * time.Minute

// run runs a recorded sync and records its outcome: a failed full or range sync's staging cleared, the planner's
// statistics refreshed if listens changed, the names the sync queued recounted, the covers computed, a full sync
// reconciled, the counts, the status and the error class. Only storing the outcome outlives ctx: a shutdown cuts off what
// comes before it. It reports whether listens changed, so the totals are warmed once the job lock is released.
func (s *Service) run(ctx context.Context, j *job) (changed bool) {
	start := s.opts.Now()
	j.counts.Rejected = map[listen.Reason]int64{}
	err := s.runRecovered(ctx, j)
	status, class := persistence.SyncOK, ""
	if err != nil {
		status, class = persistence.SyncFailed, errorClass(err)
		if ctx.Err() != nil {
			class = ClassInterrupted // a shutdown cut off a request or a write, which may fail with an error of its own
		}
	}

	kind := persistence.BulkSync
	changed = j.counts.Inserted+j.counts.Updated > 0 // each page commits on its own
	if j.mode != persistence.SyncIncremental {
		// The swap is all or nothing; a refused swap's Vanished counts what it would have removed.
		kind, changed = persistence.BulkSwap, err == nil && j.counts.Inserted+j.counts.Updated+j.counts.Vanished > 0
		if err != nil { // CleanUp clears it at the next start otherwise
			s.followUp(ctx, j, "clearing the sync's staging failed", func(ctx context.Context) error {
				return s.store.ClearStaging(ctx, j.id)
			})
		}
	}
	if changed { // the listens are stored, whether this fails or not
		s.followUp(ctx, j, "statistics refresh after the sync failed", func(ctx context.Context) error {
			return s.store.AfterBulkWrite(ctx, kind)
		})
	}
	s.recount(ctx, j)
	s.covers(ctx, j)
	var rec *persistence.Reconciliation
	if err == nil && j.mode == persistence.SyncFull {
		rec = s.reconcile(ctx, j)
	}

	// The deadline starts here: what came before may have taken longer.
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.finishTimeout)
	defer cancel()
	if ferr := s.store.FinishSyncRun(bg, j.id, status, class, j.counts, rec, s.opts.Now()); ferr != nil {
		s.opts.Logger.ErrorContext(bg, "the sync's outcome was not stored", "run", j.id, "err", ferr.Error())
	}
	s.logOutcome(bg, j, status, class, err, s.opts.Now().Sub(start))
	return changed
}

// followUp runs a step between a sync and its outcome under a deadline of its own; a shutdown cancels it at once. The
// step failing doesn't change the outcome: it is logged as failed, a warning unless a shutdown cut it off.
func (s *Service) followUp(ctx context.Context, j *job, failed string, step func(context.Context) error) {
	sctx, cancel := context.WithTimeout(ctx, s.finishTimeout)
	defer cancel()
	if err := step(sctx); err != nil {
		s.logFollowUp(ctx, j, failed, err)
	}
}

// logFollowUp logs a step after the sync that failed: a warning unless a shutdown cut it off.
func (s *Service) logFollowUp(ctx context.Context, j *job, failed string, err error) {
	level := slog.LevelWarn
	if ctx.Err() != nil {
		level = slog.LevelInfo
	}
	s.opts.Logger.Log(ctx, level, failed, "run", j.id, "err", err.Error())
}

// recount recounts the names and compilation flags the sync queued, a failed one's stored pages too, and those of an
// earlier job that was cut off. It has no deadline, unlike the follow-up steps: one name can have hundreds of thousands
// of spellings (ADR-0018). A shutdown cancels it at once, and the next start does the rest. Its failure is logged as
// theirs is.
func (s *Service) recount(ctx context.Context, j *job) {
	if err := s.ingester.Recount(ctx); err != nil {
		s.logFollowUp(ctx, j, "recounting names after the sync failed", err)
	}
}

// covers computes which cover belongs to what (ADR-0022), after a failed sync too: it does nothing when no listen changed.
// Like the recount it has no deadline; a failure is logged, and the next job or start computes them.
func (s *Service) covers(ctx context.Context, j *job) {
	if s.opts.Covers == nil {
		return
	}
	if err := s.opts.Covers.Recompute(ctx); err != nil {
		s.logFollowUp(ctx, j, "computing the covers after the sync failed", err)
	}
}

// warm fills the result cache with what is opened first after a sync changed listens (ADR-0013, ADR-0033), once its outcome is
// stored and the job lock is free, so a cold read holds up neither. Close interrupts it, and after a shutdown
// it doesn't start: the cache ends with the process. A failure is logged; the pages compute it cold instead.
func (s *Service) warm(ctx context.Context, id int64) {
	if s.opts.Warmer == nil || ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, warmTimeout)
	defer cancel()
	if err := s.opts.Warmer.Warm(ctx); err != nil && !errors.Is(err, context.Canceled) { // Close: not a failure
		s.opts.Logger.WarnContext(ctx, "warming the statistics after the sync failed", "run", id, "err", err.Error())
	}
}

// errPanicked is a sync that panicked: a bug, failed as internal.
var errPanicked = errors.New("lbsync: the sync panicked")

// runRecovered is runMode with a panic turned into an error: no handler's recovery is above a job. The log names
// the panic value's type and the stack, never the value, which may quote a listen (ADR-0020).
func (s *Service) runRecovered(ctx context.Context, j *job) (err error) {
	defer func() {
		if v := recover(); v != nil {
			s.opts.Logger.ErrorContext(ctx, "the sync panicked", "run", j.id, "panic", fmt.Sprintf("%T", v),
				"stack", string(debug.Stack()))
			err = errPanicked
		}
	}()
	if j.mode == persistence.SyncIncremental {
		return s.incremental(ctx, j)
	}
	return s.staged(ctx, j)
}

// incremental fetches from now back to the newest listen a sync is known to have covered (none after now) minus the
// lookback, and stores each page through the ingest path as a sync's (ADR-0017): new listens are inserted,
// re-mapped ones updated and re-resolved. A failed run's pages don't move that bound: the next run fetches past them.
func (s *Service) incremental(ctx context.Context, j *job) error {
	var since int64
	newest, found, err := s.store.NewestCoveredListenedAt(ctx, j.account.ID, s.opts.Now().Unix())
	if err != nil {
		return err
	}
	if found {
		since = max(0, newest-int64(s.opts.Lookback/time.Second))
	}
	return s.lb.Walk(ctx, j.account.LBUsername, lbclient.Window{Since: since}, func(page []lbclient.Listen) error {
		s.logSkipped(ctx, j.id, page)
		batch := make([]listen.Raw, 0, len(page))
		for _, l := range page {
			j.counts.Fetched++
			if l.Malformed {
				j.counts.Rejected[listen.ReasonMalformed]++
				continue
			}
			batch = append(batch, l.Raw)
		}
		res, err := s.ingester.IngestBatch(ctx, j.account.ID, listen.OriginAPI, batch)
		if err != nil {
			return err
		}
		j.add(res.Inserted, res.Updated, res.Rejected)
		return s.store.UpdateSyncProgress(ctx, j.id, j.counts)
	})
}

// logSkipped logs a page's malformed listens in one line, if it has any: how many, and how many of them are only over
// the size limit. Never anything of theirs (ADR-0020).
func (s *Service) logSkipped(ctx context.Context, id int64, page []lbclient.Listen) {
	malformed, overLimit := 0, 0
	for _, l := range page {
		if l.Malformed {
			malformed++
		}
		if l.OverLimit {
			overLimit++
		}
	}
	if malformed > 0 {
		s.opts.Logger.WarnContext(ctx, "malformed listens skipped", "run", id, "malformed", malformed, "overLimit", overLimit)
	}
}

// add counts a batch's outcome.
func (j *job) add(inserted, updated int, rejected map[listen.Reason]int) {
	j.counts.Inserted += int64(inserted)
	j.counts.Updated += int64(updated)
	for r, n := range rejected {
		j.counts.Rejected[r] += int64(n)
	}
}

// logOutcome logs counts and the error class, never a listen or the username (ADR-0020). An internal or
// interrupted error's chain is logged: it comes from the context or the database, never from LB's answers; so is a
// count mismatch's, which holds only counts. A failed request to LB has the client's reason instead, in our own words,
// also when a shutdown made it interrupted: a transport error can quote what the server sent (ADR-0017).
func (s *Service) logOutcome(ctx context.Context, j *job, status persistence.SyncStatus, class string, err error, took time.Duration) {
	rejected := make([]any, 0, len(listen.Reasons))
	for _, r := range listen.Reasons {
		if n := j.counts.Rejected[r]; n > 0 {
			rejected = append(rejected, slog.Int64(string(r), n))
		}
	}
	attrs := []any{
		"run", j.id, "mode", string(j.mode), "status", string(status), "fetched", j.counts.Fetched,
		"inserted", j.counts.Inserted, "updated", j.counts.Updated, "vanished", j.counts.Vanished,
		slog.Group("rejected", rejected...), "ms", took.Milliseconds(),
	}
	switch class {
	case "":
		s.opts.Logger.InfoContext(ctx, "sync finished", attrs...)
	case ClassInternal, ClassCountMismatch: // a count mismatch is a bug: its error has the counts and nothing else
		s.opts.Logger.ErrorContext(ctx, "sync failed", append(attrs, "class", class, "err", fmt.Sprint(err))...)
	case ClassInterrupted:
		cause := lbclient.Reason(err) // set when a request failed just as the shutdown came
		if cause == "" {
			cause = fmt.Sprint(err)
		}
		s.opts.Logger.InfoContext(ctx, "sync failed", append(attrs, "class", class, "err", cause)...)
	case ClassUpstream:
		s.opts.Logger.WarnContext(ctx, "sync failed", append(attrs, "class", class, "reason", lbclient.Reason(err))...)
	default:
		s.opts.Logger.WarnContext(ctx, "sync failed", append(attrs, "class", class)...)
	}
}
