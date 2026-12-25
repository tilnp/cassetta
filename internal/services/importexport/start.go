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
	"github.com/tilnp/cassetta/internal/services/uploads"
)

var (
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
// the job starts, each refusal leaving nothing behind: errs.ErrUnavailable once Close has begun, at any point; errs.ErrBusy while
// another upload is received or its import runs (the upload guard: one at a time), before the body is read;
// errs.ErrSetupRequired without a current account; *errs.RateLimitedError past the upload rate limit, which every upload
// that is read counts (ADR-0020); then the upload is streamed to a temp file (uploads.Intake.Receive); then the archive's
// structure is checked (a 400 "archive"), and its user.json (a 400 "export"); an export of another ListenBrainz
// user than the account's needs confirmUsernameMismatch (else a 400 of the problem type username-mismatch naming
// it, ADR-0006, ADR-0016). Only then is the global job lock taken, so a slow upload blocks no sync: while another
// job holds it, Start waits up to LockWait (uploads.Intake.Acquire); errs.ErrBusy if it still runs then, and the upload's
// rate-limit token is given back. Under the lock the account must still be the one the upload was checked against
// (else errs.ErrAccountChanged). Then the import is recorded as running and Start returns it, while the job (see run) imports
// it in the background, without ctx's cancellation but with its values. The job holds the job lock and the upload
// guard until it has ended.
func (s *Service) Start(ctx context.Context, body io.Reader, confirmUsernameMismatch bool) (Job, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Job{}, fmt.Errorf("importexport: %w", err)
	}
	if err := s.uploads.Begin(); err != nil {
		return Job{}, err
	}
	started := false
	defer func() {
		if !started {
			s.uploads.End()
		}
	}()
	acct, err := s.currentAccount(ctx)
	if err != nil {
		return Job{}, err
	}
	if wait := s.uploads.Take(); wait > 0 {
		return Job{}, &errs.RateLimitedError{RetryAfter: wait}
	}
	file, size, err := s.uploads.Receive(ctx, body)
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
	release, err := s.uploads.Acquire(ctx, s.lock)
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
		return Job{}, fmt.Errorf("importexport: during the upload: %w", errs.ErrAccountChanged)
	}
	now := s.opts.Now()
	id, err := s.store.CreateImportJob(ctx, acct.ID, size, now)
	if err != nil {
		return Job{}, err
	}
	jctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.uploads.SetRunning(cancel)
	started = true
	s.opts.Logger.InfoContext(ctx, "import started", "job", id, "bytes", size)
	go func() {
		defer s.uploads.Done() // last: Wait and Close cover the warm-up too
		stored := func() bool {
			defer s.uploads.Free() // the next upload may start once the job has ended
			defer s.uploads.ClearRunning()
			defer cancel()
			return s.run(jctx, job{id: id, account: acct.ID, file: file, archive: archive, release: release})
		}()
		if stored {
			s.warm(id)
		}
	}()
	return Job{ID: id, AccountID: acct.ID, Status: StatusRunning, Bytes: size, CreatedAt: time.Unix(now.Unix(), 0)}, nil
}

// currentAccount is the account an import goes to; without one (before setup), errs.ErrSetupRequired.
func (s *Service) currentAccount(ctx context.Context) (persistence.Account, error) {
	acct, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return persistence.Account{}, fmt.Errorf("importexport: %w", errs.ErrSetupRequired)
	}
	return acct, err
}

// openError maps a refused archive to a 400; its reason stays in the error chain for the debug log, fixed text.
// Anything else (the upload can't be read back) is the server's failure.
func openError(err error) error {
	switch {
	case errors.Is(err, lbexport.ErrNotZip):
		return errors.Join(uploads.ErrNotZip, err)
	case errors.Is(err, lbexport.ErrArchive):
		return errors.Join(uploads.ErrBadArchive, err)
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
		return errors.Join(uploads.ErrBadArchive, err)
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

// Wait waits for a running import.
func (s *Service) Wait() { s.uploads.Wait() }

// Close refuses every later import (errs.ErrUnavailable), interrupts a running one (it fails as interrupted: the
// batches it stored stay, and importing the export again completes it, ADR-0006; one that has stored them all keeps its
// outcome, see run), ends an upload being received and a wait for the job lock (errs.ErrUnavailable) and waits for them.
// serve calls it when the HTTP shutdown begins, and again before it closes the database: a second call only waits.
func (s *Service) Close() { s.uploads.Close() }
