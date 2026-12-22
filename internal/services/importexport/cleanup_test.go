package importexport

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// failingIngester fails every batch, as a full disk would.
type failingIngester struct{}

func (failingIngester) IngestBatch(context.Context, int64, listen.Origin, []listen.Raw) (ingest.Result, error) {
	return ingest.Result{}, errors.New("disk I/O error")
}

func (failingIngester) Recount(context.Context) error { return nil }

// A job that fails while it writes still records the failure, deletes the upload and releases the lock.
func TestRunCleansUpAfterAWriteFailure(t *testing.T) {
	f := newFixture(t)
	f.svc.ingester = failingIngester{}
	j := f.openJob(t, sample(t))
	f.svc.run(t.Context(), j)
	if got := f.job(t, j.id); got.Status != persistence.ImportFailed || got.Error != ClassInternal {
		t.Fatalf("job = %+v, want failed internal", got)
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.lockFree(t) {
		t.Fatalf("left %q, or the lock held", names)
	}
}

// writeFile writes a file under dir.
func writeFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("PK\x03\x04"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// At startup (before the server listens) uploads a crash left behind are deleted and their jobs failed as
// interrupted; other files in the directory are not the import's and stay.
func TestCleanUpAtStartup(t *testing.T) {
	f := newFixture(t, func(o *Options) { o.TmpDir = filepath.Join(o.TmpDir, "[x]*") }) // no glob: a literal path
	if err := os.MkdirAll(f.svc.opts.TmpDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, f.svc.opts.TmpDir, "import-123.zip")
	writeFile(t, f.svc.opts.TmpDir, "import-456.zip")
	writeFile(t, f.svc.opts.TmpDir, "notes.txt")
	if err := os.Mkdir(filepath.Join(f.svc.opts.TmpDir, "import-dir.zip"), 0o700); err != nil {
		t.Fatal(err)
	}
	id, err := f.store.CreateImportJob(t.Context(), f.account, 10, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := tmpFiles(t, f.svc.opts.TmpDir); !slices.Equal(got, []string{"import-dir.zip", "notes.txt"}) {
		t.Fatalf("left %q, want only what is not an upload", got)
	}
	if fi, err := os.Stat(f.svc.opts.TmpDir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("the temp directory: %v %v, want mode 0700", fi.Mode(), err)
	}
	if got := f.job(t, id); got.Status != persistence.ImportFailed || got.Error != ClassInterrupted || got.FinishedAt.IsZero() {
		t.Fatalf("the interrupted job: %+v", got)
	}
	if !f.lockFree(t) {
		t.Fatal("the lock is held")
	}
}

// CleanUp creates the temp directory, owner only.
func TestCleanUpCreatesTheTempDirectory(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(f.svc.opts.TmpDir); err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Fatalf("the temp directory: %v", err)
	}
}

// While another process holds the job lock (an import there owns its upload), CleanUp touches nothing.
func TestCleanUpLeavesAnotherProcesssJob(t *testing.T) {
	f := newFixture(t)
	if err := os.MkdirAll(f.svc.opts.TmpDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, f.svc.opts.TmpDir, "import-123.zip")
	id, err := f.store.CreateImportJob(t.Context(), f.account, 10, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	if err := f.svc.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := tmpFiles(t, f.svc.opts.TmpDir); len(got) != 1 || f.job(t, id).Status != persistence.ImportRunning {
		t.Fatalf("CleanUp removed %q or failed the job", got)
	}
}
