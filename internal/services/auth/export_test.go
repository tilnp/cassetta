package auth

import (
	"context"
	"time"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// StartSession starts a session for the stored password, as Login does once it is verified.
func StartSession(ctx context.Context, s *Service) (Issued, error) {
	h, err := s.store.Password(ctx)
	if err != nil {
		return Issued{}, err
	}
	return s.startSession(ctx, "", h)
}

// Len is how many clients b tracks.
func (b *Backoff) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.clients)
}

// WrapVerify wraps s's password check, so a test can count or block verifications.
func WrapVerify(s *Service, wrap func(next func(string) bool) func(string) bool) {
	verify := s.verify
	s.verify = func(h password.Hash, pw string) bool {
		return wrap(func(pw string) bool { return verify(h, pw) })(pw)
	}
}

// SetVerifyWait shortens how long a login waits for a verification slot.
func SetVerifyWait(s *Service, d time.Duration) { s.verifyWait = d }

// SetWriterWait shortens how long a sign-in or sign-out waits for the database's writer.
func SetWriterWait(s *Service, d time.Duration) { s.writerWait = d }

// VerifyWait is how long a login waits for a verification slot.
const VerifyWait = verifyWait

// SetHash replaces how a new password is hashed, for a cheaper hash or to do something meanwhile.
func SetHash(s *Service, hash func(pw string) (password.Hash, error)) { s.hash = hash }
