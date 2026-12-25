package backup

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/uploads"
)

// CleanUp deletes at startup, before the server listens, what a restore that was killed left: its upload, its fresh database and an
// unfinished safety copy. The live database is as it was before that restore, and the finished safety copy stays. It does so under the job
// lock: while another process holds it, a restore there may own them, and they are left for the next start.
func (r *Restorer) CleanUp(ctx context.Context) error {
	release, err := r.lock.TryAcquire()
	if errors.Is(err, errs.ErrBusy) {
		r.opts.Logger.WarnContext(ctx, "the job lock is held: a stale restore is left for the next start")
		return nil
	}
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	defer func() { _ = release() }()
	removed, err := uploads.RemoveStale(r.opts.TmpDir, r.opts.Logger, "restore-*")
	if err != nil {
		return fmt.Errorf("backup: temp directory: %w", err)
	}
	unfinished, err := uploads.RemoveStale(filepath.Dir(r.opts.SafetyCopy), r.opts.Logger, filepath.Base(r.opts.SafetyCopy)+".tmp*")
	if err != nil {
		return fmt.Errorf("backup: data directory: %w", err)
	}
	if removed+unfinished > 0 {
		r.opts.Logger.InfoContext(ctx, "an interrupted restore was cleaned up: the database is as it was before", "files", removed+unfinished)
	}
	return nil
}
