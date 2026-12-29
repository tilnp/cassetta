// Package auth signs the admin in and out and resolves session tokens to roles (ADR-0015 and its M4 amendment).
// The database holds only the SHA-256 of a token; the token itself goes only into the cookie.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/domain/setupcode"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

// Session lifetimes (ADR-0015 amendment).
const (
	IdleTimeout     = 7 * 24 * time.Hour  // without a request
	AbsoluteTimeout = 30 * 24 * time.Hour // after login, however active
	TouchInterval   = time.Minute         // last_seen_at is written at most this often
	// touchTimeout bounds the writes a request can do without (a touch, a delete of expired sessions): one waiting longer for the
	// writer, held by a long job, is skipped, so a request never waits for the job.
	touchTimeout = time.Second
)

// tokenBytes is a token's size: 256 bits from crypto/rand.
const tokenBytes = 32

// tokenLen is a token's length in unpadded base64url.
var tokenLen = base64.RawURLEncoding.EncodedLen(tokenBytes)

var tokenEncoding = base64.RawURLEncoding.Strict()

// Store is what the service reads and writes.
type Store interface {
	persistence.SessionStore
	persistence.SettingsStore
	persistence.PasswordStore
}

// Options configure a Service. Zero values are the defaults.
type Options struct {
	Now    func() time.Time // the clock; time.Now when nil
	Logger *slog.Logger     // nil discards
	// SetupCode is what SetFirstPassword asks for on a new installation; the zero Code lets nobody set a password.
	SetupCode setupcode.Code
	// Stopping is done once the server is told to stop: a login still waiting for a verification slot, and a login or
	// sign-out waiting for the database's writer, are then refused (503). nil: never.
	Stopping context.Context
}

// Service signs the admin in and out and manages sessions. It reads the password's hash from the store at every sign-in and never
// keeps it: a new password counts at once, whichever process stored it (ADR-0015).
type Service struct {
	store   Store
	now     func() time.Time
	log     *slog.Logger
	backoff *Backoff
	// setupCode and its own limiter, apart from the sign-in's: wrong codes make no sign-in wait.
	setupCode   setupcode.Code
	codeBackoff *Backoff
	verify      func(h password.Hash, pw string) bool
	hash        func(pw string) (password.Hash, error)
	slots       chan struct{} // one per verification that may run
	verifyWait  time.Duration
	writerWait  time.Duration   // boundwait.WriterLimit, shorter in tests
	stopping    context.Context // see Options.Stopping
}

