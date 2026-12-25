package backup

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/persistence"
)

// job is a started restore: the open upload, the username of the account it replaces ("" without one) and the job lock it holds.
type job struct {
	file    *os.File
	archive *backupfile.Archive
	live    string
	release func() error
}

// run restores the backup: a fresh database is filled from it, completed, checked and swapped in. Until the swap commits, the live
// database is as it was. It reports whether it did.
func (r *Restorer) run(ctx context.Context, j job) bool {
	err := r.restore(ctx, j)
	v := r.get()
	v.Status, v.FinishedAt = StatusOK, time.Unix(r.opts.Now().Unix(), 0)
	if err != nil {
		v.Status = StatusFailed
	}
	if err := j.release(); err != nil {
		r.opts.Logger.WarnContext(ctx, "the job lock was not released cleanly", "err", err.Error())
	}
	r.set(v)
	if err == nil && r.opts.OnRestored != nil {
		r.opts.OnRestored()
	}
	return err == nil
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
	defer func() { r.warn(ctx, "the restore's database was not deleted", fresh.Discard()) }()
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
