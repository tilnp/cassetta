// Package api is the HTTP layer: the server, middleware, the generated OpenAPI server and the SPA. It calls
// services only (ADR-0002).
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

// Server timeouts. Fixed, not configurable: a route that needs longer (the upload, see uploadBody) extends its own
// deadlines with http.ResponseController.
const (
	ReadHeaderTimeout = 10 * time.Second
	ReadTimeout       = 60 * time.Second
	WriteTimeout      = 60 * time.Second
	IdleTimeout       = 120 * time.Second
	// ShutdownTimeout bounds the graceful shutdown; it ends before Docker's default 10 s stop grace period.
	ShutdownTimeout = 8 * time.Second
	// cutOff is how long before the end of a shutdown the writes still stuck are cut off: time for net/http to end their
	// connections and for Shutdown, which looks every 0.5 s, to see it.
	cutOff = 2 * time.Second
)

// NewHTTPServer returns an http.Server with every timeout set. "OPTIONS *" goes to h like any request: net/http would
// answer it without the security headers, a request id or a log line. A nil logger discards the server's own errors.
func NewHTTPServer(h http.Handler, logger *slog.Logger) *http.Server {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &http.Server{
		Handler:                      h,
		ReadHeaderTimeout:            ReadHeaderTimeout,
		ReadTimeout:                  ReadTimeout,
		WriteTimeout:                 WriteTimeout,
		IdleTimeout:                  IdleTimeout,
		DisableGeneralOptionsHandler: true,
		ErrorLog:                     slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
}

// Run serves on ln until ctx is done, then shuts down: it stops accepting, lets in-flight requests finish within
// shutdownTimeout, and returns nil. A client that doesn't read its answer can't use that time up: cutOff before its end
// every open connection's writes fail (ADR-0020). It returns an error if serving fails or the shutdown times out.
func Run(ctx context.Context, srv *http.Server, ln net.Listener, shutdownTimeout time.Duration) error {
	conns := trackConns(srv)
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	defer time.AfterFunc(shutdownTimeout-cutOff, conns.failWrites).Stop()
	if err := srv.Shutdown(sctx); err != nil {
		_ = srv.Close() // the shutdown error is what matters
		if serr := <-serveErr; !errors.Is(serr, http.ErrServerClosed) {
			err = errors.Join(err, serr)
		}
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// openConns are a server's open connections.
type openConns struct {
	mu    sync.Mutex
	conns map[net.Conn]struct{}
}

// trackConns makes srv report its connections, on top of a ConnState hook it already has. Call it before Serve.
func trackConns(srv *http.Server) *openConns {
	o := &openConns{conns: map[net.Conn]struct{}{}}
	next := srv.ConnState
	srv.ConnState = func(c net.Conn, state http.ConnState) {
		o.mu.Lock()
		switch state {
		case http.StateNew:
			o.conns[c] = struct{}{}
		case http.StateClosed, http.StateHijacked:
			delete(o.conns, c)
		case http.StateActive, http.StateIdle:
		}
		o.mu.Unlock()
		if next != nil {
			next(c, state)
		}
	}
	return o
}

// failWrites ends every write that waits for its client, and every later one.
func (o *openConns) failWrites() {
	o.mu.Lock()
	defer o.mu.Unlock()
	for c := range o.conns {
		_ = c.SetWriteDeadline(time.Now())
	}
}
