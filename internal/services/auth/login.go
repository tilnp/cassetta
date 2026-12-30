package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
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
// password, one that can't be normalized (password.Normalize), one replaced before the session is stored, or no usable stored hash,
// is errLoginFailed. A success clears the client's count and replaces the session of previous with a new one in one transaction (see startSession, also
// for its errs.ErrUnavailable), then deletes the expired sessions, whose failure is only logged. Log lines never hold the
// password, a token or the client.
func (s *Service) Login(ctx context.Context, client, pw, previous string) (Issued, error) {
	if wait := s.backoff.Begin(client); wait > 0 {
		s.log.WarnContext(ctx, "login rate limited", "retryAfterSeconds", int(wait.Round(time.Second)/time.Second))
		return Issued{}, &errs.RateLimitedError{RetryAfter: wait}
	}
	h, ok, err := s.check(ctx, pw, nil)
	if err != nil {
		return Issued{}, err
	}
	if !ok {
		s.log.WarnContext(ctx, "login failed")
		return Issued{}, errLoginFailed
	}
	is, err := s.startSession(ctx, previous, h)
	if errors.Is(err, persistence.ErrPasswordChanged) {
		s.log.WarnContext(ctx, "login failed: the password was changed meanwhile")
		return Issued{}, errLoginFailed
	}
	s.backoff.Succeed(client) // also when no session could be stored: the password was right
	if err != nil {
		return Issued{}, err
	}
	s.log.InfoContext(ctx, "admin signed in")
	s.deleteExpired(ctx)
	return is, nil
}

// check verifies pw against the stored hash in a verification slot, and returns that hash if it is right. A password that is empty,
// longer than password.MaxChars characters once normalized (NFC, ADR-0015), or that can't be normalized is refused without
// spending one; an older hash may be of a password shorter than password.MinChars, so that isn't checked here. If pw is right, then (nil: nothing)
// runs in the same slot, and its error is check's.
func (s *Service) check(ctx context.Context, pw string, then func() error) (password.Hash, bool, error) {
	if pw == "" || len(pw) > password.MaxBytes {
		return password.Hash{}, false, nil
	}
	if n, err := password.Chars(pw); err != nil || n > password.MaxChars {
		return password.Hash{}, false, nil
	}
	h, err := s.passwordAndSlot(ctx)
	switch {
	case errors.Is(err, errs.ErrNotFound): // a new installation, until its password is set
		return password.Hash{}, false, nil
	case errors.Is(err, persistence.ErrPasswordDamaged):
		s.log.ErrorContext(ctx, "the stored admin password hash is damaged: every login fails until `cassetta set-password` stores a new one")
		return password.Hash{}, false, nil
	case err != nil:
		return password.Hash{}, false, err
	}
	defer func() { <-s.slots }()
	if !s.verify(h, pw) {
		return password.Hash{}, false, nil
	}
	if then != nil {
		err = then()
	}
	return h, true, err
}

// passwordAndSlot reads the stored hash and takes a verification slot, which the caller gives back, both within verifyWait. With an error
// it holds no slot.
func (s *Service) passwordAndSlot(ctx context.Context) (h password.Hash, err error) {
	err = boundwait.Do(ctx, s.stopping, s.verifyWait, func(ctx context.Context) (err error) {
		if h, err = s.store.Password(ctx); err != nil {
			return fmt.Errorf("auth: read the password: %w", err)
		}
		return s.takeSlot(ctx)
	})
	s.logRefused(ctx, err)
	return h, err
}

// takeSlot waits for a verification slot, which the caller gives back.
func (s *Service) takeSlot(ctx context.Context) error {
	select {
	case s.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("auth: wait for a verification slot: %w", ctx.Err())
	}
}

// logRefused logs why a request got no verification slot, if err says that its wait was ended.
func (s *Service) logRefused(ctx context.Context, err error) {
	switch {
	case errors.Is(err, boundwait.ErrStopping):
		s.log.InfoContext(ctx, "password refused unread: the server is stopping")
	case errors.Is(err, boundwait.ErrLimit):
		s.log.WarnContext(ctx, "password refused unread: the server is too busy to hash it")
	}
}
