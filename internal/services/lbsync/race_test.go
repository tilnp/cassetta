package lbsync

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/importexport"
	"github.com/tilnp/cassetta/internal/services/uploads"
)

// jobCounter counts the jobs that run at once: from the record of a sync or an import to its outcome.
type jobCounter struct {
	*bulkStore
	running, most atomic.Int32
}

func (c *jobCounter) begin() {
	n := c.running.Add(1)
	for {
		m := c.most.Load()
		if n <= m || c.most.CompareAndSwap(m, n) {
			return
		}
	}
}

func (c *jobCounter) CreateSyncRun(ctx context.Context, accountID int64, mode persistence.SyncMode,
	status persistence.SyncStatus, now time.Time,
) (int64, error) {
	c.begin()
	return c.bulkStore.CreateSyncRun(ctx, accountID, mode, status, now)
}

func (c *jobCounter) FinishSyncRun(ctx context.Context, id int64, status persistence.SyncStatus, class string,
	counts persistence.SyncCounts, r *persistence.Reconciliation, now time.Time,
) error {
	defer c.running.Add(-1)
	return c.bulkStore.FinishSyncRun(ctx, id, status, class, counts, r, now)
}

func (c *jobCounter) CreateImportJob(ctx context.Context, accountID, size int64, now time.Time) (int64, error) {
	c.begin()
	return c.bulkStore.CreateImportJob(ctx, accountID, size, now)
}

func (c *jobCounter) FinishImportJob(ctx context.Context, id int64, status persistence.ImportStatus, class string,
	p persistence.ImportProgress, now time.Time,
) error {
	defer c.running.Add(-1)
	return c.bulkStore.FinishImportJob(ctx, id, status, class, p, now)
}

// robExport is a small export of rob's.
func robExport(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range map[string]string{
		"user.json": `{"user_id": 7, "username": "rob"}`,
		"listens/2025/11.jsonl": fmt.Sprintf(`{"listened_at": %d, "recording_msid": "x", "track_metadata": `+
			`{"artist_name": "X", "track_name": "Y"}}`+"\n", testNow.Add(-30*day).Unix()),
	} {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// ADR-0017: an import and a sync started together never run at once: the job lock lets one in, and the other is
// busy (the sync at once, the import after its wait) or runs after it. Run with -race.
func TestImportAndSyncNeverRunTogether(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"), raw(2*day, "b", "B", "U"), raw(3*day, "c", "C", "V"), raw(4*day, "d", "D", "W"))
	store := &jobCounter{bulkStore: f.store}
	svc := NewService(store, f.ingest, f.svc.lb, f.lock, Options{
		Now: func() time.Time { return testNow }, RateBurst: 100, Logger: f.svc.opts.Logger,
	})
	t.Cleanup(svc.Close)
	imp := importexport.NewService(store, f.ingest, f.lock, importexport.Options{
		TmpDir: t.TempDir(), LockWait: time.Millisecond, Gate: uploads.NewGate(100, uploads.DefaultRateEvery, nil),
	})
	t.Cleanup(imp.Close)
	export := robExport(t)
	ran := map[string]int{}
	for range 10 {
		var wg sync.WaitGroup
		var syncErr, importErr error
		wg.Go(func() { _, syncErr = svc.Start(adminCtx(t), Request{Mode: persistence.SyncFull}) })
		wg.Go(func() { _, importErr = imp.Start(adminCtx(t), bytes.NewReader(export), false) })
		wg.Wait()
		svc.Wait()
		imp.Wait()
		for name, err := range map[string]error{"sync": syncErr, "import": importErr} {
			switch {
			case err == nil:
				ran[name]++
			case !errors.Is(err, errs.ErrBusy):
				t.Fatalf("%s: %v", name, err)
			}
		}
		if syncErr != nil && importErr != nil {
			t.Fatal("both were busy: neither ran")
		}
	}
	if most := store.most.Load(); most != 1 {
		t.Fatalf("%d jobs ran at once", most)
	}
	if ran["sync"] == 0 {
		t.Fatalf("ran %v: no sync ever started", ran)
	}
	noViolations(t, f)
}
