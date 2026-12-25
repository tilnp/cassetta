//go:build bench

package bench

import (
	"bufio"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/timezone"
	"github.com/tilnp/cassetta/internal/synth"
)

const (
	// maxBackupHeap bounds the Go heap of a backup and of a restore (ADR-0019), as an import's (ADR-0018).
	maxBackupHeap = maxImportHeap
	// maxSwap is how long a request that writes waits for the writer, which the swap holds (ADR-0015): above it, stop and ask
	// the owner.
	maxSwap = 30 * time.Second
)

// timedSwap is the live store. It times the swap, which holds the writer all along, and keeps how much free space the restore asked
// for.
type timedSwap struct {
	*sqlite.Store
	took  time.Duration
	space int64
}

func (s *timedSwap) SpaceToReplace(ctx context.Context, freshBytes int64) (int64, error) {
	n, err := s.Store.SpaceToReplace(ctx, freshBytes)
	s.space = n
	return n, err
}

func (s *timedSwap) Replace(ctx context.Context, from persistence.FreshDatabase, opts persistence.ReplaceOptions) error {
	start := time.Now()
	defer func() { s.took = time.Since(start) }()
	return s.Store.Replace(ctx, from, opts)
}

// TestBenchBackup backs the M0 shape's 1M listens up and restores them over themselves, on a real disk: how long both take, the
// Go heap, how long the swap keeps the writer from everyone else, and the disk space at its peak (ADR-0019).
func TestBenchBackup(t *testing.T) {
	ctx := access.WithRole(t.Context(), access.Admin)
	dir := diskDir(t, 4<<30)
	db, err := sqlite.Open(ctx, filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	store, lock := benchStore(t, db, dir)
	logger := slog.New(slog.DiscardHandler)
	svc := ingest.NewService(store, logger)
	cfg := synth.M0(1)
	cfg.Variants, cfg.Covers = variants, synth.RealCovers
	timed(t, "filling the database", func() error {
		var batch []listen.Raw
		for l := range cfg.Listen {
			if batch = append(batch, l); len(batch) == batchSize {
				ingestBatch(ctx, t, svc, batch)
				batch = nil
			}
		}
		if len(batch) > 0 {
			ingestBatch(ctx, t, svc, batch)
		}
		if err := svc.Recount(ctx); err != nil {
			return err
		}
		return art.NewService(store, art.Options{Logger: logger}).Recompute(ctx)
	})
	if _, err := db.Write.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	live := fileSize(t, filepath.Join(dir, "cassetta.db"))
	t.Logf("database file: %d MB", live>>20)

	path := filepath.Join(dir, "backup.zip")
	heap := bounded(t, "the backup")
	timed(t, "a backup", func() error {
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		w := bufio.NewWriter(f)
		if err := backup.NewService(store, backup.Options{App: "bench", Logger: logger}).Download(ctx, w); err != nil {
			_ = f.Close()
			return err
		}
		if err := w.Flush(); err != nil {
			_ = f.Close()
			return err
		}
		return f.Close()
	})
	heap()
	t.Logf("backup file: %d MB", fileSize(t, path)>>20)

	swap := &timedSwap{Store: store}
	restorer := backup.NewRestorer(swap, lock, backup.RestoreOptions{
		TmpDir: filepath.Join(dir, "tmp"), SafetyCopy: filepath.Join(dir, "before-restore.db"), Logger: logger,
	})
	defer restorer.Close()
	upload, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = upload.Close() }()
	heap = bounded(t, "the restore")
	disk := peakDisk(dir)
	timed(t, "a restore, the upload included", func() error {
		if _, err := restorer.Start(ctx, upload, backup.Confirmations{Replace: true}); err != nil {
			return err
		}
		restorer.Wait()
		return nil
	})
	peak := disk()
	heap()
	r, err := restorer.Restore(ctx)
	if err != nil || r.Status != backup.StatusOK || r.Listens != int64(cfg.Listens) {
		t.Fatalf("the restore: %+v, %v", r, err)
	}
	t.Logf("of it, the swap held the writer for %s (at most %s)", swap.took.Round(time.Millisecond), maxSwap)
	if swap.took > maxSwap {
		t.Errorf("the swap held the writer for %s, over %s (ADR-0019): stop and ask the owner", swap.took, maxSwap)
	}
	t.Logf("peak disk use of the restore: %d MB, %.2f times the database; it asked for %d MB, %.2f times", peak>>20,
		float64(peak)/float64(live), swap.space>>20, float64(swap.space)/float64(live))
	if peak > swap.space {
		t.Errorf("a restore used %d MB, more than the %d MB it makes sure are free (ADR-0019)", peak>>20, swap.space>>20)
	}
}

// benchStore makes the open database one of an account in Europe/Ljubljana with its zone rules stored, as serve does.
func benchStore(t *testing.T, db *sqlite.DB, dir string) (*sqlite.Store, *joblock.Lock) {
	t.Helper()
	ctx := t.Context()
	if err := sqlite.Migrate(ctx, db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	tz, _ := domaintime.LoadZone("Europe/Ljubljana")
	if err := settings.Seed(ctx, store, tz); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateAccount(ctx, "bench", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	lock := joblock.New(dir)
	tzSvc := timezone.NewService(store, lock, slog.New(slog.DiscardHandler))
	if err := tzSvc.EnsureRulesAtStartup(ctx, timezone.StartupBackoff); err != nil {
		t.Fatal(err)
	}
	tzSvc.Close()
	return store, lock
}

// bounded samples the Go heap until the function it returns is called, which reports the peak and fails past maxBackupHeap.
func bounded(t *testing.T, what string) func() {
	t.Helper()
	runtime.GC()
	h := sampleHeap()
	return func() {
		t.Helper()
		peaks := h.Peaks()
		t.Logf("%s: peak Go heap %d MiB (bound %d), peak heap goal %d MiB", what, peaks[0]>>20, maxBackupHeap>>20, peaks[1]>>20)
		if peaks[0] > maxBackupHeap || peaks[1] > maxBackupHeap {
			t.Errorf("%s: the Go heap is over its bound (ADR-0019)", what)
		}
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}
