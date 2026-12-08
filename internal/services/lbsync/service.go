// Package lbsync keeps the listens in step with ListenBrainz (ADR-0017): an incremental sync upserts what LB has
// from the newest stored listen minus a lookback; a full or range sync stages what LB has and swaps it in. Every
// sync runs under the global job lock, through the one ingest path, and is recorded in sync_runs.
package lbsync

import (
	"context"
	"log/slog"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/persistence"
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
	Lookback time.Duration // how far before the newest stored listen an incremental sync looks
	Now      func() time.Time
	Logger   *slog.Logger
}

// DefaultLookback is ADR-0017's: late listens (offline scrobbling) and re-mapped ones are caught for a week.
const DefaultLookback = 7 * 24 * time.Hour

func (o Options) withDefaults() Options {
	if o.Lookback == 0 {
		o.Lookback = DefaultLookback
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
}

// NewService returns the sync service.
func NewService(store Store, ingester Ingester, lb LB, lock Locker, opts Options) *Service {
	return &Service{store: store, ingester: ingester, lb: lb, lock: lock, opts: opts.withDefaults()}
}
