// Package errs holds the typed errors services return. The api layer maps them to HTTP problems in one place
// (ADR-0025); any other error is a 500. Wrap them with fmt.Errorf("…: %w", errs.ErrNotFound) to add context for
// the log: the wrapped text never reaches a response.
package errs

import (
	"errors"
	"strings"
	"time"
)

// Sentinel errors, matched with errors.Is.
var (
	ErrNotFound     = errors.New("not found")              // 404; also what a guest gets for hidden things
	ErrConflict     = errors.New("conflict")               // 409
	ErrBusy         = errors.New("another job is running") // 409: the global job lock is held (ADR-0017)
	ErrUnauthorized = errors.New("unauthorized")           // 401: no valid session, or a failed login
	ErrForbidden    = errors.New("forbidden")              // 403
	ErrTooLarge     = errors.New("content too large")      // 413
	ErrUnsupported  = errors.New("unsupported media type") // 415
	ErrUnavailable  = errors.New("unavailable")            // 503
)

// FieldError is one failed validation rule. It names the field and the rule, never the submitted value.
type FieldError struct {
	Path string // JSON pointer or parameter name
	Rule string // e.g. "maxLength", "required", "enum"
}

// ValidationError is a 400 listing the failing fields.
type ValidationError struct {
	Fields []FieldError
}

// Error lists the failing fields and rules (never values), for the debug log.
func (e *ValidationError) Error() string {
	if len(e.Fields) == 0 {
		return "validation failed"
	}
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Path + " " + f.Rule
	}
	return "validation failed: " + strings.Join(parts, ", ")
}

// RateLimitedError is a 429; RetryAfter is sent as the Retry-After header (whole seconds, rounded up, at least 1).
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string { return "rate limited" }
