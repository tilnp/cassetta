package importexport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"runtime/debug"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbexport"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Error classes of a failed import (import_jobs.error): fixed names, never input or a library's text (ADR-0025).
const (
	ClassInvalidArchive   = "invalid_archive"    // corrupt, truncated, unsafe or nested (lbexport.ErrArchive)
	ClassTooLarge         = "too_large"          // over an uncompressed size limit
	ClassLineTooLong      = "line_too_long"      // a line over the length limit
	ClassTooManyMalformed = "too_many_malformed" // more malformed lines than MaxMalformed
	ClassInterrupted      = "interrupted"        // the server stopped while it ran
	ClassInternal         = "internal"           // anything else: the server log has the detail
)

var errTooManyMalformed = errors.New("importexport: more malformed lines than the limit")

// errorClass names what made an import fail.
func errorClass(err error) string {
	switch {
	case errors.Is(err, errTooManyMalformed):
		return ClassTooManyMalformed
	case errors.Is(err, lbexport.ErrLineTooLong):
		return ClassLineTooLong
	case errors.Is(err, lbexport.ErrTooLarge):
		return ClassTooLarge
	case errors.Is(err, lbexport.ErrArchive):
		return ClassInvalidArchive
	case errors.Is(err, context.Canceled):
		return ClassInterrupted
	default:
		return ClassInternal
	}
}

// job is a started import: its row, its account, the open upload and the job lock it holds.
type job struct {
	id      int64
	account int64
	file    *os.File
	archive *lbexport.Archive
	release func() error
}

// finishTimeout bounds storing an import's outcome and, on its own, the statistics refresh before it (see
// refreshStatistics): neither can use up the other's time.
const finishTimeout = 30 * time.Second

// run imports the archive (ADR-0018): a verify pass reads every line under every limit before anything is written,
// then the ingest pass stores the listens in batches through IngestBatch as an export, storing the progress after
// each. Then it refreshes the planner's statistics if anything was inserted, recounts the names the batches queued,
// computes the covers, records the outcome, deletes the upload and releases the job lock, whatever happened. A shutdown
// cuts off all but the last three. It reports whether listens were stored and the import wasn't interrupted, so the
// totals are warmed once the next upload is let in.
func (s *Service) run(ctx context.Context, j job) (stored bool) {
	start := s.opts.Now()
	report := persistence.ImportProgress{Rejected: map[listen.Reason]int64{}}
	err := s.importRecovered(ctx, j, &report)
	status, class := persistence.ImportOK, ""
	if err != nil {
		status, class = persistence.ImportFailed, errorClass(err)
		if class == ClassInternal && ctx.Err() != nil {
			// A shutdown stopped it: the write it cut off fails with an error of its own (an interrupted
			// statement, a finished transaction), not the context's.
			class = ClassInterrupted
		}
	}
	if report.Inserted > 0 {
		s.refreshStatistics(ctx, j.id)
	}
	s.recount(ctx, j.id)
	s.covers(ctx, j.id)

	// The deadline starts here: what came before may have taken longer.
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.finishTimeout)
	defer cancel()
	if ferr := s.store.FinishImportJob(bg, j.id, status, class, report, s.opts.Now()); ferr != nil {
		s.opts.Logger.ErrorContext(bg, "the import's outcome was not stored", "job", j.id, "err", ferr.Error())
	}
	s.endJob(bg, j)
	s.logOutcome(bg, j.id, status, class, err, report, s.opts.Now().Sub(start))
	return report.Inserted > 0 && ctx.Err() == nil
}

// refreshStatistics refreshes the planner's statistics after an import stored listens, under a deadline of its own; a
// shutdown cancels it at once. The listens are stored whether it fails or not: it is logged as failed, a warning unless
// a shutdown cut it off.
func (s *Service) refreshStatistics(ctx context.Context, id int64) {
	sctx, cancel := context.WithTimeout(ctx, s.finishTimeout)
	defer cancel()
	if err := s.store.AfterBulkWrite(sctx, persistence.BulkImport); err != nil {
		level := slog.LevelWarn
		if ctx.Err() != nil {
			level = slog.LevelInfo
		}
		s.opts.Logger.Log(ctx, level, "statistics refresh after the import failed", "job", id, "err", err.Error())
	}
}

