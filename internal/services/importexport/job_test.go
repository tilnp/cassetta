package importexport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// spy records what the job writes besides the listens.
type spy struct {
	Store
	mu       chan struct{} // a one-slot mutex usable from the job's goroutine
	totals   []int64
	progress []persistence.ImportProgress
	bulk     []persistence.BulkKind
}

func newSpy(s Store) *spy { return &spy{Store: s, mu: make(chan struct{}, 1)} }

func (s *spy) SetImportTotal(ctx context.Context, id, total int64) error {
	s.mu <- struct{}{}
	s.totals = append(s.totals, total)
	<-s.mu
	return s.Store.SetImportTotal(ctx, id, total)
}

func (s *spy) UpdateImportProgress(ctx context.Context, id int64, p persistence.ImportProgress) error {
	s.mu <- struct{}{}
	s.progress = append(s.progress, persistence.ImportProgress{Listens: p.Listens, Inserted: p.Inserted})
	<-s.mu
	return s.Store.UpdateImportProgress(ctx, id, p)
}

func (s *spy) AfterBulkWrite(ctx context.Context, kind persistence.BulkKind) error {
	s.mu <- struct{}{}
	s.bulk = append(s.bulk, kind)
	<-s.mu
	return s.Store.AfterBulkWrite(ctx, kind)
}

// spied gives the fixture's service a spy store.
func spied(f *fixture) *spy {
	s := newSpy(f.svc.store)
	f.svc.store = s
	return s
}

func TestRunImportsTheExport(t *testing.T) {
	f := newFixture(t)
	s := spied(&f)
	j := f.openJob(t, sample(t))
	f.svc.run(t.Context(), j)

	got := f.job(t, j.id)
	if got.Status != persistence.ImportOK || got.Error != "" || !got.Counted || got.Total != 5 || got.Listens != 5 ||
		got.Inserted != 4 || len(got.Rejected) != 0 || got.FinishedAt.IsZero() {
		t.Fatalf("job = %+v", got)
	}
	if n := f.count(t, "SELECT count(*) FROM listens WHERE origin = 'export'"); n != 4 {
		t.Fatalf("%d listens stored, want 4 (one line is a duplicate)", n)
	}
	if _, err := os.Stat(j.file.Name()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the upload is still there: %v", err)
	}
	if !f.lockFree(t) {
		t.Fatal("the job lock is still held")
	}
	// The total is known before the first batch; progress is stored after every batch of 3.
	want := []persistence.ImportProgress{{Listens: 3, Inserted: 3}, {Listens: 5, Inserted: 4}}
	if !slices.Equal(s.totals, []int64{5}) || !reflect.DeepEqual(s.progress, want) {
		t.Fatalf("totals %v, progress %+v; want [5], %+v", s.totals, s.progress, want)
	}
	if !slices.Equal(s.bulk, []persistence.BulkKind{persistence.BulkImport}) {
		t.Fatalf("AfterBulkWrite calls %v, want one import", s.bulk)
	}
}

// An import duplicate changes nothing (ADR-0006): re-importing the same export inserts nothing and changes no row,
// db_generation included, and refreshes no statistics.
func TestReimportChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.svc.run(t.Context(), f.openJob(t, sample(t)))
	before := f.rows(t)
	s := spied(&f)
	j := f.openJob(t, sample(t))
	f.svc.run(t.Context(), j)
	if got := f.job(t, j.id); got.Status != persistence.ImportOK || got.Listens != 5 || got.Inserted != 0 || len(got.Rejected) != 0 {
		t.Fatalf("re-import: %+v", got)
	}
	if after := f.rows(t); !slices.Equal(before, after) {
		t.Fatalf("re-import changed rows:\nbefore %q\nafter  %q", before, after)
	}
	if len(s.bulk) != 0 {
		t.Fatalf("AfterBulkWrite after an import that inserted nothing: %v", s.bulk)
	}
}

