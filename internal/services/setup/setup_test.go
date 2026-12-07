package setup_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/setup"
)

var t0 = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newService(t *testing.T) (*setup.Service, *sqlite.Store, *syncBuffer) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	log := &syncBuffer{}
	svc := setup.NewService(store, func() time.Time { return t0 },
		slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	return svc, store, log
}

func asAdmin(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

func TestSetupCreatesTheCurrentAccount(t *testing.T) {
	svc, store, log := newService(t)
	if done, err := svc.Complete(t.Context()); err != nil || done {
		t.Fatalf("Complete on a fresh database = %v, %v", done, err)
	}
	a, err := svc.Run(asAdmin(t), "DJ \u017dan")
	if err != nil {
		t.Fatal(err)
	}
	cur, err := store.CurrentAccount(t.Context())
	if err != nil || cur.ID != a.ID || cur.LBUsername != "DJ \u017dan" || !cur.CreatedAt.Equal(t0) {
		t.Fatalf("current account = %+v, %v; Run returned %+v", cur, err, a)
	}
	if done, err := svc.Complete(t.Context()); err != nil || !done {
		t.Fatalf("Complete after setup = %v, %v", done, err)
	}
	if !strings.Contains(log.String(), "setup complete") || strings.Contains(log.String(), "DJ") {
		t.Fatalf("want a log line without the username: %s", log)
	}
}

// ADR-0015 amendment: no visitor claims a fresh installation; the service checks the role again.
func TestSetupIsAdminOnly(t *testing.T) {
	svc, store, _ := newService(t)
	if _, err := svc.Run(t.Context(), "rob"); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest's setup: %v, want ErrUnauthorized", err)
	}
	if _, err := store.CurrentAccount(t.Context()); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("a guest's setup created an account: %v", err)
	}
}

func TestSecondSetupConflicts(t *testing.T) {
	svc, store, _ := newService(t)
	if _, err := svc.Run(asAdmin(t), "first"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"second", "first"} {
		if _, err := svc.Run(asAdmin(t), name); !errors.Is(err, errs.ErrConflict) {
			t.Fatalf("setup again with %q: %v, want ErrConflict", name, err)
		}
	}
	if cur, _ := store.CurrentAccount(t.Context()); cur.LBUsername != "first" {
		t.Fatalf("current = %q, want first", cur.LBUsername)
	}
}

// Concurrent setups: exactly one wins, the others conflict (the partial unique index, not a check-then-act).
func TestConcurrentSetupsCreateOneAccount(t *testing.T) {
	svc, store, _ := newService(t)
	const n = 8
	var wg sync.WaitGroup
	errc := make(chan error, n)
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			_, err := svc.Run(asAdmin(t), fmt.Sprint("user", i))
			errc <- err
		})
	}
	close(start)
	wg.Wait()
	close(errc)
	won := 0
	for err := range errc {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, errs.ErrConflict):
			t.Fatalf("a losing setup: %v, want ErrConflict", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d setups succeeded, want 1", won)
	}
	if _, err := store.CurrentAccount(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestSetupValidatesTheUsername(t *testing.T) {
	svc, store, log := newService(t)
	for name, rule := range map[string]string{
		"": "minLength", strings.Repeat("x", 65): "maxLength", " rob": "pattern", "rob ": "pattern",
		"ro\u0007b": "pattern", "ro\u200bb": "pattern",
	} {
		_, err := svc.Run(asAdmin(t), name)
		var ve *errs.ValidationError
		if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0] != (errs.FieldError{Path: "/lbUsername", Rule: rule}) {
			t.Fatalf("Run(%q) = %v, want /lbUsername %s", name, err, rule)
		}
	}
	if _, err := store.CurrentAccount(t.Context()); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("an invalid setup created an account: %v", err)
	}
	if strings.Contains(log.String(), "rob") {
		t.Fatalf("the log holds the username: %s", log)
	}
}
