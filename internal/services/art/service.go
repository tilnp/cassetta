package art

import (
	"log/slog"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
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
	return &Service{
		store: store, log: o.Logger, batch: batchSize, files: stored, fetcher: newFetcher(o.Archive, stored, o.Logger, o.Now),
	}
}

// Close answers the requests that wait for a cover (errs.ErrUnavailable), ends the running fetches and waits for them. Stored
// covers are still served.
func (s *Service) Close() { s.fetcher.close() }

// CleanUp removes what a crash left of the stored covers and counts them. Call it before the first request.
func (s *Service) CleanUp() { s.files.cleanUp() }