// The report counts rejections per reason; duplicates are read − inserted − rejected.
func TestRunReportsRejections(t *testing.T) {
	f := newFixture(t)
	data := exportZip(t, "rob", map[string][]string{"listens/2023/3.jsonl": {
		line(1678376068, "A", "T1"),
		`{"listened_at": 1678376069.5, "recording_msid": "m", "track_metadata": {"artist_name": "A", "track_name": "T"}}`,
		`{"listened_at": 1678376070, "track_metadata": {"artist_name": "A", "track_name": "T"}}`,
		`{"listened_at": 1678376071, "recording_msid": "m", "track_metadata": {"artist_name": " ", "track_name": "T"}}`,
		`{"listened_at": "x", "recording_msid": "m"}`,
		`not json`, `{"recording_msid": 5}`,
		line(1678376068, "A", "T1"),
	}})
	j := f.openJob(t, data)
	f.svc.run(t.Context(), j)
	got := f.job(t, j.id)
	want := map[listen.Reason]int64{
		listen.ReasonFractional: 1, listen.ReasonMissingMSID: 1, listen.ReasonBlankArtist: 1,
		listen.ReasonInvalidListenedAt: 1, listen.ReasonMalformed: 2,
	}
	if got.Status != persistence.ImportOK || got.Listens != 8 || got.Inserted != 1 || !reflect.DeepEqual(got.Rejected, want) {
		t.Fatalf("job = %+v; want 8 read, 1 inserted, rejected %v (1 duplicate)", got, want)
	}
}

// A listen whose submitted part is over 10,240 bytes, which ListenBrainz never accepted, is skipped and counted as
// malformed (question 45); one of exactly 10,240 bytes, and any mapping, is imported.
func TestRunSkipsAListenOverTheLimit(t *testing.T) {
	f := newFixture(t)
	mapping := `{"recording_mbid":"` + strings.Repeat("m", 100_000) + `"}`
	j := f.openJob(t, exportZip(t, "rob", map[string][]string{"listens/2023/3.jsonl": {
		string(lbfake.SizedListen(1678376068, "at", "A", "At", listen.MaxSubmittedBytes, "")),
		string(lbfake.SizedListen(1678376069, "over", "A", "Over", listen.MaxSubmittedBytes+1, "")),
		string(lbfake.SizedListen(1678376070, "mapped", "A", "Mapped", listen.MaxSubmittedBytes, mapping)),
	}}))
	f.svc.run(t.Context(), j)
	got := f.job(t, j.id)
	want := map[listen.Reason]int64{listen.ReasonMalformed: 1}
	if got.Status != persistence.ImportOK || got.Listens != 3 || got.Inserted != 2 || !reflect.DeepEqual(got.Rejected, want) {
		t.Fatalf("job = %+v; want 3 read, 2 inserted, rejected %v", got, want)
	}
	if n := f.count(t, "SELECT count(*) FROM listens WHERE recording_msid IN ('at', 'mapped')"); n != 2 {
		t.Fatalf("%d of the two listens within the limit stored", n)
	}
}

