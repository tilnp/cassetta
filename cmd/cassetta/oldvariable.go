package main

import (
	"bytes"
	"context"
	"errors"
	"os"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Up to 0.6 the admin's password was the hash in this variable, or in the file that its _FILE form names. The first start of a newer version
// takes it over into the database. v1.0.0 can remove this file: ensurePassword then refuses where it calls adoptOldVariable.
const varAdminPasswordHash = "CASSETTA_ADMIN_PASSWORD_HASH" //nolint:gosec // a variable name, not a credential

// oldVariable is that variable as the environment has it. It is only read when there is something to take over, and then an invalid one is a
// reason to refuse: elsewhere it stops nothing.
type oldVariable struct{ value, file string }

func readOldVariable() oldVariable {
	return oldVariable{value: os.Getenv(varAdminPasswordHash), file: os.Getenv(varAdminPasswordHash + "_FILE")}
}

func (v oldVariable) set() bool { return v.value != "" || v.file != "" }

// hash reads the variable's hash. Its errors are refusals, which never show the value, nor the file's name or content.
func (v oldVariable) hash() (password.Hash, error) {
	value := v.value
	switch {
	case !v.set():
		return password.Hash{}, refusal{"no admin password is stored"}
	case v.value != "" && v.file != "":
		return password.Hash{}, refusal{"no admin password is stored, and " + varAdminPasswordHash + " is set both directly and as _FILE"}
	case v.file != "":
		b, err := os.ReadFile(v.file)
		if err != nil {
			return password.Hash{}, refusal{"no admin password is stored, and the file of " + varAdminPasswordHash + "_FILE can't be read"}
		}
		value = string(bytes.TrimRight(b, "\r\n"))
	}
	h, err := password.Parse(value)
	if err != nil {
		return password.Hash{}, refusal{"no admin password is stored, and " + varAdminPasswordHash + " isn't an argon2id hash"}
	}
	return h, nil
}

// adoptOldVariable stores the variable's hash, if it is the one that this installation used last. The sessions stay.
func adoptOldVariable(ctx context.Context, store persistence.PasswordStore, env oldVariable) error {
	h, err := env.hash()
	if err != nil {
		return err
	}
	err = store.AdoptPassword(ctx, h)
	if errors.Is(err, errs.ErrConflict) {
		return refusal{"no admin password is stored, and " + varAdminPasswordHash + " isn't the one this installation used last"}
	}
	return err
}
