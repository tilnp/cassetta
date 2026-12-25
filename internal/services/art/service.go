package art

import (
	"context"
	"log/slog"
	"time"

	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/period"
)

// Kind is what an entity with a cover is.
type Kind = persistence.Kind

// The kinds.
const (
	KindRelease = persistence.KindRelease
	KindTrack   = persistence.KindTrack
	KindArtist  = persistence.KindArtist
)

// Size is a cover's size.
type Size = caaclient.Size

// The sizes.
const (
	Small = caaclient.Small // at most 250 pixels a side
	Large = caaclient.Large // at most 500
)

// Store is what the service needs of the database.
type Store interface {
	persistence.CoverStore
	persistence.Writer
	persistence.SettingsStore
	persistence.AccountStore
}

// Options configure the service.
type Options struct {
	Logger *slog.Logger // default: none
	Dir    string       // where covers are stored; made when the first one is
	Now    func() time.Time
	// Archive is where covers come from. Without one nothing is fetched: only stored covers are shown.
	Archive Archive
}

// Service handles covers (ADR-0022).
type Service struct {
	store   Store
	log     *slog.Logger
	batch   int // batchSize; tests lower it
	files   *files
	fetcher *fetcher
	periods *period.Service
}

// NewService returns the service.
func NewService(store Store, o Options) *Service {
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	stored := &files{dir: o.Dir, max: maxFiles, now: o.Now}
	s := &Service{store: store, log: o.Logger, batch: batchSize, files: stored, periods: period.NewService(store, period.Options{})}
	s.fetcher = newFetcher(o.Archive, stored, func(ctx context.Context) bool {
		on, err := s.enabled(ctx)
		return err == nil && on // Cover reports the error to the next request
	}, o.Logger, o.Now)
	return s
}

// Close answers the requests that wait for a cover (errs.ErrUnavailable), ends the running fetches and waits for them. Stored
// covers are still served.
func (s *Service) Close() { s.fetcher.close() }

// CleanUp removes what a crash left of the stored covers and counts them. Call it before the first request.
func (s *Service) CleanUp() { s.files.cleanUp() }