// recount recounts the names and compilation flags the batches queued, those of a failed import too, and of an earlier
// job that was cut off. It has no deadline: a crafted export can give one name hundreds of thousands of spellings
// (ADR-0018). A shutdown cancels it at once, and the next start does the rest. The listens are stored whether it fails or
// not: it is logged as failed, a warning unless a shutdown cut it off.
func (s *Service) recount(ctx context.Context, id int64) {
	if err := s.ingester.Recount(ctx); err != nil {
		level := slog.LevelWarn
		if ctx.Err() != nil {
			level = slog.LevelInfo
		}
		s.opts.Logger.Log(ctx, level, "recounting names after the import failed", "job", id, "err", err.Error())
	}
}

// covers computes which cover belongs to what (ADR-0022), after a failed import too: it does nothing when no listen
// changed. Like the recount it has no deadline, a shutdown cancels it at once, and its failure is only logged: the next job
// or start computes them.
func (s *Service) covers(ctx context.Context, id int64) {
	if s.opts.Covers == nil {
		return
	}
	if err := s.opts.Covers.Recompute(ctx); err != nil {
		level := slog.LevelWarn
		if ctx.Err() != nil {
			level = slog.LevelInfo
		}
		s.opts.Logger.Log(ctx, level, "computing the covers after the import failed", "job", id, "err", err.Error())
	}
}

// warmTimeout bounds the warm-up of the all-time totals after an import.
const warmTimeout = 30 * time.Second

// warm fills the result cache with the all-time totals after an import stored listens (ADR-0013), once its outcome
// is stored, the job lock is free and the next upload is let in, so a cold totals query holds up none of them. Close
// cancels it, and after a shutdown it doesn't start: the cache ends with the process. A failure is logged; the
// dashboard computes them cold instead.
func (s *Service) warm(id int64) {
	if s.opts.Warmer == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), warmTimeout)
	defer cancel()
	select {
	case <-s.uploads.Closing():
		return
	default:
	}
	go func() { // Close interrupts it; the goroutine ends with the warm-up
		select {
		case <-s.uploads.Closing():
			cancel()
		case <-ctx.Done():
		}
	}()
	if err := s.opts.Warmer.WarmTotals(ctx); err != nil && !errors.Is(err, context.Canceled) { // Close: not a failure
		s.opts.Logger.WarnContext(ctx, "warming the all-time totals after the import failed", "job", id, "err",
			err.Error())
	}
}

// errPanicked is an import that panicked: a bug, failed as internal.
var errPanicked = errors.New("importexport: the import panicked")

// importRecovered is importArchive with a panic turned into an error: no HTTP handler's recovery is above the job,
// so a bug on some input fails that import (recorded, the upload deleted, the lock released) and not the server. The
// log names the panic value's type and the stack, never the value, which may quote the archive (ADR-0020).
func (s *Service) importRecovered(ctx context.Context, j job, report *persistence.ImportProgress) (err error) {
	defer func() {
		if v := recover(); v != nil {
			s.opts.Logger.ErrorContext(ctx, "the import panicked", "job", j.id, "panic", fmt.Sprintf("%T", v),
				"stack", string(debug.Stack()))
			err = errPanicked
		}
	}()
	return s.importArchive(ctx, j, report)
}

// importArchive runs the two passes.
func (s *Service) importArchive(ctx context.Context, j job, report *persistence.ImportProgress) error {
	total, err := s.verify(ctx, j)
	if err != nil {
		return err
	}
	if err := s.store.SetImportTotal(ctx, j.id, total); err != nil {
		return err
	}
	return s.ingest(ctx, j, report)
}

// verify walks every listen line and decodes it, writing nothing: every limit and the malformed-line cap hold for the
// whole archive before the first listen is stored. It returns the number of lines. The malformed ones it read are
// logged in one line: how many, and how many of them are only over the size limit, never anything of theirs (ADR-0020).
func (s *Service) verify(ctx context.Context, j job) (int64, error) {
	var total, malformed, overLimit int64
	err := j.archive.Walk(ctx, func(line []byte) error {
		total++
		if _, err := listen.DecodeLB(line); err != nil {
			if errors.Is(err, listen.ErrOverLimit) {
				overLimit++
			}
			if malformed++; malformed > s.opts.MaxMalformed {
				return errTooManyMalformed
			}
		}
		return nil
	})
	if malformed > 0 {
		s.opts.Logger.WarnContext(ctx, "malformed listens in the export", "job", j.id, "malformed", malformed,
			"overLimit", overLimit)
	}
	return total, err
}

