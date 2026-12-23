package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

// Login limits (ADR-0015 amendment).
const (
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
// than 10 s for a slot, or until the server is told to stop, gets errs.ErrUnavailable); a wrong, empty or over-long
// password, one that can't be normalized (password.Normalize), or an unusable stored hash, is errLoginFailed. A success
// clears the client's count and replaces the session of previous with a new one in one transaction (see startSession, also
// for its errs.ErrUnavailable), then deletes the expired sessions, whose failure is only logged. Log lines never hold the
// password, a token or the client.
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
	is, err := s.startSession(ctx, previous)
	if err != nil {
		return Issued{}, err
	}
	s.log.InfoContext(ctx, "admin signed in")
	s.deleteExpired(ctx)
	return is, nil
}

// check verifies pw against the admin's hash in a verification slot. A password that is empty, longer than
// password.MaxChars characters once normalized (NFC, ADR-0015), or that can't be normalized is refused without
// spending one; a hash from another tool may be shorter than password.MinChars, so that isn't checked here.
func (s *Service) check(ctx context.Context, pw string) (bool, error) {
	if pw == "" || len(pw) > password.MaxBytes {
		return false, nil
	}
	if n, err := password.Chars(pw); err != nil || n > password.MaxChars {
		return false, nil
	}
	if !s.hashOK {
		s.log.ErrorContext(ctx, "no usable admin password hash is configured: every login fails")
		return false, nil
	}
	err := boundwait.Do(ctx, s.stopping, s.verifyWait, func(ctx context.Context) error {
		select {
		case s.slots <- struct{}{}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	switch {
	case errors.Is(err, boundwait.ErrStopping):
		s.log.InfoContext(ctx, "login refused: the server is stopping")
	case errors.Is(err, boundwait.ErrLimit):
		s.log.WarnContext(ctx, "login refused: every password verification slot is busy")
	}
	if err != nil {
		return false, fmt.Errorf("auth: wait for a verification slot: %w", err)
	}
	defer func() { <-s.slots }()
	return s.verify(pw), nil
}
