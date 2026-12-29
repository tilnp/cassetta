package auth

import (
	"context"
	"fmt"
)

// EnsureCredential ends every session when the stored password isn't the one that the stored fingerprint (admin_credential) was made
// from, then stores its fingerprint. Cassetta stores both together, so that only happens after a start of 0.6, which had another
// password from its variable, on the same database (ADR-0015, ADR-0029). serve runs it before it listens. Without a password it does nothing: a
// new installation must stay one until its first password is set. When the sessions can't be deleted the fingerprint isn't stored, so
// the next start tries again.
func (s *Service) EnsureCredential(ctx context.Context) error {
	n, changed, err := s.store.EndSessionsOfAnotherPassword(ctx)
	if err != nil {
		return fmt.Errorf("auth: end the sessions of another password: %w", err)
	}
	if changed {
		s.log.InfoContext(ctx, "the admin password changed: sessions ended", "sessions", n)
	}
	return nil
}
