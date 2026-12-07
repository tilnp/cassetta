package auth

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Login limits (ADR-0015 amendment).
const (
	// MaxPasswordChars is the longest password Login checks; a longer one fails like a wrong one (ADR-0015).
	MaxPasswordChars = 1024
	// maxVerifications run at once: each takes the hash's memory (64 MiB by default).
	maxVerifications = 2
	// verifyWait is how long a login waits for a verification slot before it gets the generic 503.
	verifyWait = 10 * time.Second
)

// errLoginFailed is the one error of every failed login (ADR-0025): nothing in it says why.
var errLoginFailed = fmt.Errorf("auth: login failed: %w", errs.ErrUnauthorized)

// Login signs the admin in: client is the rate-limit key (an IPv4 address or an IPv6 /64), pw the submitted
// password, previous the session token the request came with ("" for none). In order: a client that must wait gets
// a *errs.RateLimitedError and no password is checked; at most 2 verifications run at once (a login that waits more
// than 10 s for a slot gets errs.ErrUnavailable); a wrong, empty or over-long password, or an unusable stored hash,
// is errLoginFailed. A success clears the client's count, deletes the session of previous and the expired ones, and
// starts a new session. Log lines never hold the password, a token or the client.
func (s *Service) Login(ctx context.Context, client, pw, previous string) (Issued, error) {
	if wait := s.backoff.Begin(client); wait > 0 {
		s.log.WarnContext(ctx, "login rate limited", "retryAfterSeconds", int(wait.Round(time.Second)/time.Second))
		return Issued{}, &errs.RateLimitedError{RetryAfter: wait}
	}
	ok, err := s.check(ctx, pw)
	if err != nil {
		return Issued{}, err
	}
	if !ok {
		s.log.WarnContext(ctx, "login failed")
		return Issued{}, errLoginFailed
	}
	s.backoff.Succeed(client)
	if _, err := s.endSession(ctx, previous); err != nil { // a rotation, not a sign-out: not logged as one
		s.log.WarnContext(ctx, "the previous session was not deleted at login", "err", err.Error())
	}
	now := s.now()
	if _, err := s.store.DeleteExpiredSessions(ctx, now, now.Add(-IdleTimeout)); err != nil {
		s.log.WarnContext(ctx, "expired sessions were not deleted at login", "err", err.Error())
	}
	is, err := s.startSession(ctx)
	if err != nil {
		return Issued{}, err
	}
	s.log.InfoContext(ctx, "admin signed in")
	return is, nil
}

// check verifies pw against the admin's hash in a verification slot. An empty or over-long password is refused
// without spending one.
func (s *Service) check(ctx context.Context, pw string) (bool, error) {
	if pw == "" || len(pw) > 4*MaxPasswordChars || utf8.RuneCountInString(pw) > MaxPasswordChars {
		return false, nil
	}
	if !s.hashOK {
		s.log.ErrorContext(ctx, "no usable admin password hash is configured: every login fails")
		return false, nil
	}
	wctx, cancel := context.WithTimeout(ctx, s.verifyWait)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
	case <-wctx.Done():
		if errors.Is(ctx.Err(), context.Canceled) {
			return false, ctx.Err()
		}
		s.log.WarnContext(ctx, "login refused: every password verification slot is busy")
		return false, fmt.Errorf("auth: no verification slot: %w", errs.ErrUnavailable)
	}
	defer func() { <-s.slots }()
	return s.verify(pw), nil
}
