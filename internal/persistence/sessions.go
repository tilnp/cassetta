package persistence

import (
	"context"
	"time"
)

// Session is an admin session (ADR-0015). Only the SHA-256 of its token is stored; times are whole seconds.
type Session struct {
	TokenHash  []byte    // SHA-256 of the cookie token
	CreatedAt  time.Time //
	ExpiresAt  time.Time // the absolute expiry
	LastSeenAt time.Time // the last request; the idle expiry follows from it
}

// Expired names the sessions that are over: whose expiry is at or before Now, or that were last seen at or before
// IdleCutoff. The zero Expired names none.
type Expired struct {
	Now, IdleCutoff time.Time
}

// SessionStore keeps admin sessions. Its writes never bump db_generation: a session changes no statistic (ADR-0013).
type SessionStore interface {
	// StartSession stores s, in one transaction with what a sign-in clears away: the session with the hash previous (nil:
	// none) and those Expired names. All of it happens or none; errs.ErrConflict when s's hash exists.
	StartSession(ctx context.Context, s Session, previous []byte, x Expired) error
	// SessionByHash is the session with this token hash; errs.ErrNotFound when there is none.
	SessionByHash(ctx context.Context, tokenHash []byte) (Session, error)
	// TouchSession moves last_seen_at forward to at (never back); a missing session is no error.
	TouchSession(ctx context.Context, tokenHash []byte, at time.Time) error
	// DeleteSession deletes a session and reports whether there was one; a missing one is no error.
	DeleteSession(ctx context.Context, tokenHash []byte) (bool, error)
	// DeleteAllSessions deletes every session and returns how many.
	DeleteAllSessions(ctx context.Context) (int64, error)
}
