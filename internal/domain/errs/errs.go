// Package errs holds the typed errors services return. The api layer maps them to HTTP problems in one place
// (ADR-0025); any other error is a 500. Wrap them with fmt.Errorf("…: %w", errs.ErrNotFound) to add context for
// the log: the wrapped text never reaches a response.
package errs

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sentinel errors, matched with errors.Is.
var (
	ErrNotFound     = errors.New("not found")              // 404; also what a guest gets for hidden things
	ErrConflict     = errors.New("conflict")               // 409
	ErrBusy         = errors.New("another job is running") // 409: the job lock (ADR-0017) or upload guard is held
	ErrUnauthorized = errors.New("unauthorized")           // 401: no valid session, or a failed login
	ErrForbidden    = errors.New("forbidden")              // 403
	ErrTooLarge     = errors.New("content too large")      // 413
	ErrUnsupported  = errors.New("unsupported media type") // 415
	ErrUnavailable  = errors.New("unavailable")            // 503
)

// Conflicts a client can act on, each sent as a problem type of its own (ADR-0025); errors.Is finds ErrConflict in them.
var (
	ErrSetupRequired  = fmt.Errorf("no current account, setup isn't done: %w", ErrConflict)
	ErrAccountChanged = fmt.Errorf("the account changed: %w", ErrConflict)
	ErrNotEnoughSpace = fmt.Errorf("not enough disk space: %w", ErrConflict)
)

// FieldError is one failed validation rule. It names the field and the rule, never the submitted value.
type FieldError struct {
	Path string // JSON pointer or parameter name
	Rule string // e.g. "maxLength", "required", "enum"
}

// ProblemType names a problem a client can act on, which the api sends as a type of its own (its URI, title and
// detail are listed in docs/api/problems.md) instead of its status's generic problem.
type ProblemType string

// Problem types.
const (
	// ProblemUsernameMismatch is an export or a backup of another ListenBrainz user than the account's, uploaded without the
	// confirmation that takes it anyway.
	ProblemUsernameMismatch ProblemType = "username-mismatch"
	// ProblemBackupTooNew is a backup in a format this version doesn't know yet (ADR-0019).
	ProblemBackupTooNew ProblemType = "backup-too-new"
	// ProblemNotEnoughSpace is ErrNotEnoughSpace: the disk has too little room for a restore.
	ProblemNotEnoughSpace ProblemType = "not-enough-space"
	// ProblemJobRunning is ErrBusy: another job holds the job lock, or another upload the upload guard.
	ProblemJobRunning ProblemType = "job-running"
	// ProblemSetupRequired is ErrSetupRequired: there is no account to import into or to sync yet.
	ProblemSetupRequired ProblemType = "setup-required"
	// ProblemAccountChanged is ErrAccountChanged: the account an upload was checked against is no longer current.
	ProblemAccountChanged ProblemType = "account-changed"
)

// MaxFields is the most failing fields a 400 and its log line list; the rest are left out (ADR-0025).
const MaxFields = 100

// ValidationError is a 400 listing the failing fields. A Type sends it as that problem type; empty, it is the
// generic 400.
type ValidationError struct {
	Type   ProblemType
	Fields []FieldError
}

// Error lists the failing fields and rules (never values), at most MaxFields of them, for the debug log.
func (e *ValidationError) Error() string {
	if len(e.Fields) == 0 {
		return "validation failed"
	}
	fields := e.Fields[:min(len(e.Fields), MaxFields)]
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = f.Path + " " + f.Rule
	}
	return "validation failed: " + strings.Join(parts, ", ")
}

// RateLimitedError is a 429; RetryAfter is sent as the Retry-After header (whole seconds, rounded up, at least 1).
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string { return "rate limited" }
