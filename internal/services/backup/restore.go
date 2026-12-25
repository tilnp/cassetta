package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/diskspace"
	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/account"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/safezip"
	"github.com/tilnp/cassetta/internal/services/uploads"
)

// LiveStore is the live database: what a restore checks and replaces.
type LiveStore interface {
	persistence.AccountStore
	persistence.SettingsStore
	persistence.Replacer
}

// RestoreOptions configure a Restorer. TmpDir and SafetyCopy are required, the zero values of the rest are the defaults.
type RestoreOptions struct {
	TmpDir     string // where uploads and fresh databases are written, on the live database's file system
	SafetyCopy string // where the database that a restore replaced is kept
	Limits     backupfile.Limits
	LockWait   time.Duration                   // how long a checked upload waits for a busy job lock
	Gate       *uploads.Gate                   // lets one upload in at a time, an import's too; nil: the restore's own
	FreeSpace  func(dir string) (int64, error) // nil: diskspace.Free
	OnRestored func()                          // called after each restore that replaced the database
	Warm       func(ctx context.Context) error // reads the all-time totals into the stats cache afterwards; nil: nothing does
	Now        func() time.Time
	Logger     *slog.Logger
}

// Restorer replaces everything Cassetta stores with what a backup holds (ADR-0019).
type Restorer struct {
	store   LiveStore
	lock    uploads.Locker
	opts    RestoreOptions
	uploads *uploads.Intake

	mu   sync.Mutex
	last Restore // the running restore or the last one of this process; zero before any
}

// uploadPattern names an uploaded backup in TmpDir.
const uploadPattern = "restore-*.zip"

// NewRestorer returns the restore service.
func NewRestorer(store LiveStore, lock uploads.Locker, opts RestoreOptions) *Restorer {
	if opts.Limits == (backupfile.Limits{}) {
		opts.Limits = backupfile.DefaultLimits()
	}
	if opts.FreeSpace == nil {
		opts.FreeSpace = diskspace.Free
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Restorer{store: store, lock: lock, opts: opts, uploads: uploads.NewIntake(uploads.Options{
		Dir: opts.TmpDir, Pattern: uploadPattern, MaxBytes: opts.Limits.MaxZipBytes, LockWait: opts.LockWait, Gate: opts.Gate, Now: opts.Now,
	})}
}

// Status is a restore's state.
type Status string

// The states of a restore.
const (
	StatusNone    Status = "none" // there was none
	StatusRunning Status = "running"
	StatusOK      Status = "ok"
	StatusFailed  Status = "failed"
)

// Restore is a restore as its admin sees it.
type Restore struct {
	Status     Status
	Total      int64 // the listens the backup says it holds
	Listens    int64 // stored so far
	BackupTime time.Time
	StartedAt  time.Time
	FinishedAt time.Time // zero while it runs
	Error      string    // an error class (Class…); "" unless failed
}

// Confirmations are what the admin confirmed.
type Confirmations struct {
	Replace          bool // that everything is replaced
	UsernameMismatch bool // that the backup is another ListenBrainz user's
}

var (
	errConfirmReplace = &errs.ValidationError{Fields: []errs.FieldError{{Path: "confirmReplace", Rule: "required"}}}
	// errNotBackup is a zip that is no backup, or a damaged one.
	errNotBackup = &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "backup"}}}
	errTooNew    = &errs.ValidationError{Type: errs.ProblemBackupTooNew, Fields: []errs.FieldError{{Path: "", Rule: "version"}}}
)

