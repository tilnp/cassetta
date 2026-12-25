// Package importexport imports a ListenBrainz export (ADR-0018): the upload is streamed to a temp file, checked, and
// then read in place by a background job, under the global job lock (ADR-0017), through the one ingest path
// (ADR-0006).
package importexport

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbexport"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/ratelimit"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// Store is what an import reads and writes besides the listens.
type Store interface {
	persistence.AccountStore
	persistence.ImportStore
	persistence.Maintainer
}

// Ingester stores listens through the one ingest path (services/ingest).
type Ingester interface {
	IngestBatch(ctx context.Context, accountID int64, origin listen.Origin, batch []listen.Raw) (ingest.Result, error)
	// Recount recounts the names and compilation flags the batches queued.
	Recount(ctx context.Context) error
}

// Locker is the global job lock (joblock.Lock).
type Locker interface {
	TryAcquire() (release func() error, err error)
}

// Options configure the import. Zero values take the defaults (DefaultOptions) except TmpDir, which is required.
type Options struct {
	TmpDir         string // where uploads are written: <data dir>/tmp
	MaxUploadBytes int64  // the upload's cap (ADR-0018: 1 GiB)
	Limits         lbexport.Limits
	MaxMalformed   int64         // malformed lines after which an import fails
	BatchSize      int           // listens per IngestBatch
	MaxBatchBytes  int           // a batch is stored once its listens hold about this many bytes decoded
	RateBurst      int           // uploads at once before the rate limit (ADR-0020)
	RateEvery      time.Duration // the rate limit's refill: one upload per RateEvery
	LockWait       time.Duration // how long a received and checked upload waits for a busy job lock
	Covers         Coverer       // computes the covers at the end of an import; nil: none
	Warmer         Warmer        // re-warms the all-time totals after an import that stored listens; nil: none
	Now            func() time.Time
	Logger         *slog.Logger
}

// Warmer reads the all-time totals into the stats cache (services/stats, ADR-0013 amendment).
type Warmer interface {
	WarmTotals(ctx context.Context) error
}

// Coverer computes which cover belongs to what after listens changed (services/art, ADR-0022).
type Coverer interface {
	Recompute(ctx context.Context) error
}

// Defaults (ADR-0018, ADR-0020; docs/history/m5-export-import.md).
const (
	DefaultMaxUploadBytes = 1 << 30
	DefaultMaxMalformed   = 1_000
	DefaultBatchSize      = 1_000
	DefaultMaxBatchBytes  = 8 << 20 // bounds a batch of long lines: 1,000 of 1 MiB would be 1 GiB
	DefaultRateBurst      = 5
	DefaultRateEvery      = 10 * time.Minute
	DefaultLockWait       = 20 * time.Second // a job that ends within it refuses no upload; below a proxy's 60 s
)

// withDefaults fills the zero options.
func (o Options) withDefaults() Options {
	if o.MaxUploadBytes == 0 {
		o.MaxUploadBytes = DefaultMaxUploadBytes
	}
	if o.Limits == (lbexport.Limits{}) {
		o.Limits = lbexport.DefaultLimits()
	}
	if o.MaxMalformed == 0 {
		o.MaxMalformed = DefaultMaxMalformed
	}
	if o.BatchSize == 0 {
		o.BatchSize = DefaultBatchSize
	}
	if o.MaxBatchBytes == 0 {
		o.MaxBatchBytes = DefaultMaxBatchBytes
	}
	if o.RateBurst == 0 {
		o.RateBurst = DefaultRateBurst
	}
	if o.RateEvery == 0 {
		o.RateEvery = DefaultRateEvery
	}
	if o.LockWait == 0 {
		o.LockWait = DefaultLockWait
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	return o
}

// Service imports exports.
type Service struct {
	store    Store
	ingester Ingester
	lock     Locker
	opts     Options
	uploads  *ratelimit.Bucket // every upload that is read takes a token (ADR-0020)

	finishTimeout time.Duration // the finishTimeout constant; a test shortens it

	quit      chan struct{} // closed when Close begins: an upload and a wait for the job lock end
	mu        sync.Mutex
	closed    bool               // Close has begun: no import starts
	uploading bool               // the upload guard: an upload is received or checked, or its import runs
	jobs      sync.WaitGroup     // Start's work and its job; Add only under mu, while not closed
	running   int64              // the running job's id; 0 when none runs
	cancel    context.CancelFunc // interrupts the running job
}

// NewService returns the import service.
func NewService(store Store, ingester Ingester, lock Locker, opts Options) *Service {
	opts = opts.withDefaults()
	return &Service{
		store: store, ingester: ingester, lock: lock, opts: opts,
		uploads: ratelimit.New(opts.RateBurst, opts.RateEvery, opts.Now), quit: make(chan struct{}),
		finishTimeout: finishTimeout,
	}
}