// NewService returns the auth service.
func NewService(store Store, opts Options) *Service {
	s := &Service{
		store: store, now: opts.Now, log: opts.Logger, verify: password.Hash.Verify, hash: password.New,
		setupCode:  opts.SetupCode,
		slots:      make(chan struct{}, maxVerifications),
		verifyWait: verifyWait,
		writerWait: boundwait.WriterLimit,
		stopping:   opts.Stopping,
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	s.backoff, s.codeBackoff = NewBackoff(s.now, MaxClients), NewBackoff(s.now, MaxClients)
	return s
}

// Issued is a new session's token, for the cookie, and its absolute expiry.
type Issued struct {
	Token     string
	ExpiresAt time.Time
}

// startSession stores a new session for who gave the password of the hash verified, and returns its token; one replaced meanwhile is
// persistence.ErrPasswordChanged. The session of the token previous ("" for none), which it
// replaces, is deleted in the same transaction: a sign-in never leaves it behind, and one that fails doesn't end it. It waits for the database's writer at most
// boundwait.WriterLimit, and not once the server is told to stop: then errs.ErrUnavailable.
func (s *Service) startSession(ctx context.Context, previous string, verified password.Hash) (Issued, error) {
	is, se := s.newSession()
	old, _ := tokenHash(previous) // nil for a token that can't be one of ours
	err := boundwait.Write(ctx, s.stopping, s.writerWait, func(ctx context.Context) error {
		return s.store.StartSession(ctx, se, old, verified)
	})
	if err != nil {
		return Issued{}, fmt.Errorf("auth: start a session: %w", err)
	}
	return is, nil
}

// newSession makes a session: the token for the cookie, and what the store keeps of it.
func (s *Service) newSession() (Issued, persistence.Session) {
	raw := make([]byte, tokenBytes)
	_, _ = rand.Read(raw) // crypto/rand.Read never returns an error
	created := s.now().Truncate(time.Second)
	h := sha256.Sum256(raw)
	se := persistence.Session{TokenHash: h[:], CreatedAt: created, ExpiresAt: created.Add(AbsoluteTimeout), LastSeenAt: created}
	return Issued{Token: tokenEncoding.EncodeToString(raw), ExpiresAt: se.ExpiresAt}, se
}

// deleteExpired clears the expired sessions away after a sign-in. That is only housekeeping, since they no longer count: a
// failure is logged and left to the next sign-in, and it waits for the writer no longer than a touch does.
func (s *Service) deleteExpired(ctx context.Context) {
	now := s.now()
	err := boundwait.Do(ctx, s.stopping, touchTimeout, func(ctx context.Context) error {
		return s.store.DeleteExpiredSessions(ctx, now, now.Add(-IdleTimeout))
	})
	if err != nil {
		s.log.WarnContext(ctx, "expired sessions were not deleted", "err", err.Error())
	}
}

// tokenHash is the SHA-256 of a well-formed token; ok is false for anything that can't be one of ours, which then
// never reaches the database.
func tokenHash(token string) (hash []byte, ok bool) {
	if len(token) != tokenLen {
		return nil, false
	}
	raw, err := tokenEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenBytes {
		return nil, false
	}
	h := sha256.Sum256(raw)
	return h[:], true
}

// Authenticate resolves a cookie token: Admin for a live session, Guest for no token, a malformed one, an unknown
// one or an expired one (whose row it deletes). A lookup that fails is an error with the Guest role (fail closed).
// A live session's last_seen_at moves at most once a TouchInterval; a failed touch is logged and ignored.
func (s *Service) Authenticate(ctx context.Context, token string) (access.Role, error) {
	h, ok := tokenHash(token)
	if !ok {
		return access.Guest, nil
	}
	se, err := s.store.SessionByHash(ctx, h)
	if errors.Is(err, errs.ErrNotFound) {
		return access.Guest, nil
	}
	if err != nil {
		return access.Guest, fmt.Errorf("auth: look up a session: %w", err)
	}
	now := s.now()
	if expired(se, now) {
		dctx, cancel := context.WithTimeout(ctx, touchTimeout)
		_, err := s.store.DeleteSession(dctx, h)
		cancel()
		if err != nil { // the next login deletes it
			s.log.WarnContext(ctx, "an expired session was not deleted", "err", err.Error())
		}
		return access.Guest, nil
	}
	if now.Sub(se.LastSeenAt) >= TouchInterval {
		tctx, cancel := context.WithTimeout(ctx, touchTimeout)
		err := s.store.TouchSession(tctx, h, now.Truncate(time.Second))
		cancel()
		if err != nil {
			s.log.WarnContext(ctx, "session last-seen time not updated", "err", err.Error())
		}
	}
	return access.Admin, nil
}

// expired reports whether a session is past its absolute expiry or was idle for too long.
func expired(se persistence.Session, now time.Time) bool {
	return !now.Before(se.ExpiresAt) || !now.Before(se.LastSeenAt.Add(IdleTimeout))
}

// Logout deletes the session of token; a token that names none is no error. It waits for the database's writer at most
// boundwait.WriterLimit, and not once the server is told to stop: then errs.ErrUnavailable, and the session still counts.
// Only an ended session is logged.
func (s *Service) Logout(ctx context.Context, token string) error {
	var ended bool
	err := boundwait.Write(ctx, s.stopping, s.writerWait, func(ctx context.Context) (err error) {
		ended, err = s.endSession(ctx, token)
		return err
	})
	if err != nil {
		return fmt.Errorf("auth: log out: %w", err)
	}
	if ended {
		s.log.InfoContext(ctx, "admin signed out")
	}
	return nil
}

// endSession deletes the session of token and reports whether there was one. It looks the session up first, on the read
// pool: a token that names none, which anyone can send, never waits for the writer. Nor does that of an expired session,
// which is over already; the next login deletes its row.
func (s *Service) endSession(ctx context.Context, token string) (bool, error) {
	h, ok := tokenHash(token)
	if !ok {
		return false, nil
	}
	se, err := s.store.SessionByHash(ctx, h)
	if errors.Is(err, errs.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if expired(se, s.now()) {
		return false, nil
	}
	return s.store.DeleteSession(ctx, h)
}