// ingest walks the lines again and stores them in batches of at most BatchSize listens, a batch stored early once
// its listens hold about MaxBatchBytes decoded (memory stays bounded however long or dense the lines are); a
// malformed line is rejected under its reason. A line counts in report.Listens once its outcome is known: a
// malformed one at once, the others when their batch is stored.
func (s *Service) ingest(ctx context.Context, j job, report *persistence.ImportProgress) error {
	batch := make([]listen.Raw, 0, s.opts.BatchSize)
	batchBytes := 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		res, err := s.ingester.IngestBatch(ctx, j.account, listen.OriginExport, batch)
		if err != nil {
			return err
		}
		report.Listens += int64(len(batch)) // counted once their outcome is known: a lost batch holds no duplicates
		clear(batch)                        // the decoded listens are garbage now, not held by the slice's array
		batch, batchBytes = batch[:0], 0
		report.Inserted += int64(res.Inserted)
		for reason, n := range res.Rejected {
			report.Rejected[reason] += int64(n)
		}
		return s.store.UpdateImportProgress(ctx, j.id, *report)
	}
	err := j.archive.Walk(ctx, func(line []byte) error {
		raw, err := listen.DecodeLB(line)
		if errors.Is(err, listen.ErrMalformed) {
			report.Listens++
			report.Rejected[listen.ReasonMalformed]++
			return nil
		}
		if err != nil {
			return err
		}
		batch, batchBytes = append(batch, raw), batchBytes+decodedSize(line, raw)
		if len(batch) == s.opts.BatchSize || batchBytes >= s.opts.MaxBatchBytes {
			return flush()
		}
		return nil
	})
	if err != nil {
		return err
	}
	return flush()
}

// Sizes of the values a decoded listen holds one of per list element.
var (
	stringSize   = int(reflect.TypeFor[string]().Size())
	mbArtistSize = int(reflect.TypeFor[credits.MBArtist]().Size())
)

// decodedSize is about what a decoded listen holds: its line's bytes (the strings' contents) and a value per list
// element, which is many times the element's 2 or 3 bytes in the line when it is empty ("", or {},).
func decodedSize(line []byte, r listen.Raw) int {
	return len(line) + stringSize*(len(r.ArtistNames)+len(r.Mapping.ArtistMBIDs)) + mbArtistSize*len(r.Mapping.MBArtists)
}

// endJob closes and deletes the upload and releases the job lock.
func (s *Service) endJob(ctx context.Context, j job) {
	if err := j.file.Close(); err != nil {
		s.opts.Logger.WarnContext(ctx, "the upload was not closed cleanly", "job", j.id, "err", err.Error())
	}
	if err := os.Remove(j.file.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
		// The path is ours (TmpDir and a random name), not the client's; CleanUp removes it at the next start.
		s.opts.Logger.ErrorContext(ctx, "the upload was not deleted", "job", j.id, "err", err.Error())
	}
	if err := j.release(); err != nil {
		s.opts.Logger.WarnContext(ctx, "the job lock was not released cleanly", "job", j.id, "err", err.Error())
	}
}

// logOutcome logs counts and the error class, never a listen or a name (ADR-0020). An internal or interrupted
// error's chain is logged: it comes from the context, the database or the file system, never from the archive.
func (s *Service) logOutcome(ctx context.Context, id int64, status persistence.ImportStatus, class string, err error,
	report persistence.ImportProgress, took time.Duration,
) {
	rejected := make([]any, 0, len(listen.Reasons))
	for _, r := range listen.Reasons {
		if n := report.Rejected[r]; n > 0 {
			rejected = append(rejected, slog.Int64(string(r), n))
		}
	}
	attrs := []any{
		"job", id, "status", string(status), "listens", report.Listens, "inserted", report.Inserted,
		slog.Group("rejected", rejected...), "ms", took.Milliseconds(),
	}
	switch class {
	case "":
		s.opts.Logger.InfoContext(ctx, "import finished", attrs...)
	case ClassInternal:
		s.opts.Logger.ErrorContext(ctx, "import failed", append(attrs, "class", class, "err", fmt.Sprint(err))...)
	case ClassInterrupted: // the context's error, or the one of the write it cut off (the database's)
		s.opts.Logger.InfoContext(ctx, "import failed", append(attrs, "class", class, "err", fmt.Sprint(err))...)
	default:
		s.opts.Logger.InfoContext(ctx, "import failed", append(attrs, "class", class)...)
	}
}
