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
// clears the client's count, deletes the session of previous and the expired ones, and starts a new session; these writes
// together wait for the database's writer at most boundwait.WriterLimit, and not once the server is told to stop: then
// errs.ErrUnavailable. Log lines never hold the password, a token or the client.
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
	var is Issued
	err = boundwait.Write(ctx, s.stopping, s.writerWait, func(ctx context.Context) (err error) {
		is, err = s.replaceSession(ctx, previous)
		return err
	})
	if err != nil {
		return Issued{}, fmt.Errorf("auth: log in: %w", err)
	}
	s.log.InfoContext(ctx, "admin signed in")
	return is, nil
}

// replaceSession deletes the session of previous and the expired ones, then starts a new one. A delete that fails is
// logged and left to the next login, unless ctx has ended: then nothing more is tried.
func (s *Service) replaceSession(ctx context.Context, previous string) (Issued, error) {
	if _, err := s.endSession(ctx, previous); ctx.Err() != nil {
		return Issued{}, ctx.Err()
	} else if err != nil { // a rotation, not a sign-out: not logged as one
		s.log.WarnContext(ctx, "the previous session was not deleted at login", "err", err.Error())
	}
	now := s.now()
	if _, err := s.store.DeleteExpiredSessions(ctx, now, now.Add(-IdleTimeout)); ctx.Err() != nil {
		return Issued{}, ctx.Err()
	} else if err != nil {
		s.log.WarnContext(ctx, "expired sessions were not deleted at login", "err", err.Error())
	}
	return s.startSession(ctx)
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
