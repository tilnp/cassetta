package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
)

// Recover turns a panic into the generic 500 (ADR-0025). The panic value and the stack go only to the log. If the
// response had already started, a 500 can no longer be sent: it panics with http.ErrAbortHandler so net/http drops
// the connection and the client sees a broken response, never a truncated one that looks complete.
// http.ErrAbortHandler itself is re-panicked, as net/http expects.
func Recover(ew *ErrorWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := &statusWriter{ResponseWriter: w}
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if v == http.ErrAbortHandler { //nolint:errorlint // net/http panics with the sentinel itself
					panic(v)
				}
				ew.logger.LogAttrs(r.Context(), slog.LevelError, "panic",
					slog.String("requestId", RequestIDFrom(r.Context())),
					slog.String("method", logMethod(r)),
					slog.String("panic", fmt.Sprint(v)),
					slog.String("stack", string(debug.Stack())),
				)
				if sw.status != 0 {
					panic(http.ErrAbortHandler)
				}
				ew.WriteStatus(sw, r, http.StatusInternalServerError)
			}()
			next.ServeHTTP(sw, r)
		})
	}
}