// Start restores the backup uploaded in body (ADR-0019). Admin only (errs.ErrUnauthorized). In this order, before anything is
// changed, each refusal leaving nothing behind: without c.Replace, unless there is no account and so nothing to lose, a 400 before the
// body is read; errs.ErrUnavailable once Close has begun, at any point; errs.ErrBusy while another upload is received or its job runs;
// *errs.RateLimitedError; then the upload is streamed to a temp file (uploads.Intake.Receive); its structure and manifest are
// checked (a 400 "zip", "read", "archive", "backup", or of the type backup-too-new); a backup of another ListenBrainz user than the
// account's needs c.UsernameMismatch (else a 400 of the type username-mismatch, ADR-0016); errs.ErrNotEnoughSpace. Only then
// is the job lock taken, waited for up to LockWait: errs.ErrBusy if it stays busy, and the rate-limit token is given back. Under it the
// account must still be the one the upload was checked against (else errs.ErrAccountChanged). Then Start returns the running
// restore, while the job (see run) does it in the background, without ctx's cancellation but with its values.
func (r *Restorer) Start(ctx context.Context, body io.Reader, c Confirmations) (Restore, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Restore{}, fmt.Errorf("backup: %w", err)
	}
	live, err := r.liveUser(ctx)
	if err != nil {
		return Restore{}, err
	}
	if live != "" && !c.Replace {
		return Restore{}, errConfirmReplace
	}
	if err := r.uploads.Begin(); err != nil {
		return Restore{}, err
	}
	started := false
	defer func() {
		if !started {
			r.uploads.End()
		}
	}()
	if wait := r.uploads.Take(); wait > 0 {
		return Restore{}, &errs.RateLimitedError{RetryAfter: wait}
	}
	file, size, err := r.uploads.Receive(ctx, body)
	if err != nil {
		return Restore{}, uploadError(err)
	}
	defer func() {
		if !started {
			_ = file.Close()
			_ = os.Remove(file.Name())
		}
	}()
	archive, user, err := r.open(ctx, file, size)
	if err != nil {
		return Restore{}, err
	}
	if live != "" && !c.UsernameMismatch && !account.SameUser(user, live) {
		return Restore{}, uploads.ErrUsernameMismatch
	}
	listens, bytes := contents(archive.Manifest())
	if err := r.enoughSpace(ctx, bytes); err != nil {
		return Restore{}, err
	}
	release, err := r.uploads.Acquire(ctx, r.lock)
	if errors.Is(err, errs.ErrBusy) {
		r.uploads.Refund() // the upload was fine, only the timing was not: the client sends it again
	}
	if err != nil {
		return Restore{}, err
	}
	defer func() {
		if !started {
			_ = release() // nothing ran under it
		}
	}()
	// The setup may have finished while the upload was received.
	if now, err := r.liveUser(ctx); err != nil {
		return Restore{}, err
	} else if now != live {
		return Restore{}, fmt.Errorf("backup: during the upload: %w", errs.ErrAccountChanged)
	}
	jctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	r.uploads.SetRunning(cancel)
	started = true
	v := Restore{
		Status: StatusRunning, Total: listens, BackupTime: time.Unix(archive.Manifest().CreatedAt, 0), StartedAt: time.Unix(r.opts.Now().Unix(), 0),
	}
	r.set(v)
	r.opts.Logger.InfoContext(ctx, "restore started", "bytes", size, "listens", listens)
	go func() {
		defer r.uploads.Done() // last: Wait and Close cover the warm-up too
		restored := func() bool {
			defer r.uploads.Free() // the next upload may start once the job has ended
			defer r.uploads.ClearRunning()
			defer cancel()
			return r.run(jctx, job{file: file, archive: archive, live: live, release: release})
		}()
		if restored && r.opts.Warm != nil {
			if err := r.uploads.WhileOpen(warmTimeout, r.opts.Warm); err != nil {
				r.opts.Logger.Warn("warming the all-time totals after the restore failed", "err", err.Error())
			}
		}
	}()
	return v, nil
}

// uploadError tells a disk that the upload has filled as what it is: a restore needs much more room still.
func uploadError(err error) error {
	if errors.Is(err, syscall.ENOSPC) {
		return errors.Join(errs.ErrNotEnoughSpace, err)
	}
	return err
}

// warmTimeout bounds the warm-up of the all-time totals after a restore.
const warmTimeout = 30 * time.Second

// liveUser is the username of the live database's account, "" without one.
func (r *Restorer) liveUser(ctx context.Context) (string, error) {
	a, err := r.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return "", nil
	}
	return a.LBUsername, err
}

