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
// the job starts, each refusal leaving nothing behind: errs.ErrUnavailable once Close has begun; errs.ErrBusy
// while any job holds the global job lock, before the body is read; errs.ErrConflict without a current account;
// *errs.RateLimitedError past the upload rate limit, which every upload that is read counts (ADR-0020); then the
// upload is streamed to a temp file (see receive); then the archive's structure is checked (a 400 "archive"), and
// its user.json (a 400 "export"); an export of another ListenBrainz user than the account's needs
// confirmUsernameMismatch (else a 400 of the problem type username-mismatch naming it, ADR-0006, ADR-0016). Then the import is recorded as running and Start
// returns it, while the job (see run) imports it in the background, without ctx's cancellation but with its
// values. The job lock is held until the job has ended.
func (s *Service) Start(ctx context.Context, body io.Reader, confirmUsernameMismatch bool) (Job, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Job{}, fmt.Errorf("importexport: %w", err)
	}
	if err := s.addJob(); err != nil {
		return Job{}, err
	}
	started := false
	defer func() {
		if !started {
			s.jobs.Done()
		}
	}()
	release, err := s.lock.TryAcquire()
	if err != nil {
		return Job{}, fmt.Errorf("importexport: %w", err)
	}
	defer func() {
		if !started {
			_ = release() // nothing ran under it
		}
	}()
	acct, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return Job{}, fmt.Errorf("importexport: no current account: %w", errs.ErrConflict)
	}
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
		defer s.jobs.Done()
		defer s.clearRunning(id) // the next import may already run: it has the lock once run released it
		defer cancel()
		s.run(jctx, job{id: id, account: acct.ID, file: file, archive: archive, release: release})
	}()
	return Job{ID: id, AccountID: acct.ID, Status: StatusRunning, Bytes: size, CreatedAt: time.Unix(now.Unix(), 0)}, nil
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

// addJob counts an import in, unless Close has begun: then the Add would race with Close's Wait.
func (s *Service) addJob() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("importexport: shutting down: %w", errs.ErrUnavailable)
	}
	s.jobs.Add(1)
	return nil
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

// clearRunning forgets job id, unless another job runs by now.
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
// batches it stored stay, and importing the export again completes it, ADR-0006) and waits for it; serve calls it on
// shutdown, before it closes the database.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.jobs.Wait()
}
