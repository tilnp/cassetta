package art

import (
	"log/slog"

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
}

// Service handles covers (ADR-0022).
type Service struct {
	store Store
	log   *slog.Logger
	batch int // batchSize; tests lower it
}

// NewService returns the service.
func NewService(store Store, o Options) *Service {
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	return &Service{store: store, log: o.Logger, batch: batchSize}
}
