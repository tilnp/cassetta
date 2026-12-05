package api

import (
	"log/slog"
	"net/http"
)

// Options are the dependencies of the HTTP handler. Zero values are safe defaults for tests.
type Options struct {
	Logger *slog.Logger
}

// NewHandler returns the complete HTTP handler: middleware around the router.
func NewHandler(_ Options) http.Handler {
	mux := http.NewServeMux()
	return RequestID(mux)
}
