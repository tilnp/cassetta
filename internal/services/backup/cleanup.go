package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/uploads"
)

// CleanUp deletes at startup, before the server listens, what a restore that was killed left: its upload, its fresh database and an
// unfinished safety copy. The live database is as it was before that restore, or the restored one if the kill came after the swap. For that
// case a finished safety copy takes the place of the previous one. It does so under the job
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
	err = os.Rename(r.opts.SafetyCopy+persistence.UnplacedSuffix, r.opts.SafetyCopy)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("backup: the safety copy: %w", err)
	}
	if removed+unfinished > 0 || err == nil {
		r.opts.Logger.InfoContext(ctx, "the files of an interrupted restore were cleaned up", "files", removed+unfinished)
	}
	return nil
}