// The listens an import skips are logged in one line, however many: how many are malformed, how many of those are over
// the size limit, and nothing of theirs. An import without any logs no such line.
func TestRunLogsTheSkippedListensOnce(t *testing.T) {
	const secret = "s3cr3t"
	lines := []string{line(1678376068, "A", "T")}
	for i := range 997 {
		lines = append(lines, fmt.Sprintf(`{"recording_msid": %d, "track_metadata": {"artist_name": %q}}`, i, secret))
	}
	for i := range int64(3) {
		lines = append(lines, string(lbfake.SizedListen(1678376069+i, "msid-"+secret, secret, secret, listen.MaxSubmittedBytes+1, "")))
	}
	f := newFixture(t)
	j := f.openJob(t, exportZip(t, "rob", map[string][]string{"listens/2023/3.jsonl": lines}))
	f.svc.run(t.Context(), j)
	if got := f.job(t, j.id); got.Status != persistence.ImportOK || got.Rejected[listen.ReasonMalformed] != 1000 {
		t.Fatalf("job = %+v, want ok, 1,000 malformed", got)
	}
	const msg = `"msg":"malformed listens in the export"`
	if n := strings.Count(f.log.String(), msg); n != 1 {
		t.Fatalf("%d log lines for the skipped listens, want 1:\n%s", n, f.log)
	}
	if !strings.Contains(f.log.String(), msg+fmt.Sprintf(`,"job":%d,"malformed":1000,"overLimit":3}`, j.id)) {
		t.Fatalf("the line lacks the counts:\n%s", f.log)
	}
	if strings.Contains(f.log.String(), secret) || strings.Contains(f.log.String(), "xxx") {
		t.Fatalf("the log quotes a listen:\n%s", f.log)
	}

	clean := newFixture(t)
	clean.svc.run(t.Context(), clean.openJob(t, sample(t)))
	if strings.Contains(clean.log.String(), msg) {
		t.Fatalf("a clean import logs skipped listens:\n%s", clean.log)
	}
}

// The verify pass reads the whole archive before anything is written: a problem in the last file fails the import
// with no listen stored (ADR-0018).
func TestRunVerifiesBeforeWriting(t *testing.T) {
	cases := map[string]struct {
		last  []string
		class string
		opts  func(*Options)
	}{
		"a line over the limit": {last: []string{strings.Repeat("x", 300)}, class: ClassLineTooLong, opts: func(o *Options) { o.Limits.MaxLineBytes = 299 }},
		"too many malformed":    {last: []string{"x", "y", "z"}, class: ClassTooManyMalformed, opts: func(o *Options) { o.MaxMalformed = 2 }},
		"over the total":        {last: []string{strings.Repeat("x", 200)}, class: ClassTooLarge, opts: func(o *Options) { o.Limits.MaxTotalBytes = 1000 }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, func(o *Options) { o.Limits = defaultLimits(); c.opts(o) })
			s := spied(&f)
			data := exportZip(t, "rob", map[string][]string{
				"listens/2023/3.jsonl": {line(1678376068, "A", "T1"), line(1678376069, "A", "T2"), line(1678376070, "A", "T3")},
				"listens/2023/4.jsonl": c.last,
			})
			j := f.openJob(t, data)
			f.svc.run(t.Context(), j)
			if got := f.job(t, j.id); got.Status != persistence.ImportFailed || got.Error != c.class || got.Counted {
				t.Fatalf("job = %+v, want failed %s before counting", got, c.class)
			}
			if n := f.count(t, "SELECT count(*) FROM listens"); n != 0 {
				t.Fatalf("%d listens written", n)
			}
			if len(s.bulk) != 0 || len(s.progress) != 0 {
				t.Fatalf("wrote progress %v or refreshed statistics %v", s.progress, s.bulk)
			}
			if _, err := os.Stat(j.file.Name()); !errors.Is(err, os.ErrNotExist) || !f.lockFree(t) {
				t.Fatalf("the upload is left (%v) or the lock held", err)
			}
		})
	}
}

