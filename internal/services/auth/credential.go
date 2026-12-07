package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
)

// fingerprint is the SHA-256 of the hash's PHC string, in hex. It can't be used to sign in or to test password
// guesses: the salt and the key inside the PHC string can't be recovered from it.
func fingerprint(h password.Hash) string {
	sum := sha256.Sum256([]byte(h.Encode()))
	return hex.EncodeToString(sum[:])
}

// EnsureCredential ends every session when the configured hash isn't the one the stored fingerprint
// (admin_credential) was made from, or when none is stored, then stores the new fingerprint: replacing a leaked
// password also ends the sessions opened with it (ADR-0015 amendment). serve runs it before it listens. When the
// sessions can't be deleted the fingerprint isn't stored, so the next start tries again.
func (s *Service) EnsureCredential(ctx context.Context) error {
	value, err := json.Marshal(s.credential)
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
	s.log.InfoContext(ctx, "the admin password hash changed: sessions ended", "sessions", n)
	return nil
}
