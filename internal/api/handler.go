package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/services/importexport"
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
	Syncs          Syncer          // nil: syncs are 503
	Stats          Stats           // nil: statistics are 503
	Rewind         Rewind          // nil: Rewind is 503
	Viewer         ViewerService   // nil: the viewer's access is 503
	Art            Art             // nil: covers are 503
	Backups        Backups         // nil: backups are 503
	Restores       Restores        // nil: restores are 503
	// The upload's limits (ADR-0018); zero: importexport.DefaultMaxUploadBytes, UploadIdleTimeout, UploadTimeout.
	MaxUploadBytes    int64
	UploadIdleTimeout time.Duration
	UploadTimeout     time.Duration
	// A backup download's limits (ADR-0019); zero: BackupIdleTimeout, BackupTimeout.
	BackupIdleTimeout time.Duration
	BackupTimeout     time.Duration
	// Stopping is done once the server begins to shut down: request bodies still being received are then answered with a
	// 503 (ADR-0020), and a backup being downloaded ends; nil: never. Uploads are the import and the restore service's to end (Close).
	Stopping context.Context
	SPA      fs.FS // the built frontend (web/dist); nil: unknown paths are 404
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
	stopping := opts.Stopping
	if stopping == nil {
		stopping = context.Background()
	}
	ss := strictServer{
		version: opts.Version, health: opts.Health, auth: opts.Auth, setup: opts.Setup, settings: opts.Settings,
		timezone: opts.Timezone, imports: opts.Imports, syncs: opts.Syncs, stats: opts.Stats, rewind: opts.Rewind, viewer: opts.Viewer,
		art: opts.Art, backups: opts.Backups, restores: opts.Restores, download: opts.downloadLimits(stopping),
		secureCookies: opts.SecureCookies,
	}
	v := mustValidator(ew)
	mux := newRouter(ss, app, ew, v)
	gate := NewGate(v, GateOptions{
		Sessions: opts.Auth, SecureCookies: opts.SecureCookies, TrustedProxies: opts.TrustedProxies,
	}, ew)
	// Innermost first; the request reaches them in the reverse order. The gate runs before the body is read; an
	// upload skips StrictJSON.
	validated := v.Middleware(Routed(mux))
	h := StrictJSON(stopping, MaxBodyBytes, ew)(validated)
	h = streamUploads(v, opts.uploadLimits(), ew, validated)(h)
	h = gate.Middleware(h)
	h = closeUnread(h)
	h = Recover(ew)(h)
	h = AccessLog(logger)(h)
	h = artHeaders(h)
	h = SecurityHeaders(opts.SecureCookies)(h)
	return RequestID(h)
}

// uploadLimits are the options' upload limits, defaults filled in.
func (o Options) uploadLimits() uploadLimits {
	l := uploadLimits{max: o.MaxUploadBytes, idle: o.UploadIdleTimeout, total: o.UploadTimeout, check: UploadCheckTimeout}
	if l.max == 0 {
		l.max = importexport.DefaultMaxUploadBytes
	}
	if l.idle == 0 {
		l.idle = UploadIdleTimeout
	}
	if l.total == 0 {
		l.total = UploadTimeout
	}
	return l
}

// downloadLimits are the options' download limits, defaults filled in.
func (o Options) downloadLimits(stopping context.Context) downloadLimits {
	l := downloadLimits{idle: o.BackupIdleTimeout, total: o.BackupTimeout, stopping: stopping}
	if l.idle == 0 {
		l.idle = BackupIdleTimeout
	}
	if l.total == 0 {
		l.total = BackupTimeout
	}
	return l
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
