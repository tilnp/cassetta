package api

import (
	"log/slog"
	"net/http"
)

// Options are the dependencies of the HTTP handler. Zero values are safe defaults for tests.
type Options struct {
	Logger        *slog.Logger  // nil discards logs
	SecureCookies bool          // also turns on HSTS
	Version       string        // build version for the health bodies
	Health        HealthChecker // nil: /readyz reports unavailable
}

// NewHandler returns the complete HTTP handler: middleware around the router.
func NewHandler(opts Options) http.Handler {
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	ew := NewErrorWriter(logger)
	mux := newRouter(strictServer{version: opts.Version, health: opts.Health}, ew)
	return RequestID(SecurityHeaders(opts.SecureCookies)(AccessLog(logger)(Recover(ew)(Routed(mux)))))
}
