package importexport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// CleanUp prepares the import at startup, before the server listens (ADR-0018): it creates TmpDir (owner only),
// deletes the uploads a crash left behind there and fails their jobs as interrupted. It does so under the job lock;
// while another process holds the lock, an import there may own those uploads and CleanUp leaves them. An upload
// another process still receives holds no job lock: deleting it does that process no harm, since it writes and
// reads the upload through the file it has open, and a missing file is no error when it ends.
func (s *Service) CleanUp(ctx context.Context) error {
	dir := s.opts.TmpDir
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("importexport: temp directory: %w", err)
	}
	// MkdirAll keeps an existing directory's mode. A directory needs its x bit: G302 is a check for files.
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // a directory, owner only
		return fmt.Errorf("importexport: temp directory: %w", err)
	}
	release, err := s.lock.TryAcquire()
	if errors.Is(err, errs.ErrBusy) {
		s.opts.Logger.WarnContext(ctx, "the job lock is held: stale uploads are left for the next start")
		return nil
	}
	if err != nil {
		return fmt.Errorf("importexport: %w", err)
	}
	defer func() { _ = release() }()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("importexport: temp directory: %w", err)
	}
	removed := 0
	for _, e := range entries {
		if ok, _ := filepath.Match(tempPattern, e.Name()); !ok || !e.Type().IsRegular() {
			continue // not an upload
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.opts.Logger.ErrorContext(ctx, "a stale upload was not deleted", "err", err.Error()) // our path
			continue
		}
		removed++
	}
	failed, err := s.store.FailInterruptedImports(ctx, ClassInterrupted, s.opts.Now())
	if err != nil {
		return fmt.Errorf("importexport: %w", err)
	}
	if removed > 0 || failed > 0 {
		s.opts.Logger.InfoContext(ctx, "interrupted imports cleaned up", "uploads", removed, "jobs", failed)
	}
	return nil
}
