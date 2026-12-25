package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Store is what the service reads.
type Store interface {
	persistence.BackupSource
	persistence.AccountStore
}

// Options configure the service. Zero values are the defaults.
type Options struct {
	Limits backupfile.Limits
	App    string // the version of Cassetta
	Now    func() time.Time
	Logger *slog.Logger // nil discards
}

// Service makes backups for the admin.
type Service struct {
	store Store
	opts  Options

	mu          sync.Mutex
	downloading bool
}

// NewService returns the backup service.
func NewService(store Store, opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Service{store: store, opts: opts}
}

// CanDownload is the error Download would begin with: errs.ErrUnauthorized for a guest, errs.ErrConflict while another
// download runs, errs.ErrSetupRequired without a current account.
func (s *Service) CanDownload(ctx context.Context) error {
	if err := access.RequireAdmin(ctx); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	s.mu.Lock()
	err := s.busy()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	_, err = s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return fmt.Errorf("backup: %w", errs.ErrSetupRequired)
	}
	return err
}

func (s *Service) busy() error {
	if s.downloading {
		return fmt.Errorf("backup: another download: %w", errs.ErrConflict)
	}
	return nil
}

// Download writes a backup to w (Write). Admin only, one at a time: each holds a snapshot of the database open, which w, the
// client's connection, must not let last without a limit.
func (s *Service) Download(ctx context.Context, w io.Writer) error {
	if err := access.RequireAdmin(ctx); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	s.mu.Lock()
	if err := s.busy(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.downloading = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.downloading = false
		s.mu.Unlock()
	}()
	start := s.opts.Now()
	if err := Write(ctx, s.store, w, WriteOptions{Limits: s.opts.Limits, App: s.opts.App, Now: start}); err != nil {
		return err
	}
	s.opts.Logger.InfoContext(ctx, "backup downloaded", "ms", s.opts.Now().Sub(start).Milliseconds())
	return nil
}
