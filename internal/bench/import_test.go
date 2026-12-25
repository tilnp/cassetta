//go:build bench

package bench

import (
	"bufio"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/check"
	"github.com/tilnp/cassetta/internal/services/importexport"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/timezone"
	"github.com/tilnp/cassetta/internal/synth"
)

// maxImportHeap bounds the Go heap while an export imports (ADR-0018): memory must not grow with the export.
const maxImportHeap = 64 << 20

// heapMetrics are sampled: the heap's objects (live and not yet collected), the GC's heap goal (the heap stays
// near it between samples) and all the memory the Go runtime has mapped.
var heapMetrics = []string{"/memory/classes/heap/objects:bytes", "/gc/heap/goal:bytes", "/memory/classes/total:bytes"}

// heapSampler records the peak of each of heapMetrics, sampled every 10 ms.
type heapSampler struct {
	mu   sync.Mutex
	peak []uint64
	stop chan struct{}
	done chan struct{}
}

func sampleHeap() *heapSampler {
	h := &heapSampler{peak: make([]uint64, len(heapMetrics)), stop: make(chan struct{}), done: make(chan struct{})}
	s := make([]metrics.Sample, len(heapMetrics))
	for i, name := range heapMetrics {
		s[i].Name = name
	}
	go func() {
		defer close(h.done)
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			metrics.Read(s)
			h.mu.Lock()
			for i := range s {
				h.peak[i] = max(h.peak[i], s[i].Value.Uint64())
			}
			h.mu.Unlock()
			select {
			case <-h.stop:
				return
			case <-tick.C:
			}
		}
	}()
	return h
}

// Peaks stops the sampler and returns the peaks, in heapMetrics' order.
func (h *heapSampler) Peaks() []uint64 {
	close(h.stop)
	<-h.done
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.peak
}

// TestBenchImport imports the M0 shape's 1M listens from a synthetic export through the import service (upload,
// verify pass, ingest pass) and checks that the Go heap stays bounded and the invariants hold.
func TestBenchImport(t *testing.T) {
	ctx := access.WithRole(t.Context(), access.Admin)
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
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
	// As serve does at its start: the zone rules' fingerprint is stored (a cassetta check invariant).
	tzSvc := timezone.NewService(store, lock, slog.New(slog.DiscardHandler))
	if err := tzSvc.EnsureRulesAtStartup(ctx, timezone.StartupBackoff); err != nil {
		t.Fatal(err)
	}
	tzSvc.Close()

	cfg := synth.M0(1)
	cfg.Variants, cfg.Covers = variants, synth.RealCovers
	exportPath := filepath.Join(dir, "export.zip")
	timed(t, "writing the synthetic export", func() error {
		f, err := os.Create(exportPath)
		if err != nil {
			return err
		}
		w := bufio.NewWriter(f)
		if err := cfg.WriteExport(w, "bench"); err != nil {
			_ = f.Close()
			return err
		}
		if err := w.Flush(); err != nil {
			_ = f.Close()
			return err
		}
		return f.Close()
	})
	if fi, err := os.Stat(exportPath); err == nil {
		t.Logf("export: %d MB", fi.Size()>>20)
	}

	logger := slog.New(slog.DiscardHandler)
	svc := importexport.NewService(store, ingest.NewService(store, logger), lock,
		importexport.Options{
			TmpDir: filepath.Join(dir, "tmp"), Logger: logger,
			Covers: art.NewService(store, art.Options{Logger: logger}),
		})
	defer svc.Close()
	upload, err := os.Open(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = upload.Close() }()

	runtime.GC()
	heap := sampleHeap()
	start := time.Now()
	started, err := svc.Start(ctx, upload, false)
	if err != nil {
		t.Fatal(err)
	}
	svc.Wait()
	elapsed := time.Since(start)
	peaks := heap.Peaks()
	peak := peaks[0]

	j, err := svc.Job(ctx, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("import: %d listens read, %d inserted, rejected %v in %s: %.0f listens/s", j.Progress.Listens,
		j.Progress.Inserted, j.Progress.Rejected, elapsed.Round(time.Millisecond), float64(j.Progress.Listens)/elapsed.Seconds())
	t.Logf("peak Go heap %d MiB (bound %d), peak heap goal %d MiB, peak memory mapped by the Go runtime %d MiB",
		peak>>20, maxImportHeap>>20, peaks[1]>>20, peaks[2]>>20)
	if j.Status != importexport.StatusOK || j.Progress.Inserted != int64(cfg.Listens) {
		t.Fatalf("the import: %+v", j)
	}
	if peak > maxImportHeap || peaks[1] > maxImportHeap {
		t.Errorf("peak Go heap %d MiB (goal %d MiB) is over the bound of %d MiB (ADR-0018)", peak>>20, peaks[1]>>20,
			maxImportHeap>>20)
	}
	timed(t, "cassetta check", func() error {
		v, err := check.Run(ctx, store)
		if err == nil && len(v) > 0 {
			t.Errorf("violations after the import: %+v", v)
		}
		return err
	})
}
