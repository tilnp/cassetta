package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// ErrPasswordChanged is a sign-in or a change of the password whose password was replaced after it was verified.
var ErrPasswordChanged = errors.New("the password was changed meanwhile")

// ErrSessionEnded is a request whose session ended after it was admitted.
var ErrSessionEnded = errors.New("the session ended meanwhile")

// Session is an admin session (ADR-0015). Only the SHA-256 of its token is stored; times are whole seconds.
type Session struct {
	TokenHash  []byte    // SHA-256 of the cookie token
	CreatedAt  time.Time //
	ExpiresAt  time.Time // the absolute expiry
	LastSeenAt time.Time // the last request; the idle expiry follows from it
}

// SessionStore keeps admin sessions. Its writes never bump db_generation: a session changes no statistic (ADR-0013).
type SessionStore interface {
	// StartSession stores s and deletes the session with the hash previous (nil: none), which it replaces: both or
	// neither. verified is the password it is for: ErrPasswordChanged, and nothing changes, when that isn't the stored one any
	// more. errs.ErrConflict when s's hash exists.
	StartSession(ctx context.Context, s Session, previous []byte, verified password.Hash) error
	// SessionByHash is the session with this token hash; errs.ErrNotFound when there is none.
	SessionByHash(ctx context.Context, tokenHash []byte) (Session, error)
	// TouchSession moves last_seen_at forward to at (never back); a missing session is no error.
	TouchSession(ctx context.Context, tokenHash []byte, at time.Time) error
	// DeleteSession deletes a session and reports whether there was one; a missing one is no error.
	DeleteSession(ctx context.Context, tokenHash []byte) (bool, error)
	// DeleteExpiredSessions deletes every session whose expiry is at or before now or that was last seen at or before
	// idleCutoff.
	DeleteExpiredSessions(ctx context.Context, now, idleCutoff time.Time) error
}
