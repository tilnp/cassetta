//go:build bench

package bench

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/lbexport"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/importexport"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// worstCaseDisk is the free space the worst case needs for each byte of its export: the database, and SQLite's sort of
// every spelling. Measured: 2.2.
const worstCaseDisk = 3

// maxImportRSS bounds what the worst case adds to the process's peak memory: SQLite allocates outside the Go heap.
const maxImportRSS = 256 << 20

// worstCaseLines writes the lines of a crafted export: every listen spells the title of one track another way and names
// another cover of its release, each at the listen limit (ADR-0018; LB's mapping doesn't count), size bytes in all, in
// month files under the entry limit.
func worstCaseLines(w io.Writer, size int64) (listens int64, err error) {
	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	user, err := zw.Create("user.json")
	if err != nil {
		return 0, err
	}
	if _, err := io.WriteString(user, `{"username":"bench"}`); err != nil {
		return 0, err
	}
	const (
		before = `{"listened_at":%d,"recording_msid":"m%d","track_metadata":{`
		meta   = `"artist_name":"A","release_name":"R","track_name":"`
		after  = `","additional_info":{}`
		mapped = `,"mbid_mapping":{"caa_release_mbid":"00000000-0000-4000-8000-%012x"}}}`
	)
	title := []byte(strings.Repeat("a", listen.MaxSubmittedBytes-len(`{`+meta+after+`}`)))
	var (
		entry io.Writer
		month int
		left  int64 // of the entry
	)
	for size > 0 {
		for bit := range 32 { // the listen's number, in the case of the title's first letters
			title[bit] = 'a'
			if listens>>bit&1 == 1 {
				title[bit] = 'A'
			}
		}
		line := fmt.Appendf(nil, before, 1_000_000_000+listens, listens)
		line = append(append(append(line, meta...), title...), after...)
		line = fmt.Appendf(line, mapped, listens)
		n := int64(len(line)) + 1
		if entry == nil || left < 2*n {
			if entry, err = zw.Create("listens/" + strconv.Itoa(2002+month/12) + "/" + strconv.Itoa(month%12+1) + ".jsonl"); err != nil {
				return 0, err
			}
			month++
			left = lbexport.DefaultLimits().MaxEntryBytes
		}
		if size < 2*n { // the last line takes the rest as spaces, which belong to no listen
			line = append(line, strings.Repeat(" ", int(size-n))...)
			n = size
		}
		if _, err := entry.Write(append(line, '\n')); err != nil {
			return 0, err
		}
		left -= n
		size -= n
		listens++
	}
	return listens, zw.Close()
}

// freeDisk is the free space of path's file system, in bytes.
func freeDisk(path string) (int64, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return 0, err
	}
	return int64(fs.Bavail) * int64(fs.Bsize), nil //nolint:gosec,unconvert,nolintlint // the field types differ per system
}

// diskDir is a directory for the worst case, removed after the test: on disk under the user's cache directory, since
// the system's temp directory is often in memory. The test is skipped when need bytes don't fit there.
func diskDir(t *testing.T, need int64) string {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Skipf("SKIPPED, nothing was measured: no directory for it: %v", err)
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	free, err := freeDisk(cache)
	if err != nil {
		t.Fatal(err)
	}
	if free < need {
		t.Skipf("SKIPPED, nothing was measured: it needs %d GiB free in %s, which has %d GiB",
			need>>30, cache, free>>30)
	}
	dir, err := os.MkdirTemp(cache, "cassetta-bench-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// procStatus reads a kB field of /proc/self/status in bytes; 0 where there is none (macOS).
func procStatus(field string) int64 {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(line, field+":"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "kB")), 10, 64)
			return kb << 10
		}
	}
	return 0
}

// peakDisk samples how much of path's file system is used since the call, SQLite's unlinked temp files included, until
// stop is called.
func peakDisk(path string) (stop func() int64) {
	var peak int64
	quit, done := make(chan struct{}), make(chan struct{})
	start, _ := freeDisk(path)
	go func() {
		defer close(done)
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			if free, err := freeDisk(path); err == nil {
				peak = max(peak, start-free)
			}
			select {
			case <-quit:
				return
			case <-tick.C:
			}
		}
	}()
	return func() int64 {
		close(quit)
		<-done
		return peak
	}
}

