package sqlite_test

import (
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.AccountStore = (*sqlite.Store)(nil)

func TestAccounts(t *testing.T) {
	s := migratedStore(t)
	if _, err := s.CurrentAccount(t.Context()); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("CurrentAccount before setup: %v, want ErrNotFound", err)
	}
	now := time.Unix(1_700_000_000, 0)
	a, err := s.CreateAccount(t.Context(), "alice", true, now)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == 0 || a.LBUsername != "alice" || !a.IsCurrent || !a.CreatedAt.Equal(now) {
		t.Fatalf("CreateAccount = %+v", a)
	}
	cur, err := s.CurrentAccount(t.Context())
	if err != nil || cur != a {
		t.Fatalf("CurrentAccount = %+v, %v; want %+v", cur, err, a)
	}
	if _, err := s.CreateAccount(t.Context(), "alice", false, now); !errors.Is(err, errs.ErrConflict) {
		t.Fatalf("duplicate username: %v, want ErrConflict", err)
	}
	if _, err := s.CreateAccount(t.Context(), "bob", true, now); !errors.Is(err, errs.ErrConflict) {
		t.Fatalf("a second current account: %v, want ErrConflict", err)
	}
	b, err := s.CreateAccount(t.Context(), "bob", false, now)
	if err != nil || b.IsCurrent || b.ID == a.ID {
		t.Fatalf("a dormant account: %+v, %v", b, err)
	}
}
