package api

import (
	"net/http"
	"strings"
)

// artPrefix is where covers are served.
const artPrefix = "/api/art/"

// artHeaders sets the headers of every answer under /api/art/ (ADR-0020 amendment 2026-12-25), whatever its status: what the
// archive sent and Cassetta stored can then act as nothing but a picture, also when a browser opens it by itself. They
// replace the app's policy at once, and again as the answer starts, since a problem drops some that were set before it.
func artHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, artPrefix) {
			setArtHeaders(w.Header())
			w = &artWriter{ResponseWriter: w}
		}
		next.ServeHTTP(w, r)
	})
}

func setArtHeaders(h http.Header) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Content-Disposition", "inline")
}

type artWriter struct{ http.ResponseWriter }

func (w *artWriter) WriteHeader(code int) {
	setArtHeaders(w.Header())
	w.ResponseWriter.WriteHeader(code)
}

func (w *artWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
