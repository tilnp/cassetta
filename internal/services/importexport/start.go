package importexport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/account"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/lbexport"
	"github.com/tilnp/cassetta/internal/persistence"
)

var (
	// errBadArchive is a zip this reader refuses: malformed, truncated, unsafe or unsupported.
	errBadArchive = &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "archive"}}}
	// errNotExport is a zip that is no ListenBrainz export: no user.json naming a valid username, within its limit.
	errNotExport = &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "export"}}}
	// errUsernameMismatch is an export of another ListenBrainz user, uploaded without the confirmation: a problem
	// type of its own, which the client answers by uploading it again with confirmUsernameMismatch (ADR-0006).
	errUsernameMismatch = &errs.ValidationError{
		Type:   errs.ProblemUsernameMismatch,
		Fields: []errs.FieldError{{Path: "confirmUsernameMismatch", Rule: "usernameMismatch"}},
	}
)

// Start imports the export uploaded in body (ADR-0018). Admin only (errs.ErrUnauthorized). In this order, before
// the job starts, each refusal leaving nothing behind: errs.ErrUnavailable once Close has begun; errs.ErrBusy while
// another upload is received or its import runs (the upload guard: one at a time), before the body is read;
// errs.ErrConflict without a current account; *errs.RateLimitedError past the upload rate limit, which every upload
// that is read counts (ADR-0020); then the upload is streamed to a temp file (see receive); then the archive's
// structure is checked (a 400 "archive"), and its user.json (a 400 "export"); an export of another ListenBrainz
// user than the account's needs confirmUsernameMismatch (else a 400 of the problem type username-mismatch naming
// it, ADR-0006, ADR-0016). Only then is the global job lock taken, so a slow upload blocks no sync: while another
// job holds it, Start waits up to LockWait (see acquire); errs.ErrBusy if it still runs then, and the upload's
// rate-limit token is given back. Under the lock the account must still be the one the upload was checked against
// (else errs.ErrConflict). Then the import is recorded as running and Start returns it, while the job (see run) imports
// it in the background, without ctx's cancellation but with its values. The job holds the job lock and the upload
// guard until it has ended.
func (s *Service) Start(ctx context.Context, body io.Reader, confirmUsernameMismatch bool) (Job, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Job{}, fmt.Errorf("importexport: %w", err)
	}
	if err := s.begin(); err != nil {
		return Job{}, err
	}
	started := false
	defer func() {
		if !started {
			s.end()
		}
	}()
	acct, err := s.currentAccount(ctx)
	if err != nil {
		return Job{}, err
	}
	if wait := s.uploads.Take(); wait > 0 {
		return Job{}, &errs.RateLimitedError{RetryAfter: wait}
	}
	file, size, err := s.receive(ctx, body)
	if err != nil {
		return Job{}, err
	}
	defer func() {
		if !started {
			_ = file.Close()
			_ = os.Remove(file.Name())
		}
	}()
	archive, err := lbexport.Open(file, size, s.opts.Limits)
	if err != nil {
		return Job{}, openError(err)
	}
	username, err := archive.Username()
	if err != nil {
		return Job{}, userError(err)
	}
	if !confirmUsernameMismatch && !account.SameUser(username, acct.LBUsername) {
		return Job{}, errUsernameMismatch
	}
	release, err := s.acquire(ctx)
	if errors.Is(err, errs.ErrBusy) {
		s.uploads.Refund() // the upload was fine, only the timing was not: the client sends it again
	}
	if err != nil {
		return Job{}, err
	}
	defer func() {
		if !started {
			_ = release() // nothing ran under it
		}
	}()
	// A user change runs under the job lock: the account may have changed while the upload was received.
	if cur, err := s.currentAccount(ctx); err != nil {
		return Job{}, err
	} else if cur.ID != acct.ID || cur.LBUsername != acct.LBUsername {
		return Job{}, fmt.Errorf("importexport: the account changed during the upload: %w", errs.ErrConflict)
	}
	now := s.opts.Now()
	id, err := s.store.CreateImportJob(ctx, acct.ID, size, now)
	if err != nil {
		return Job{}, err
	}
	jctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.setRunning(id, cancel)
	started = true
	s.opts.Logger.InfoContext(ctx, "import started", "job", id, "bytes", size)
	go func() {
		defer s.jobs.Done() // last: Wait and Close cover the warm-up too
		stored := func() bool {
			defer s.free() // the next upload may start once the job has ended
			defer s.clearRunning(id)
			defer cancel()
			return s.run(jctx, job{id: id, account: acct.ID, file: file, archive: archive, release: release})
		}()
		if stored {
			s.warm(id)
		}
	}()
	return Job{ID: id, AccountID: acct.ID, Status: StatusRunning, Bytes: size, CreatedAt: time.Unix(now.Unix(), 0)}, nil
}

