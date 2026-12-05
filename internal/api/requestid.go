package api

import (
	"context"
	"crypto/rand"
	"net/http"
)

type ctxKey int

const (
	requestIDKey ctxKey = iota
	routeKey
)

// RequestID gives every request a fresh random id, sent as X-Request-Id and kept in the context for logs and
// problem bodies (ADR-0025). An incoming X-Request-Id is ignored: a client must not choose ids in our logs.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := rand.Text()
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// RequestIDFrom returns the request id stored by RequestID, or "".
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}
