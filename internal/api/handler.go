package api

import (
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/tilnp/cassetta/internal/api/gen"
)

// Options are the dependencies of the HTTP handler. Zero values are safe defaults for tests.
type Options struct {
	Logger         *slog.Logger    // nil discards logs
	SecureCookies  bool            // Secure, __Host- session cookie; also turns on HSTS
	TrustedProxies []netip.Prefix  // proxies whose X-Forwarded-For names the client (rate limits)
	Version        string          // build version for the health bodies
	Health         HealthChecker   // nil: /readyz reports unavailable
	Auth           Authenticator   // nil: every request is a guest's, and signing in is 503
	Setup          Setup           // nil: setup is 503
	Settings       SettingsService // nil: settings are 503
	Timezone       TimezoneChanger // nil: a timezone change is 503
	Imports        Importer        // nil: imports are 503
	SPA            fs.FS           // the built frontend (web/dist); nil: unknown paths are 404
}

// NewHandler returns the complete HTTP handler: middleware around the router.
func NewHandler(opts Options) http.Handler {
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	ew := NewErrorWriter(logger)
	var app http.Handler
	if opts.SPA != nil {
		app = newSPA(opts.SPA, Bootstrap{Version: opts.Version}, ew)
	}
	ss := strictServer{
		version: opts.Version, health: opts.Health, auth: opts.Auth, setup: opts.Setup, settings: opts.Settings,
		timezone: opts.Timezone, imports: opts.Imports,
		secureCookies: opts.SecureCookies,
	}
	v := mustValidator(ew)
	mux := newRouter(ss, app, ew, v)
	gate := NewGate(v, GateOptions{
		Sessions: opts.Auth, SecureCookies: opts.SecureCookies, TrustedProxies: opts.TrustedProxies,
	}, ew)
	// Innermost first; the request reaches them in the reverse order. The gate runs before the body is read.
	h := v.Middleware(Routed(mux))
	h = StrictJSON(MaxBodyBytes, ew)(h)
	h = gate.Middleware(h)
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