// TestBenchWorstCaseImport imports the largest export the limits allow, 4 GiB of listens that each spell one track's
// title another way (A7, ADR-0018): memory must not grow with the spellings, neither the Go heap nor SQLite's. An
// export one byte larger is refused with nothing stored. It writes many GB and takes minutes, so it is part of `make
// bench` only, never of `make check`. CASSETTA_BENCH_WORST_MIB sets a smaller size, to try it out.
func TestBenchWorstCaseImport(t *testing.T) {
	size := lbexport.DefaultLimits().MaxTotalBytes
	if mib, err := strconv.ParseInt(os.Getenv("CASSETTA_BENCH_WORST_MIB"), 10, 64); err == nil && mib > 0 {
		size = mib << 20
	}
	dir := diskDir(t, worstCaseDisk*size)
	t.Setenv("SQLITE_TMPDIR", dir)
	ctx := access.WithRole(t.Context(), access.Admin)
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
	logger := slog.New(slog.DiscardHandler)
	limits := lbexport.DefaultLimits()
	limits.MaxTotalBytes = size
	svc := importexport.NewService(store, ingest.NewService(store, logger), joblock.New(dir),
		importexport.Options{
			TmpDir: filepath.Join(dir, "tmp"), Limits: limits, Logger: logger,
			Covers: art.NewService(store, art.Options{Logger: logger}),
		})
	defer svc.Close()

	path := filepath.Join(dir, "export.zip")
	write := func(bytes int64) (listens int64) {
		timed(t, fmt.Sprintf("writing an export of %d bytes", bytes), func() error {
			f, err := os.Create(path)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			w := bufio.NewWriter(f)
			if listens, err = worstCaseLines(w, bytes); err != nil {
				return err
			}
			return w.Flush()
		})
		return listens
	}
	run := func() importexport.Job {
		upload, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = upload.Close() }()
		started, err := svc.Start(ctx, upload, false)
		if err != nil {
			t.Fatal(err)
		}
		svc.Wait()
		j, err := svc.Job(ctx, started.ID)
		if err != nil {
			t.Fatal(err)
		}
		return j
	}

	write(size + 1)
	start := time.Now()
	if j := run(); j.Status != importexport.StatusFailed || j.Error != importexport.ClassTooLarge || j.Progress.Listens != 0 {
		t.Fatalf("one byte over the total: %+v, want too_large with nothing stored", j)
	}
	t.Logf("one byte over the total: refused, nothing stored, after %s", time.Since(start).Round(time.Second))

	listens := write(size)
	runtime.GC()
	before := procStatus("VmRSS")
	_ = os.WriteFile("/proc/self/clear_refs", []byte("5"), 0) // the peak starts again; without it, the bound is only stricter
	heap, disk := sampleHeap(), peakDisk(dir)
	start = time.Now()
	j := run()
	elapsed, peaks, written := time.Since(start), heap.Peaks(), disk()
	t.Logf("%d spellings of one track, %d MiB: %s", listens, size>>20, elapsed.Round(time.Second))
	t.Logf("peak Go heap %d MiB, heap goal %d MiB (bound %d); process memory %d MiB before, peak %d MiB; peak disk %d MiB",
		peaks[0]>>20, peaks[1]>>20, maxImportHeap>>20, before>>20, procStatus("VmHWM")>>20, written>>20)
	if j.Status != importexport.StatusOK || j.Progress.Inserted != listens {
		t.Fatalf("the import: %+v, want %d listens", j, listens)
	}
	if peaks[0] > maxImportHeap || peaks[1] > maxImportHeap {
		t.Errorf("peak Go heap %d MiB (goal %d MiB) is over the bound of %d MiB (ADR-0018)", peaks[0]>>20, peaks[1]>>20,
			maxImportHeap>>20)
	}
	if grown := procStatus("VmHWM") - before; grown > maxImportRSS {
		t.Errorf("the process's memory grew by %d MiB, over %d MiB (ADR-0018)", grown>>20, maxImportRSS>>20)
	}
	var tracks, queued, covers int
	if err := db.Read.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM tracks), (SELECT COUNT(*) FROM stale_entities),
		(SELECT COUNT(*) FROM track_covers)`).Scan(&tracks, &queued, &covers); err != nil || tracks != 1 || queued != 0 || covers != 1 {
		t.Fatalf("%d tracks, %d names queued, %d covers, %v; want one track, recounted, with a cover", tracks, queued, covers, err)
	}
}
