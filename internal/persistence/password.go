package persistence

import (
	"context"
	"errors"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// ErrPasswordDamaged is a stored password hash that isn't one. It is never the same as none: only without one can a password be set
// with the setup code (ADR-0015).
var ErrPasswordDamaged = errors.New("the stored password hash is damaged")

// PasswordStore keeps the admin's password hash (ADR-0015). Each write stores the hash and its fingerprint (SettingAdminCredential) in one
// transaction, whose context bounds only the wait for the writer. No error quotes a hash.
type PasswordStore interface {
	// Password is the stored hash; errs.ErrNotFound without one, ErrPasswordDamaged when it can't be read.
	Password(ctx context.Context) (password.Hash, error)
	// PasswordNeeded reports whether this is a new installation: no account, no stored hash, and no fingerprint of an earlier one.
	PasswordNeeded(ctx context.Context) (bool, error)
	// CreatePassword stores the first password of a new installation and the session s of who set it. errs.ErrConflict, and nothing is
	// stored, when it isn't new any more.
	CreatePassword(ctx context.Context, h password.Hash, s Session) error
	// SetPassword replaces the password, whatever is stored, and deletes every session. It returns how many.
	SetPassword(ctx context.Context, h password.Hash) (int64, error)
	// ChangePassword replaces the password verified with next, deletes every session and stores s, the new one of who changed it. It returns how
	// many sessions ended. ErrSessionEnded when the session with the hash session, which asked for it, doesn't exist any more, and
	// ErrPasswordChanged when verified isn't the stored password any more: then nothing changes.
	ChangePassword(ctx context.Context, session []byte, verified, next password.Hash, s Session) (int64, error)
	// AdoptPassword stores h, the hash the sessions belong to already, and keeps them. errs.ErrConflict, and nothing is stored, when h isn't
	// the one the stored fingerprint was made from, or when a hash is stored, a damaged one included.
	AdoptPassword(ctx context.Context, h password.Hash) error
	// EndSessionsOfAnotherPassword deletes every session and stores the fingerprint of the stored password, when the stored fingerprint is
	// another one's or missing. It reports whether it was, and how many sessions ended. Without a password it does nothing.
	EndSessionsOfAnotherPassword(ctx context.Context) (ended int64, changed bool, err error)
}