// lockPoll is how often acquire tries the job lock again.
const lockPoll = 100 * time.Millisecond

// acquire takes the job lock, waiting up to LockWait while another job holds it: then errs.ErrBusy. A client that
// goes away ends the wait with ctx's error, and Close with errs.ErrUnavailable.
func (s *Service) acquire(ctx context.Context) (func() error, error) {
	timeout := time.NewTimer(s.opts.LockWait)
	defer timeout.Stop()
	poll := time.NewTicker(lockPoll)
	defer poll.Stop()
	for {
		release, err := s.lock.TryAcquire()
		if !errors.Is(err, errs.ErrBusy) {
			if err != nil {
				return nil, fmt.Errorf("importexport: %w", err)
			}
			return release, nil
		}
		select {
		case <-poll.C:
		case <-timeout.C:
			return nil, fmt.Errorf("importexport: the job lock stayed busy: %w", err)
		case <-ctx.Done():
			return nil, fmt.Errorf("importexport: waiting for the job lock: %w", ctx.Err())
		case <-s.quit:
			return nil, fmt.Errorf("importexport: shutting down: %w", errs.ErrUnavailable)
		}
	}
}

// currentAccount is the account an import goes to; without one (before setup), errs.ErrConflict.
func (s *Service) currentAccount(ctx context.Context) (persistence.Account, error) {
	acct, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return persistence.Account{}, fmt.Errorf("importexport: no current account: %w", errs.ErrConflict)
	}
	return acct, err
}

// openError maps a refused archive to a 400; its reason stays in the error chain for the debug log, fixed text.
// Anything else (the upload can't be read back) is the server's failure.
func openError(err error) error {
	switch {
	case errors.Is(err, lbexport.ErrNotZip):
		return errors.Join(errNotZip, err)
	case errors.Is(err, lbexport.ErrArchive):
		return errors.Join(errBadArchive, err)
	default:
		return err
	}
}

// userError maps a refused user.json to a 400: no export, or (it can't be read) a broken archive. Anything else is
// the server's failure, as for openError.
func userError(err error) error {
	switch {
	case errors.Is(err, lbexport.ErrNotExport), errors.Is(err, lbexport.ErrTooLarge):
		return errors.Join(errNotExport, err)
	case errors.Is(err, lbexport.ErrArchive):
		return errors.Join(errBadArchive, err)
	default:
		return err
	}
}

// Job reads an import. Admin only.
func (s *Service) Job(ctx context.Context, id int64) (Job, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Job{}, fmt.Errorf("importexport: %w", err)
	}
	j, err := s.store.ImportJob(ctx, id)
	if err != nil {
		return Job{}, err
	}
	return jobOf(j), nil
}

// begin admits an upload and counts it in: errs.ErrUnavailable once Close has begun (the Add would race with
// Close's Wait), errs.ErrBusy while another upload is received or its import runs. This upload guard, not the job
// lock, covers the upload (ADR-0018): one at a time keeps one upload in TmpDir and one import's memory, and a slow
// upload holds no job lock. free (or end, for a refused one) lets the next one in.
func (s *Service) begin() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("importexport: shutting down: %w", errs.ErrUnavailable)
	}
	if s.uploading {
		return fmt.Errorf("importexport: another upload or import: %w", errs.ErrBusy)
	}
	s.uploading = true
	s.jobs.Add(1)
	return nil
}

// end releases the upload guard and counts the upload out once Start refused it.
func (s *Service) end() {
	s.free()
	s.jobs.Done()
}

// free releases the upload guard: the next upload may start.
func (s *Service) free() {
	s.mu.Lock()
	s.uploading = false
	s.mu.Unlock()
}

// setRunning records the running job and how to interrupt it. Once Close has begun, which may have found no job
// to cancel while Start still read its upload, the job is interrupted at once: it fails as interrupted.
func (s *Service) setRunning(id int64, cancel context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running, s.cancel = id, cancel
	if s.closed {
		cancel()
	}
}

// clearRunning forgets job id, unless another job runs by now (none can before end).
func (s *Service) clearRunning(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running == id {
		s.running, s.cancel = 0, nil
	}
}

// Wait waits for a running import.
func (s *Service) Wait() { s.jobs.Wait() }

// Close refuses every later import (errs.ErrUnavailable), interrupts a running one (it fails as interrupted: the
// batches it stored stay, and importing the export again completes it, ADR-0006; one that has stored them all keeps its
// outcome, see run), ends a wait for the job lock (errs.ErrUnavailable) and waits for them. serve calls it when the HTTP shutdown begins, and again before it closes
// the database: a second call only waits.
func (s *Service) Close() {
	s.mu.Lock()
	if !s.closed {
		close(s.quit)
	}
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.jobs.Wait()
}
