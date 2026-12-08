// Package importexport imports a ListenBrainz export (ADR-0018): the upload is streamed to a temp file, checked, and
// then read in place by a background job, under the global job lock (ADR-0017), through the one ingest path
// (ADR-0006).
package importexport

import (
	"log/slog"
	"time"

	"github.com/tilnp/cassetta/internal/lbexport"
)

// Options configure the import. Zero values take the defaults (DefaultOptions) except TmpDir, which is required.
type Options struct {
	TmpDir         string // where uploads are written: <data dir>/tmp
	MaxUploadBytes int64  // the upload's cap (ADR-0018: 1 GiB)
	Limits         lbexport.Limits
	MaxMalformed   int64         // malformed lines after which an import fails
	BatchSize      int           // listens per IngestBatch
	RateBurst      int           // uploads at once before the rate limit (ADR-0020)
	RateEvery      time.Duration // the rate limit's refill: one upload per RateEvery
	Now            func() time.Time
	Logger         *slog.Logger
}

// Defaults (ADR-0018, ADR-0020; docs/TODO.md M5).
const (
	DefaultMaxUploadBytes = 1 << 30
	DefaultMaxMalformed   = 1_000
	DefaultBatchSize      = 1_000
	DefaultRateBurst      = 5
	DefaultRateEvery      = 10 * time.Minute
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

// Service imports exports.
type Service struct {
	opts Options
}

// NewService returns the import service.
func NewService(opts Options) *Service {
	return &Service{opts: opts.withDefaults()}
}