// The limit on the uncompressed total (ADR-0018: 4 GiB) holds for the whole archive, over all its entries, before
// anything is written: an export of exactly the limit is imported, one byte more fails it with no listen stored. The
// limit is small here; make bench runs the real one.
func TestRunEnforcesTheUncompressedTotal(t *testing.T) {
	months := map[string][]string{
		"listens/2023/3.jsonl": {line(1678376068, "A", "T1"), line(1678376069, "A", "T2")},
		"listens/2023/4.jsonl": {line(1680000000, "A", "T3")},
		"listens/2023/5.jsonl": {line(1683000000, "A", "T4")},
	}
	var total int64
	for _, lines := range months {
		total += int64(len(strings.Join(lines, "\n")) + 1)
	}
	run := func(limit int64) (persistence.ImportJob, fixture, *spy) {
		f := newFixture(t, func(o *Options) { o.Limits = defaultLimits(); o.Limits.MaxTotalBytes = limit })
		s := spied(&f)
		j := f.openJob(t, exportZip(t, "rob", months))
		f.svc.run(t.Context(), j)
		return f.job(t, j.id), f, s
	}
	if got, _, _ := run(total); got.Status != persistence.ImportOK || got.Inserted != 4 {
		t.Fatalf("exactly at the limit: job = %+v, want ok, 4 inserted", got)
	}
	got, f, s := run(total - 1)
	if got.Status != persistence.ImportFailed || got.Error != ClassTooLarge || got.Counted {
		t.Fatalf("one byte over: job = %+v, want failed %s before counting", got, ClassTooLarge)
	}
	if n := f.count(t, "SELECT count(*) FROM listens"); n != 0 || len(s.progress) != 0 {
		t.Fatalf("one byte over: %d listens written, progress %v", n, s.progress)
	}
	if got := NewService(nil, nil, nil, Options{}).opts.Limits.MaxTotalBytes; got != 4<<30 {
		t.Fatalf("the service's limit is %d bytes unless set, want 4 GiB", got)
	}
}

// cancelInBatch cancels the job shortly after its first batch started.
type cancelInBatch struct {
	Ingester
	cancel func()
}

func (c *cancelInBatch) IngestBatch(ctx context.Context, account int64, origin listen.Origin, batch []listen.Raw) (ingest.Result, error) {
	time.AfterFunc(20*time.Millisecond, c.cancel)
	return c.Ingester.IngestBatch(ctx, account, origin, batch)
}

// A line of 1 MiB whose mapping lists 300,000 artists is the slowest to decode and credit. A shutdown ends an import
// of such lines within Docker's 10 s of grace, also in the middle of a batch.
func TestAShutdownEndsAnImportOfDenseLines(t *testing.T) {
	dense := `{"artists":[` + strings.TrimSuffix(strings.Repeat("{},", 300_000), ",") + `]}`
	lines := make([]string, 4)
	for i := range lines {
		lines[i] = string(lbfake.SizedListen(1678376068+int64(i), fmt.Sprint("m", i), "A & B feat. C", "T", 8000, dense))
	}
	f := newFixture(t, func(o *Options) { o.BatchSize = DefaultBatchSize })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	canceled := make(chan time.Time, 1)
	f.svc.ingester = &cancelInBatch{Ingester: f.svc.ingester, cancel: sync.OnceFunc(func() {
		canceled <- time.Now()
		cancel()
	})}
	j := f.openJob(t, exportZip(t, "rob", map[string][]string{"listens/2023/3.jsonl": lines}))
	f.svc.run(ctx, j)
	if took := time.Since(<-canceled); took > 5*time.Second {
		t.Fatalf("the import ended %v after the shutdown, want within 5 s", took)
	}
	if got := f.job(t, j.id); got.Status != persistence.ImportFailed || got.Error != ClassInterrupted {
		t.Fatalf("job = %+v, want interrupted", got)
	}
}

// failSecond stores the first batch and fails every later one.
type failSecond struct {
	Ingester
	calls int
}

func (f *failSecond) IngestBatch(ctx context.Context, account int64, origin listen.Origin, batch []listen.Raw) (ingest.Result, error) {
	if f.calls++; f.calls > 1 {
		return ingest.Result{}, errors.New("disk I/O error")
	}
	return f.Ingester.IngestBatch(ctx, account, origin, batch)
}

// A failed import's report counts only the lines whose outcome is known: a batch that was never stored holds no
// duplicates.
func TestAFailedImportReportsNoPhantomDuplicates(t *testing.T) {
	f := newFixture(t) // batches of 3; sample's 5 lines make two
	f.svc.ingester = &failSecond{Ingester: f.svc.ingester}
	j := f.openJob(t, sample(t))
	f.svc.run(t.Context(), j)
	got := jobOf(f.job(t, j.id))
	if got.Status != StatusFailed || got.Progress.Listens != 3 || got.Progress.Inserted != 3 || got.Progress.Duplicates() != 0 {
		t.Fatalf("job = %+v; want failed after 3 listens read and stored, no duplicates", got)
	}
}

