package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

// ChangePassword replaces the admin's password current with pw, ends every session and starts a new one for this browser: client is the
// rate-limit key, as for Login, and token the session the request came with. In this order: a guest is errs.ErrUnauthorized; a new password that breaks a
// rule is a *errs.ValidationError naming /newPassword, which costs no attempt; a client that must wait, here and at Login together, gets a
// *errs.RateLimitedError; a wrong current password, or no usable stored hash, is a *errs.ValidationError naming /currentPassword, never
// errs.ErrUnauthorized, which means that the session has ended (ADR-0015); the current password as the new one names /newPassword. The new one is
// hashed in the slot that the current one was verified in. errs.ErrUnauthorized also when the session ended meanwhile, by another change for example;
// errs.ErrUnavailable is as for Login. After any error nothing has changed. Log lines never hold a password, a token or the client.
func (s *Service) ChangePassword(ctx context.Context, client, token, current, pw string) (Issued, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Issued{}, fmt.Errorf("auth: change the password: %w", err)
	}
	session, ok := tokenHash(token)
	if !ok {
		return Issued{}, fmt.Errorf("auth: change the password: no session: %w", errs.ErrUnauthorized)
	}
	if err := checkNew("/newPassword", pw); err != nil {
		return Issued{}, err
	}
	if wait := s.backoff.Begin(client); wait > 0 {
		s.log.WarnContext(ctx, "password change rate limited", "retryAfterSeconds", int(wait.Round(time.Second)/time.Second))
		return Issued{}, &errs.RateLimitedError{RetryAfter: wait}
	}
	var next password.Hash
	verified, ok, err := s.check(ctx, current, func() (err error) {
		if next, err = s.hashOther(current, pw); err != nil {
			s.backoff.Succeed(client) // the current password was right
		}
		return err
	})
	if err != nil {
		return Issued{}, err
	}
	if !ok {
		s.log.WarnContext(ctx, "password change refused: the current password is wrong")
		return Issued{}, wrongCurrent()
	}
	is, se := s.newSession()
	var ended int64
	err = boundwait.Write(ctx, s.stopping, s.writerWait, func(ctx context.Context) (err error) {
		ended, err = s.store.ChangePassword(ctx, session, verified, next, se)
		return err
	})
	switch { // the attempt goes on counting in the first two cases, as at a sign-in
	case errors.Is(err, persistence.ErrSessionEnded):
		s.log.WarnContext(ctx, "password change refused: the session ended meanwhile")
		return Issued{}, fmt.Errorf("auth: change the password: %w: %w", errs.ErrUnauthorized, err)
	case errors.Is(err, persistence.ErrPasswordChanged):
		s.log.WarnContext(ctx, "password change refused: the password was changed meanwhile")
		return Issued{}, wrongCurrent()
	}
	s.backoff.Succeed(client) // also when it couldn't be stored: the password was right
	if err != nil {
		return Issued{}, fmt.Errorf("auth: change the password: %w", err)
	}
	s.log.InfoContext(ctx, "the admin changed the password: every session ended, and this browser has a new one", "sessions", ended)
	return is, nil
}

// hashOther hashes pw, which must be another password than current.
func (s *Service) hashOther(current, pw string) (password.Hash, error) {
	a, err := password.Normalize(current)
	if err != nil {
		return password.Hash{}, fmt.Errorf("auth: compare the passwords: %w", err)
	}
	b, err := password.Normalize(pw)
	if err != nil {
		return password.Hash{}, fmt.Errorf("auth: compare the passwords: %w", err)
	}
	if a == b {
		return password.Hash{}, &errs.ValidationError{Fields: []errs.FieldError{{Path: "/newPassword", Rule: "samePassword"}}}
	}
	h, err := s.hash(pw)
	if err != nil {
		return password.Hash{}, fmt.Errorf("auth: hash the new password: %w", err)
	}
	return h, nil
}

// wrongCurrent is the one error of every wrong current password: nothing in it says how it was wrong.
func wrongCurrent() error {
	return &errs.ValidationError{Fields: []errs.FieldError{{Path: "/currentPassword", Rule: "wrongPassword"}}}
}
