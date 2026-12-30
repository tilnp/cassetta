package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Password reads the stored hash from the read pool (persistence.PasswordStore).
func (s *Store) Password(ctx context.Context) (password.Hash, error) {
	return storedPassword(ctx, s.read)
}

func storedPassword(ctx context.Context, q *sqlcgen.Queries) (password.Hash, error) {
	v, err := setting(ctx, q, persistence.SettingAdminPasswordHash)
	if err != nil {
		return password.Hash{}, err
	}
	var phc string
	if json.Unmarshal(v, &phc) != nil { // its error could quote the value
		return password.Hash{}, fmt.Errorf("sqlite: %w: not a string", persistence.ErrPasswordDamaged)
	}
	h, err := password.Parse(phc)
	if err != nil {
		return password.Hash{}, fmt.Errorf("sqlite: %w: %w", persistence.ErrPasswordDamaged, err)
	}
	return h, nil
}

// PasswordNeeded reports whether this is a new installation, in one statement: from one state.
func (s *Store) PasswordNeeded(ctx context.Context) (bool, error) {
	isNew, err := s.read.IsNewInstallation(ctx)
	if err != nil {
		return false, fmt.Errorf("sqlite: whether a password is needed: %w", err)
	}
	return isNew == 1, nil
}

// CreatePassword stores the first password and a session, or neither.
func (s *Store) CreatePassword(ctx context.Context, h password.Hash, se persistence.Session) error {
	return s.finish(ctx, func(ctx context.Context, t *Tx) error {
		isNew, err := t.q.IsNewInstallation(ctx)
		if err != nil {
			return fmt.Errorf("sqlite: create password: %w", err)
		}
		if isNew != 1 {
			return fmt.Errorf("sqlite: create password: this isn't a new installation: %w", errs.ErrConflict)
		}
		if err := t.setPassword(ctx, h); err != nil {
			return err
		}
		return createSession(ctx, t, se)
	})
}

// SetPassword replaces the password and ends every session, both or neither.
func (s *Store) SetPassword(ctx context.Context, h password.Hash) (int64, error) {
	var ended int64
	err := s.finish(ctx, func(ctx context.Context, t *Tx) (err error) {
		if ended, err = t.q.DeleteAllSessions(ctx); err != nil {
			return fmt.Errorf("sqlite: delete all sessions: %w", err)
		}
		return t.setPassword(ctx, h)
	})
	if err != nil {
		return 0, err
	}
	return ended, nil
}

// ChangePassword checks the session and the verified password in the transaction that replaces the one and ends the other. The session comes
// first: whoever changes the password ends it too.
func (s *Store) ChangePassword(ctx context.Context, session []byte, verified, next password.Hash, se persistence.Session) (int64, error) {
	var ended int64
	err := s.finish(ctx, func(ctx context.Context, t *Tx) error {
		if _, err := t.q.SessionByHash(ctx, session); errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("sqlite: change password: %w", persistence.ErrSessionEnded)
		} else if err != nil {
			return fmt.Errorf("sqlite: change password: session: %w", err)
		}
		if err := t.stillStored(ctx, verified); err != nil {
			return fmt.Errorf("sqlite: change password: %w", err)
		}
		var err error
		if ended, err = t.q.DeleteAllSessions(ctx); err != nil {
			return fmt.Errorf("sqlite: delete all sessions: %w", err)
		}
		if err := t.setPassword(ctx, next); err != nil {
			return err
		}
		return createSession(ctx, t, se)
	})
	if err != nil {
		return 0, err
	}
	return ended, nil
}

// AdoptPassword stores the hash that the stored fingerprint was made from.
func (s *Store) AdoptPassword(ctx context.Context, h password.Hash) error {
	return s.finish(ctx, func(ctx context.Context, t *Tx) error {
		if _, err := setting(ctx, t.q, persistence.SettingAdminPasswordHash); !errors.Is(err, errs.ErrNotFound) {
			if err == nil {
				err = fmt.Errorf("sqlite: adopt password: one is stored: %w", errs.ErrConflict)
			}
			return err
		}
		credential, err := setting(ctx, t.q, persistence.SettingAdminCredential)
		if err != nil && !errors.Is(err, errs.ErrNotFound) {
			return err
		}
		if string(credential) != `"`+h.Fingerprint()+`"` { // hex needs no escaping
			return fmt.Errorf("sqlite: adopt password: not the installation's: %w", errs.ErrConflict)
		}
		return t.setPassword(ctx, h)
	})
}

// EndSessionsOfAnotherPassword compares and writes in one transaction: `cassetta set-password` can store another password meanwhile.
func (s *Store) EndSessionsOfAnotherPassword(ctx context.Context) (ended int64, changed bool, err error) {
	err = s.finish(ctx, func(ctx context.Context, t *Tx) error {
		h, err := storedPassword(ctx, t.q)
		if errors.Is(err, errs.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		credential, err := setting(ctx, t.q, persistence.SettingAdminCredential)
		if err != nil && !errors.Is(err, errs.ErrNotFound) {
			return err
		}
		fingerprint := `"` + h.Fingerprint() + `"` // hex needs no escaping
		if string(credential) == fingerprint {
			return nil
		}
		changed = true
		if ended, err = t.q.DeleteAllSessions(ctx); err != nil {
			return fmt.Errorf("sqlite: delete all sessions: %w", err)
		}
		return t.SetSetting(ctx, persistence.SettingAdminCredential, json.RawMessage(fingerprint))
	})
	if err != nil {
		return 0, false, err
	}
	return ended, changed, nil
}

// stillStored is persistence.ErrPasswordChanged unless verified is the stored hash.
func (t *Tx) stillStored(ctx context.Context, verified password.Hash) error {
	stored, err := storedPassword(ctx, t.q)
	if errors.Is(err, errs.ErrNotFound) || errors.Is(err, persistence.ErrPasswordDamaged) || err == nil && stored.Encode() != verified.Encode() {
		return persistence.ErrPasswordChanged
	}
	return err
}

// setPassword stores h and its fingerprint.
func (t *Tx) setPassword(ctx context.Context, h password.Hash) error {
	for key, value := range map[string]string{
		persistence.SettingAdminPasswordHash: h.Encode(), persistence.SettingAdminCredential: h.Fingerprint(),
	} {
		v, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("sqlite: set setting %s: %w", key, err)
		}
		if err := t.SetSetting(ctx, key, v); err != nil {
			return err
		}
	}
	return nil
}
