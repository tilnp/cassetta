package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// EnsureCredential ends every session when the stored password isn't the one that the stored fingerprint (admin_credential) was made
// from, then stores its fingerprint. Cassetta stores both together, so that only happens after a start of 0.6, which had another
// password from its variable, on the same database (ADR-0015, ADR-0029). serve runs it before it listens. Without a password it does nothing: a
// new installation must stay one until its first password is set. When the sessions can't be deleted the fingerprint isn't stored, so
// the next start tries again.
func (s *Service) EnsureCredential(ctx context.Context) error {
	h, err := s.store.Password(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("auth: read the password: %w", err)
	}
	value, err := json.Marshal(h.Fingerprint())
	if err != nil {
		return fmt.Errorf("auth: credential fingerprint: %w", err)
	}
	stored, err := s.store.Setting(ctx, persistence.SettingAdminCredential)
	switch {
	case errors.Is(err, errs.ErrNotFound):
	case err != nil:
		return fmt.Errorf("auth: read the credential fingerprint: %w", err)
	case string(stored) == string(value):
		return nil
	}
	n, err := s.store.DeleteAllSessions(ctx)
	if err != nil {
		return fmt.Errorf("auth: end the sessions of the previous password: %w", err)
	}
	if err := s.store.SetSetting(ctx, persistence.SettingAdminCredential, value); err != nil {
		return fmt.Errorf("auth: store the credential fingerprint: %w", err)
	}
	s.log.InfoContext(ctx, "the admin password changed: sessions ended", "sessions", n)
	return nil
}
