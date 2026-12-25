package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime/debug"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/safezip"
)

// job is a started restore: the open upload, the username of the account it replaces ("" without one) and the job lock it holds.
type job struct {
	file    *os.File
	archive *backupfile.Archive
	live    string
	release func() error
}

// Error classes of a failed restore: fixed names, never input or a library's text (ADR-0025). The live database is unchanged by all.
const (
	ClassInvalidBackup  = "invalid_backup"   // incomplete, damaged, or with a record no database holds
	ClassTooLarge       = "too_large"        // over a size limit
	ClassNotEnoughSpace = "not_enough_space" // the disk has too little room
	ClassAccountChanged = "account_changed"  // a setup finished meanwhile
	ClassInterrupted    = "interrupted"      // the server stopped while it ran
	ClassInternal       = "internal"         // anything else: the server log has the detail
)

// errorClassOf names what made a restore fail.
func errorClassOf(ctx context.Context, err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, backupfile.ErrTooLarge), errors.Is(err, backupfile.ErrLineTooLong):
		return ClassTooLarge
	case errors.Is(err, backupfile.ErrInvalid), errors.Is(err, safezip.ErrArchive):
		return ClassInvalidBackup
	case errors.Is(err, errs.ErrNotEnoughSpace):
		return ClassNotEnoughSpace
	case errors.Is(err, errs.ErrAccountChanged):
		return ClassAccountChanged
	case ctx.Err() != nil: // a write it cut off fails with an error of its own
		return ClassInterrupted
	default:
		return ClassInternal
	}
}

// run restores the backup: a fresh database is filled from it, completed, checked and swapped in. Until the swap commits, the live
// database is as it was. Then the job lock is released and the outcome shown, whatever happened. It reports whether the database was
// replaced.
func (r *Restorer) run(ctx context.Context, j job) bool {
	begin := r.opts.Now()
	err := r.recovered(ctx, j)
	if err := j.release(); err != nil {
		r.opts.Logger.WarnContext(ctx, "the job lock was not released cleanly", "err", err.Error())
	}
	v := r.get()
	v.Status, v.Error, v.FinishedAt = StatusOK, errorClassOf(ctx, err), time.Unix(r.opts.Now().Unix(), 0)
	if err != nil {
		v.Status = StatusFailed
	}
	r.set(v)
	attrs := []any{"listens", v.Listens, "ms", r.opts.Now().Sub(begin).Milliseconds()}
	if err == nil {
		r.opts.Logger.InfoContext(ctx, "restore finished", attrs...)
		if r.opts.OnRestored != nil {
			r.opts.OnRestored()
		}
		return true
	}
	level := slog.LevelInfo
	if v.Error == ClassInternal {
		level = slog.LevelError
	}
	// The texts are fixed: those about the backup name a rule, never what it holds (ADR-0020).
	r.opts.Logger.Log(ctx, level, "restore failed", append(attrs, "class", v.Error, "err", err.Error())...)
	return false
}

// errPanicked is a restore that panicked: a bug, failed as internal.
var errPanicked = errors.New("backup: the restore panicked")

// recovered is restore with a panic turned into an error: no HTTP handler's recovery is above the job. The log names the panic
// value's type and the stack, never the value, which may quote the backup.
func (r *Restorer) recovered(ctx context.Context, j job) (err error) {
	defer func() {
		if v := recover(); v != nil {
			r.opts.Logger.ErrorContext(ctx, "the restore panicked", "panic", fmt.Sprintf("%T", v), "stack", string(debug.Stack()))
			err = errPanicked
		}
	}()
	return r.restore(ctx, j)
}

func (r *Restorer) restore(ctx context.Context, j job) (err error) {
	upload := j.file
	discardUpload := func() error {
		if upload == nil {
			return nil
		}
		f := upload
		upload = nil
		return errors.Join(f.Close(), os.Remove(f.Name()))
	}
	defer func() { r.warn(ctx, "the upload was not deleted", discardUpload()) }()
	fresh, err := r.store.FreshDatabase(ctx, r.opts.TmpDir)
	if err != nil {
		return err
	}
	defer func() {
		err = fresh.NameFullDisk(err)
		r.warn(ctx, "the restore's database was not deleted", fresh.Discard())
	}()
	if err := fill(ctx, j.archive, fresh, r.opts.Logger, r.progress); err != nil {
		return err
	}
	r.warn(ctx, "the upload was not deleted", discardUpload()) // the swap needs the room
	if err := derive(ctx, fresh, r.opts.Logger); err != nil {
		return err
	}
	v := r.get()
	last, err := json.Marshal(lastRestore{
		StartedAt: v.StartedAt.Unix(), FinishedAt: r.opts.Now().Unix(), BackupTime: v.BackupTime.Unix(), Listens: v.Listens,
	})
	if err != nil {
		return err
	}
	if err := fresh.SetSetting(ctx, persistence.SettingLastRestore, last); err != nil {
		return err
	}
	return r.store.Replace(ctx, fresh, persistence.ReplaceOptions{Account: j.live, SafetyCopy: r.opts.SafetyCopy})
}

// progress tells how many listens are stored.
func (r *Restorer) progress(listens int64) {
	r.mu.Lock()
	r.last.Listens = listens
	r.mu.Unlock()
}

// warn logs that cleaning up failed. The paths in err are ours, and the next start removes the files.
func (r *Restorer) warn(ctx context.Context, msg string, err error) {
	if err != nil {
		r.opts.Logger.WarnContext(ctx, msg, "err", err.Error())
	}
}
