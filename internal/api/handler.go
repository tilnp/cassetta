package api

import (
	"log/slog"
	"net/http"

	"github.com/tilnp/cassetta/internal/api/gen"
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
	// Innermost first; the request reaches them in the reverse order.
	var h http.Handler = mux
	h = mustValidator(ew).Middleware(h)
	h = StrictJSON(MaxBodyBytes, ew)(h)
	h = Routed(h)
	h = Recover(ew)(h)
	h = AccessLog(logger)(h)
	h = SecurityHeaders(opts.SecureCookies)(h)
	return RequestID(h)
}

// mustValidator builds the request validator from the spec embedded at generation time. It can only fail if the
// committed spec is broken, which every API test would catch, so it panics.
func mustValidator(ew *ErrorWriter) *Validator {
	spec, err := gen.GetSpec()
	if err != nil {
		panic("embedded OpenAPI spec: " + err.Error())
	}
	v, err := NewValidator(spec, ew)
	if err != nil {
		panic(err)
	}
	return v
}