// batchSizes records the number of listens of every batch.
type batchSizes struct {
	Ingester
	sizes []int
}

func (b *batchSizes) IngestBatch(ctx context.Context, account int64, origin listen.Origin, batch []listen.Raw) (ingest.Result, error) {
	b.sizes = append(b.sizes, len(batch))
	return b.Ingester.IngestBatch(ctx, account, origin, batch)
}

// A batch is bounded by its lines' bytes too, not only by its count: long lines (up to the 1 MiB limit each) must
// not make a batch of a thousand of them (ADR-0018: memory stays bounded).
func TestBatchesAreBoundedByBytes(t *testing.T) {
	f := newFixture(t, func(o *Options) { o.BatchSize, o.MaxBatchBytes = 1000, 10_000 })
	sizes := &batchSizes{Ingester: f.svc.ingester}
	f.svc.ingester = sizes
	var lines []string
	for i := range 10 { // each line about 4 KB (the artist twice)
		lines = append(lines, line(1678376068+int64(i), "Artist "+strings.Repeat("x", 2000), fmt.Sprint("Song ", i)))
	}
	j := f.openJob(t, exportZip(t, "rob", map[string][]string{"listens/2023/3.jsonl": lines}))
	f.svc.run(t.Context(), j)
	if got := f.job(t, j.id); got.Status != persistence.ImportOK || got.Inserted != 10 {
		t.Fatalf("job = %+v", got)
	}
	if !slices.Equal(sizes.sizes, []int{3, 3, 3, 1}) { // flushed once a batch holds 10,000 bytes or more
		t.Fatalf("batches of %v listens, want [3 3 3 1]", sizes.sizes)
	}
}

// panicking panics in every batch, as a bug in the ingest path would, with a value that quotes the input.
type panicking struct{}

func (panicking) IngestBatch(context.Context, int64, listen.Origin, []listen.Raw) (ingest.Result, error) {
	panic("bad listen from someone")
}

func (panicking) Recount(context.Context) error { return nil }

// A panic in an import fails that import as internal and cleans up after it, without taking the server down: the
// job goroutine has no HTTP handler's recovery above it. The log has the stack, not the panic's value.
func TestAPanicFailsTheImportOnly(t *testing.T) {
	f := newFixture(t)
	f.svc.ingester = panicking{}
	j := f.openJob(t, sample(t))
	f.svc.run(t.Context(), j)
	if got := f.job(t, j.id); got.Status != persistence.ImportFailed || got.Error != ClassInternal {
		t.Fatalf("job = %+v, want failed internal", got)
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.lockFree(t) {
		t.Fatalf("left %q, or the lock held", names)
	}
	if log := f.log.String(); !strings.Contains(log, "the import panicked") || strings.Contains(log, "someone") {
		t.Fatalf("log %s", log)
	}
}

// stopsOnCancel waits for its context, then fails as the database does when a statement is interrupted: with an
// error of its own, not the context's.
type stopsOnCancel struct{ entered chan struct{} }

func (s stopsOnCancel) IngestBatch(ctx context.Context, _ int64, _ listen.Origin, _ []listen.Raw) (ingest.Result, error) {
	close(s.entered)
	<-ctx.Done()
	return ingest.Result{}, errors.New("interrupted (9)")
}

func (stopsOnCancel) Recount(context.Context) error { return nil }

// An import that a shutdown stops fails as interrupted, whatever error the write it stopped returns; that error is
// logged.
func TestAShutdownInterruptsTheImport(t *testing.T) {
	f := newFixture(t)
	ing := stopsOnCancel{entered: make(chan struct{})}
	f.svc.ingester = ing
	j := f.openJob(t, sample(t))
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-ing.entered
		cancel()
	}()
	f.svc.run(ctx, j)
	if got := f.job(t, j.id); got.Status != persistence.ImportFailed || got.Error != ClassInterrupted {
		t.Fatalf("job = %+v, want failed interrupted", got)
	}
	if !strings.Contains(f.log.String(), "interrupted (9)") { // the write's own error still reaches the log
		t.Fatalf("the log doesn't say why: %s", f.log.String())
	}
}

