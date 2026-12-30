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

// errWrongCode is the error of every wrong setup code: nothing in it says how it was wrong (ADR-0025).
var errWrongCode = fmt.Errorf("auth: wrong setup code: %w", errs.ErrUnauthorized)

// PasswordNeeded reports whether this is a new installation, whose admin password is still to be set (ADR-0015). Everyone may know: the app leads
// each visitor to the setup page then.
func (s *Service) PasswordNeeded(ctx context.Context) (bool, error) {
	needed, err := s.store.PasswordNeeded(ctx)
	if err != nil {
		return false, fmt.Errorf("auth: %w", err)
	}
	return needed, nil
}

// SetFirstPassword sets the admin's password on a new installation for whoever has the setup code, and signs them in: client is the
// rate-limit key, as for Login. In this order: errs.ErrConflict once a password is set, whatever the code; a wrong code is
// errWrongCode, or a *errs.RateLimitedError while the client waits, which the right code doesn't have to; a password that breaks a rule is a
// *errs.ValidationError naming /password. The password is hashed in one of Login's verification slots, so only who has the code can cost that
// memory. The store decides between several at once: one succeeds, the others conflict. errs.ErrUnavailable is as for Login. After any
// error but the conflict the code still counts. Log lines never hold the code, the password or the client.
func (s *Service) SetFirstPassword(ctx context.Context, client, code, pw string) (Issued, error) {
	if err := boundwait.Do(ctx, s.stopping, s.verifyWait, s.setupOpen); err != nil {
		return Issued{}, err
	}
	if !s.setupCode.Matches(code) {
		if wait := s.codeBackoff.Begin(client); wait > 0 {
			s.log.WarnContext(ctx, "setup code rate limited", "retryAfterSeconds", int(wait.Round(time.Second)/time.Second))
			return Issued{}, &errs.RateLimitedError{RetryAfter: wait}
		}
		s.log.WarnContext(ctx, "wrong setup code")
		return Issued{}, errWrongCode
	}
	if err := checkNew("/password", pw); err != nil {
		return Issued{}, err
	}
	h, err := s.hashInSlot(ctx, pw)
	if err != nil {
		return Issued{}, err
	}
	is, se := s.newSession()
	err = boundwait.Write(ctx, s.stopping, s.writerWait, func(ctx context.Context) error {
		return s.store.CreatePassword(ctx, h, se)
	})
	if err != nil {
		return Issued{}, fmt.Errorf("auth: store the first password: %w", err)
	}
	s.codeBackoff.Succeed(client)
	s.log.InfoContext(ctx, "the admin password is set, and the admin signed in")
	return is, nil
}

// checkNew applies the rules for a new password: one that breaks a rule is a *errs.ValidationError naming path.
func checkNew(path, pw string) error {
	var rule *password.RuleError
	if err := password.Check(pw); errors.As(err, &rule) {
		return &errs.ValidationError{Fields: []errs.FieldError{{Path: path, Rule: rule.Rule}}}
	} else if err != nil {
		return fmt.Errorf("auth: check the new password: %w", err)
	}
	return nil
}

// setupOpen is nil while the first password is still to be set, and errs.ErrConflict from then on.
func (s *Service) setupOpen(ctx context.Context) error {
	needed, err := s.PasswordNeeded(ctx)
	if err == nil && !needed {
		err = fmt.Errorf("auth: a password is set: %w", errs.ErrConflict)
	}
	return err
}

// hashInSlot hashes a new password in a verification slot, unless another one was set while it waited.
func (s *Service) hashInSlot(ctx context.Context, pw string) (password.Hash, error) {
	err := boundwait.Do(ctx, s.stopping, s.verifyWait, func(ctx context.Context) error {
		if err := s.takeSlot(ctx); err != nil {
			return err
		}
		if err := s.setupOpen(ctx); err != nil {
			<-s.slots
			return err
		}
		return nil
	})
	s.logRefused(ctx, err)
	if err != nil {
		return password.Hash{}, err
	}
	defer func() { <-s.slots }()
	h, err := s.hash(pw)
	if err != nil {
		return password.Hash{}, fmt.Errorf("auth: hash the first password: %w", err)
	}
	return h, nil
}
