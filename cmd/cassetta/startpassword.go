package main

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/setupcode"
	"github.com/tilnp/cassetta/internal/persistence"
)

// refusal is why serve doesn't start: nobody could sign in. It says how to go on.
type refusal struct{ why string }

func (r refusal) Error() string { return r.why + ": " + howToSetPassword }

// howToSetPassword ends every refusal. `docker exec` needs a running container, and this one has just ended.
const howToSetPassword = "store a password with `cassetta set-password`, in Docker with " +
	"`docker run --rm -it -v cassetta-data:/data <image> set-password` (your volume and image; `docker exec` needs a running container)"

// ensurePassword makes sure that somebody can sign in (ADR-0015), before serve listens. It reports whether this is a new installation,
// whose first password is still to be set. Any other one has a stored password, or takes over the one 0.6 had in its variable, or serve must
// not start: an installation with data never opens the setup by accident.
func ensurePassword(ctx context.Context, store persistence.PasswordStore, env oldVariable, logger *slog.Logger) (needed bool, err error) {
	_, err = store.Password(ctx)
	switch {
	case errors.Is(err, persistence.ErrPasswordDamaged):
		return false, refusal{"the stored admin password is damaged"}
	case errors.Is(err, errs.ErrNotFound):
		if needed, err = store.PasswordNeeded(ctx); err != nil {
			return false, err
		}
		if !needed {
			if err := adoptOldVariable(ctx, store, env); err != nil {
				return false, err
			}
			logger.InfoContext(ctx, "the admin password of "+varAdminPasswordHash+" is stored in the database from now on")
		}
	case err != nil:
		return false, err
	}
	if env.set() {
		logger.WarnContext(ctx, varAdminPasswordHash+" isn't used any more: remove it (and its _FILE form); "+
			"`cassetta set-password` changes the password")
	}
	return needed, nil
}

const setupCodeMsg = "Cassetta is new and has no password yet: open it in a browser and enter this setup code there; " +
	"it works once, and only until the next restart"

// logSetupCode writes the one line that shows the setup code, whatever the log level is: without it nobody could set Cassetta up. It is the
// only secret that a log line may hold (ADR-0020).
func logSetupCode(stderr io.Writer, code setupcode.Code) {
	slog.New(slog.NewJSONHandler(stderr, nil)).Warn(setupCodeMsg, "setupCode", code.Reveal())
}