// A batch is weighed by what its listens hold decoded, not only by their lines: a list element of 3 bytes ({},)
// decodes to a struct of tens of bytes, so lines within the byte bound could hold many times it.
func TestBatchesAreBoundedByDecodedSize(t *testing.T) {
	f := newFixture(t, func(o *Options) { o.BatchSize, o.MaxBatchBytes = 1000, 100_000 })
	sizes := &batchSizes{Ingester: f.svc.ingester}
	f.svc.ingester = sizes
	empty := "[" + strings.Repeat("{},", 999) + "{}]" // 3 KB of line, about 1,000 MB artists decoded
	var lines []string
	for i := range 10 {
		l := line(1678376068+int64(i), "Artist", fmt.Sprint("Song ", i))
		lines = append(lines, strings.Replace(l, `"mbid_mapping": null`, `"mbid_mapping": {"artists": `+empty+`}`, 1))
	}
	j := f.openJob(t, exportZip(t, "rob", map[string][]string{"listens/2023/3.jsonl": lines}))
	f.svc.run(t.Context(), j)
	if got := f.job(t, j.id); got.Status != persistence.ImportOK || got.Inserted != 10 {
		t.Fatalf("job = %+v", got)
	}
	for _, n := range sizes.sizes {
		if n > 2 {
			t.Fatalf("batches of %v listens, want at most 2 (each holds about 48 KB decoded)", sizes.sizes)
		}
	}
}

// stuckStore holds up AfterBulkWrite until its context ends, then fails as the database does when a statement is
// interrupted: with an error of its own. entered is signaled at each.
type stuckStore struct {
	Store
	entered chan struct{}
}

func (s stuckStore) AfterBulkWrite(ctx context.Context, _ persistence.BulkKind) error {
	s.entered <- struct{}{}
	<-ctx.Done()
	return errors.New("interrupted (9)")
}

// A slow ANALYZE doesn't take the time to store the import's outcome, and a shutdown during it cancels it at once, well
// within Docker's default 10 s stop grace period: either way the import ends as ok with its counts, the upload deleted
// and the lock released.
func TestSlowStatisticsStillStoreTheOutcome(t *testing.T) {
	for name, c := range map[string]struct {
		finishTimeout time.Duration
		shutdown      bool
		level         string // of the log line on the statistics
	}{
		"deadline": {time.Second, false, "WARN"},
		"shutdown": {10 * time.Second, true, "INFO"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.svc.finishTimeout = c.finishTimeout
			stuck := stuckStore{f.svc.store, make(chan struct{}, 1)}
			f.svc.store = stuck
			j := f.openJob(t, sample(t))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if c.shutdown {
				go func() {
					<-stuck.entered
					cancel()
				}()
			}
			begin := time.Now()
			f.svc.run(ctx, j)
			if took := time.Since(begin); took > 5*time.Second {
				t.Errorf("the import took %v to end", took)
			}
			got := f.job(t, j.id)
			if got.Status != persistence.ImportOK || got.Error != "" || got.Listens != 5 || got.Inserted != 4 ||
				got.FinishedAt.IsZero() {
				t.Errorf("job = %+v, want ok with its counts", got)
			}
			if _, err := os.Stat(j.file.Name()); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the upload is still there: %v", err)
			}
			if !f.lockFree(t) {
				t.Error("the job lock is still held")
			}
			want := `"level":"` + c.level + `","msg":"statistics refresh after the import failed"`
			if log := f.log.String(); !strings.Contains(log, want) {
				t.Errorf("no %s: %s", want, log)
			}
		})
	}
}