// open checks the upload's structure, its manifest and its accounts, and returns the username of its current account. The rest is
// checked while it is read into the fresh database.
func (r *Restorer) open(ctx context.Context, f *os.File, size int64) (*backupfile.Archive, string, error) {
	a, err := backupfile.Open(f, size, r.opts.Limits)
	if err != nil {
		return nil, "", openError(err)
	}
	if !validTime(a.Manifest().CreatedAt) {
		return nil, "", errNotBackup
	}
	accounts, err := a.Accounts(ctx)
	if err != nil {
		return nil, "", openError(err)
	}
	user := ""
	for _, ac := range accounts {
		if ac.Current {
			user = ac.Username
		}
	}
	if account.UsernameRule(user) != "" {
		return nil, "", errNotBackup
	}
	return a, user, nil
}

// openError maps a refused backup to a 400; its reason stays in the error chain for the debug log, fixed text. Anything else (the
// upload can't be read back) is the server's failure.
func openError(err error) error {
	switch {
	case errors.Is(err, safezip.ErrNotZip):
		return errors.Join(uploads.ErrNotZip, err)
	case errors.Is(err, safezip.ErrArchive):
		return errors.Join(uploads.ErrBadArchive, err)
	case errors.Is(err, backupfile.ErrNewer):
		return errors.Join(errTooNew, err)
	case errors.Is(err, backupfile.ErrNotBackup), errors.Is(err, backupfile.ErrInvalid), errors.Is(err, backupfile.ErrTooLarge),
		errors.Is(err, backupfile.ErrLineTooLong):
		return errors.Join(errNotBackup, err)
	default:
		return err
	}
}

// contents is how many listens a backup says it holds and how many bytes it is unpacked.
func contents(m backupfile.Manifest) (listens, bytes int64) {
	for i, f := range m.Files {
		bytes += f.Bytes
		if backupfile.HoldsListens(i) {
			listens += f.Records
		}
	}
	return listens, bytes
}

// enoughSpace checks that the disk has room for the whole restore. A database is about as large as its backup unpacked, up to a
// third larger. Replace checks again, exactly, before it changes anything.
func (r *Restorer) enoughSpace(ctx context.Context, backupBytes int64) error {
	need, err := r.store.SpaceToReplace(ctx, backupBytes+backupBytes/3)
	if err != nil {
		return err
	}
	free, err := r.opts.FreeSpace(r.opts.TmpDir)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	if free < need {
		return fmt.Errorf("backup: %d bytes free, a restore needs about %d: %w", free, need, errs.ErrNotEnoughSpace)
	}
	return nil
}

func (r *Restorer) set(v Restore) {
	r.mu.Lock()
	r.last = v
	r.mu.Unlock()
}

func (r *Restorer) get() Restore {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

// lastRestore is the setting last_restore: written into the fresh database, it arrives with the swap.
type lastRestore struct {
	StartedAt  int64 `json:"startedAt"`
	FinishedAt int64 `json:"finishedAt"`
	BackupTime int64 `json:"backupTime"`
	Listens    int64 `json:"listens"`
}

// Restore is the running restore, or the last one: a failed one until the server stops, else the one the database comes from. Admin
// only.
func (r *Restorer) Restore(ctx context.Context) (Restore, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Restore{}, fmt.Errorf("backup: %w", err)
	}
	if v := r.get(); v.Status != "" {
		return v, nil
	}
	raw, err := r.store.Setting(ctx, persistence.SettingLastRestore)
	if errors.Is(err, errs.ErrNotFound) {
		return Restore{Status: StatusNone}, nil
	}
	if err != nil {
		return Restore{}, err
	}
	var l lastRestore
	if json.Unmarshal(raw, &l) != nil {
		return Restore{}, errors.New("backup: the stored last_restore is malformed")
	}
	return Restore{
		Status: StatusOK, Total: l.Listens, Listens: l.Listens, BackupTime: time.Unix(l.BackupTime, 0), StartedAt: time.Unix(l.StartedAt, 0),
		FinishedAt: time.Unix(l.FinishedAt, 0),
	}, nil
}

// Wait waits for an upload being received and a running restore.
func (r *Restorer) Wait() { r.uploads.Wait() }

// Close refuses every later restore, ends an upload being received and interrupts a running restore, which then changes nothing, and waits
// for them; one whose swap has committed keeps its outcome. A second call only waits.
func (r *Restorer) Close() { r.uploads.Close() }
