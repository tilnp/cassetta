// Package access holds the two roles (ADR-0015) and carries the caller's role in a context. The API sets it from
// the session; services check it (authorization is enforced in services, not only in handlers or the UI).
package access

import (
	"context"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Role is the caller's role.
type Role uint8

// Roles. The zero value is Guest, so a missing or forgotten role grants nothing.
const (
	Guest Role = iota
	Admin
)

func (r Role) String() string {
	switch r {
	case Guest:
		return "guest"
	case Admin:
		return "admin"
	default:
		return fmt.Sprintf("role(%d)", uint8(r))
	}
}

type ctxKey struct{}

// WithRole returns ctx carrying role r.
func WithRole(ctx context.Context, r Role) context.Context {
	return context.WithValue(ctx, ctxKey{}, r)
}

// RoleOf is the role ctx carries; Guest when it carries none.
func RoleOf(ctx context.Context) Role {
	r, _ := ctx.Value(ctxKey{}).(Role)
	return r
}

// RequireAdmin returns nil for the admin, else errs.ErrUnauthorized (401: a valid session is missing).
func RequireAdmin(ctx context.Context) error {
	if RoleOf(ctx) == Admin {
		return nil
	}
	return fmt.Errorf("admin required: %w", errs.ErrUnauthorized)
}
