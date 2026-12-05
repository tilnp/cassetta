package api

import (
	"log/slog"
	"net/http"
)

// Options are the dependencies of the HTTP handler. Zero values are safe defaults for tests.
type Options struct {
	Logger *slog.Logger // nil discards logs
}

// NewHandler returns the complete HTTP handler: middleware around the router.
func NewHandler(opts Options) http.Handler {
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	mux := http.NewServeMux()
	return RequestID(AccessLog(logger)(Routed(mux)))
}
