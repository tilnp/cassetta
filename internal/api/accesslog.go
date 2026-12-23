package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// route holds the pattern the router matched, filled in by Routed and read by AccessLog.
type route struct{ pattern string }

// Routed wraps the router so the matched pattern (r.Pattern, set by http.ServeMux) reaches the access log, also when
// the handler panics. It goes directly around the router: middleware between it and the access log may pass on a
// copy of the request (r.WithContext), and the pattern travels in the context, not in the request.
func Routed(mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if r.Pattern != "" {
				notePattern(r, r.Pattern)
			}
		}()
		mux.ServeHTTP(w, r)
	})
}

// notePattern sets r.Pattern and records it for the access log: middleware that answers a spec operation itself
// (the gate, request validation) calls it, since the router never sees that request.
func notePattern(r *http.Request, pattern string) {
	r.Pattern = pattern
	if rt, ok := r.Context().Value(routeKey).(*route); ok {
		rt.pattern = pattern
	}
}

// AccessLog writes one JSON line per request: request id, method, route pattern, status and duration, plus
// aborted=true when the connection was dropped or a write of the answer failed. Never the
// path's values, the query string, headers, cookies or the body: they may hold usernames or secrets (ADR-0020).
func AccessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rt := &route{}
			sw := &statusWriter{ResponseWriter: w}
			defer func() {
				// A panic reaching here is http.ErrAbortHandler (Recover turns every other one into a 500, or into
				// this when the response had started): the connection is dropped, so the line says so, with the
				// status actually sent (0 if none), and the panic goes on to net/http.
				v := recover()
				status := sw.statusOr200()
				if v != nil {
					status = sw.status
				}
				attrs := []slog.Attr{
					slog.String("requestId", RequestIDFrom(r.Context())),
					slog.String("method", logMethod(r)),
					slog.String("route", rt.pattern),
					slog.Int("status", status),
					slog.Float64("durationMs", float64(time.Since(start).Microseconds())/1000),
				}
				if v != nil || sw.failed {
					attrs = append(attrs, slog.Bool("aborted", true))
				}
				logger.LogAttrs(r.Context(), slog.LevelInfo, "request", attrs...)
				if v != nil {
					panic(v)
				}
			}()
			next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), routeKey, rt)))
		})
	}
}

// logMethod is r's method for a log line: a standard one as it is, any other "other". A method is a token of the client's
// choice, up to the size limit of the headers (ADR-0020).
func logMethod(r *http.Request) string {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return r.Method
	default:
		return "other"
	}
}

// statusWriter records the status code. Unwrap keeps http.ResponseController working through it.
type statusWriter struct {
	http.ResponseWriter
	status int
	failed bool // a body write failed: the client is gone
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.failed = w.failed || err != nil
	return n, err
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) statusOr200() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}
