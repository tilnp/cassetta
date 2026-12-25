// Package lbsync keeps the listens in step with ListenBrainz (ADR-0017): an incremental sync upserts what LB has
// from the newest stored listen minus a lookback; a full or range sync stages what LB has and swaps it in. Every
// sync runs under the global job lock, through the one ingest path, and is recorded in sync_runs.
package lbsync

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/ratelimit"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// Store is what a sync reads and writes besides what the ingester writes.
type Store interface {
	persistence.Writer
	persistence.Maintainer
	persistence.AccountStore
	persistence.SyncStore
	persistence.StagingStore
	persistence.ListenReader
}

// Ingester stores and removes listens through the one ingest path (services/ingest).
type Ingester interface {
	IngestBatch(ctx context.Context, accountID int64, origin listen.Origin, batch []listen.Raw) (ingest.Result, error)
	IngestTx(ctx context.Context, tx persistence.Tx, accountID int64, origin listen.Origin, batch []listen.Raw) (ingest.Result, error)
	RemoveTx(ctx context.Context, tx persistence.Tx, listenIDs []int64) (int, error)
	// Recount recounts the names and compilation flags the others queued.
	Recount(ctx context.Context) error
}

// LB reads a user's listens from ListenBrainz (lbclient.Client).
type LB interface {
	Walk(ctx context.Context, user string, w lbclient.Window, fn func([]lbclient.Listen) error) error
	ListenCount(ctx context.Context, user string) (int64, error)
}

// Locker is the global job lock (joblock.Lock).
type Locker interface {
	TryAcquire() (release func() error, err error)
}

// Options configure the service; zero values take the defaults.
type Options struct {
	Lookback  time.Duration // how far before the newest stored listen an incremental sync looks
	RateBurst int           // manual starts at once before the rate limit (ADR-0020)
	RateEvery time.Duration // the rate limit's refill: one start per RateEvery
	Covers    Coverer       // computes the covers at the end of a sync; nil: none
	Warmer    Warmer        // warms the result cache after a sync that changed listens; nil: none
	Now       func() time.Time
	Logger    *slog.Logger
}

// Warmer reads the statistics that are opened first into the result cache (ADR-0013 amendment, ADR-0033).
type Warmer interface {
	Warm(ctx context.Context) error
}

// Coverer computes which cover belongs to what after listens changed (services/art, ADR-0022).
type Coverer interface {
	Recompute(ctx context.Context) error
}

// Defaults. DefaultLookback is ADR-0017's: late listens (offline scrobbling) and re-mapped ones are caught for a
// week. The rate limit is the upload's: a full sync makes as many LB requests as an export has pages.
const (
	DefaultLookback  = 7 * 24 * time.Hour
	DefaultRateBurst = 5
	DefaultRateEvery = 10 * time.Minute
)

func (o Options) withDefaults() Options {
	if o.Lookback == 0 {
		o.Lookback = DefaultLookback
	}
	if o.RateBurst == 0 {
		o.RateBurst = DefaultRateBurst
	}
	if o.RateEvery == 0 {
		o.RateEvery = DefaultRateEvery
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	return o
}

// Service runs syncs.
type Service struct {
	store    Store
	ingester Ingester
	lb       LB
	lock     Locker
	opts     Options
	starts   *ratelimit.Bucket // every manual start that gets past validation takes a token (ADR-0020)

	finishTimeout time.Duration // the finishTimeout constant; a test shortens it

	mu      sync.Mutex
	closed  bool                         // Close has begun: no sync starts
	jobs    sync.WaitGroup               // running syncs; Add only under mu, while not closed
	running map[int64]context.CancelFunc // interrupts a running sync, by run id
}

// NewService returns the sync service.
func NewService(store Store, ingester Ingester, lb LB, lock Locker, opts Options) *Service {
	opts = opts.withDefaults()
	return &Service{
		store: store, ingester: ingester, lb: lb, lock: lock, opts: opts,
		starts: ratelimit.New(opts.RateBurst, opts.RateEvery, opts.Now), running: map[int64]context.CancelFunc{},
		finishTimeout: finishTimeout,
	}
}
