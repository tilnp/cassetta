package access_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// A context without a role is a guest's: forgetting to set the role never grants anything.
func TestNoRoleIsAGuest(t *testing.T) {
	if r := access.RoleOf(context.Background()); r != access.Guest {
		t.Fatalf("RoleOf(empty) = %v, want guest", r)
	}
	if err := access.RequireAdmin(context.Background()); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("RequireAdmin(empty) = %v, want ErrUnauthorized", err)
	}
}

func TestRoles(t *testing.T) {
	admin := access.WithRole(context.Background(), access.Admin)
	if access.RoleOf(admin) != access.Admin || access.RequireAdmin(admin) != nil {
		t.Fatal("an admin context isn't the admin's")
	}
	guest := access.WithRole(admin, access.Guest) // a later, narrower role wins
	if access.RoleOf(guest) != access.Guest || !errors.Is(access.RequireAdmin(guest), errs.ErrUnauthorized) {
		t.Fatal("a guest context derived from an admin one is still the admin's")
	}
	if access.Admin.String() != "admin" || access.Guest.String() != "guest" {
		t.Fatalf("names %q, %q", access.Admin, access.Guest)
	}
}

// A role value outside the two (a zero-value mistake or a cast) is never the admin's.
func TestUnknownRoleIsNotAdmin(t *testing.T) {
	ctx := access.WithRole(context.Background(), access.Role(42))
	if err := access.RequireAdmin(ctx); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("RequireAdmin(role 42) = %v, want ErrUnauthorized", err)
	}
}
