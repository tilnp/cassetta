package auth_test

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/auth"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

// holdWriter takes the database's one writer, as a long import batch or a timezone rebuild does, until release is called
// or the test ends.
func (f *fixture) holdWriter(t *testing.T) (release func()) {
	t.Helper()
	held, free, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	ctx := context.WithoutCancel(t.Context()) // the cleanup runs after the test's context has ended
	go func() {
		defer close(done)
		if err := f.store.Write(ctx, func(persistence.Tx) error { close(held); <-free; return nil }); err != nil {
			t.Errorf("the transaction that holds the writer: %v", err)
		}
	}()
	<-held
	released := false
	release = func() {
		if !released {
			released = true
			close(free)
			<-done
		}
	}
	t.Cleanup(release)
	return release
}

// A sign-out whose cookie names no session has nothing to write: it never waits for the writer, so no guest can queue
// for it with a made-up cookie.
func TestLogoutOfAnUnknownTokenDoesntWaitForTheWriter(t *testing.T) {
	f := newFixture(t)
	release := f.holdWriter(t)
	errc := make(chan error, 1)
	go func() {
		errc <- f.svc.Logout(t.Context(), base64.RawURLEncoding.EncodeToString(make([]byte, 32)))
	}()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("Logout = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		release()
		t.Fatalf("a sign-out without a session waited for the writer, then returned %v", <-errc)
	}
}

// writerWaits are the ways a request's wait for the writer ends (ADR-0015).
var writerWaits = []struct {
	name  string
	limit time.Duration
	end   func(hangUp, stop context.CancelFunc)
	want  error
}{
	{"the limit", 200 * time.Millisecond, func(_, _ context.CancelFunc) {}, errs.ErrUnavailable},
	{"a shutdown", time.Hour, func(_, stop context.CancelFunc) { stop() }, errs.ErrUnavailable},
	{"the client hangs up", time.Hour, func(hangUp, _ context.CancelFunc) { hangUp() }, context.Canceled},
}

// endedWait runs request on a service whose writer is held, ends its wait as c says and returns its error. The writer is
// free again afterwards.
func (f *fixture) endedWait(t *testing.T, i int, request func(ctx context.Context, svc *auth.Service) error) error {
	t.Helper()
	c := writerWaits[i]
	stopping, stop := context.WithCancel(t.Context())
	defer stop()
	ctx, hangUp := context.WithCancel(t.Context())
	defer hangUp()
	f.svc = auth.NewService(f.store, auth.Options{
		Hash: hashOfThePassword(t), Now: f.clock.Now, Stopping: stopping, Logger: slog.New(slog.NewJSONHandler(f.log, nil)),
	})
	auth.SetWriterWait(f.svc, c.limit)
	release := f.holdWriter(t)
	errc := make(chan error, 1)
	go func() { errc <- request(ctx, f.svc) }()
	time.Sleep(100 * time.Millisecond) // it waits
	c.end(hangUp, stop)
	select {
	case err := <-errc:
		release()
		if !errors.Is(err, c.want) || errors.Is(err, context.Canceled) != errors.Is(c.want, context.Canceled) {
			t.Errorf("got %v, want %v", err, c.want)
		}
		return err
	case <-time.After(3 * time.Second):
		release()
		t.Errorf("the request waited on, then returned %v", <-errc)
		return nil
	}
}

// A sign-out waits for the writer only up to a limit, and not once the server stops: a 503, and the session still counts.
func TestLogoutWaitingForTheWriter(t *testing.T) {
	for i, c := range writerWaits {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			is := f.start(t)
			_ = f.endedWait(t, i, func(ctx context.Context, svc *auth.Service) error { return svc.Logout(ctx, is.Token) })
			if !f.exists(t, is.Token) || strings.Contains(f.log.String(), "signed out") {
				t.Errorf("the failed sign-out ended the session or logged that it did: %s", f.log)
			}
			if err := auth.NewService(f.store, auth.Options{Now: f.clock.Now}).Logout(t.Context(), is.Token); err != nil || f.exists(t, is.Token) {
				t.Errorf("a second sign-out, with the writer free, failed: %v", err)
			}
		})
	}
}

// A sign-in's session writes share one such wait. The password is checked once, no session starts, and the log holds
// nothing submitted.
func TestALoginWaitingForTheWriter(t *testing.T) {
	for i, c := range writerWaits {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			previous := f.start(t)
			var checks atomic.Int64
			var is auth.Issued
			_ = f.endedWait(t, i, func(ctx context.Context, svc *auth.Service) error {
				auth.WrapVerify(svc, func(next func(string) bool) func(string) bool {
					return func(pw string) bool { checks.Add(1); return next(pw) }
				})
				var err error
				is, err = svc.Login(ctx, client, thePassword, previous.Token)
				return err
			})
			if checks.Load() != 1 || is.Token != "" || strings.Contains(f.log.String(), "admin signed in") {
				t.Errorf("%d checks, token issued: %v, log: %s", checks.Load(), is.Token != "", f.log)
			}
			if !f.exists(t, previous.Token) {
				t.Error("the previous session ended though the sign-in failed")
			}
			assertNoLoginInput(t, f.log.String())
			assertNoSecrets(t, f.log.String(), previous.Token)
			if strings.Contains(f.log.String(), thePassword) {
				t.Errorf("the log holds the password: %s", f.log)
			}
			if _, err := f.svc.Login(t.Context(), client, thePassword, previous.Token); err != nil {
				t.Errorf("a sign-in with the writer free again failed: %v", err)
			}
		})
	}
}

// A sign-in that waits as long as it may for a slot and then for the writer is still answered: the server's time to answer
// is longer.
func TestTheLongestSignInFitsTheWriteTimeout(t *testing.T) {
	if sum := auth.VerifyWait + boundwait.WriterLimit; sum+10*time.Second > api.WriteTimeout {
		t.Fatalf("a sign-in may wait %v of the server's %v to answer", sum, api.WriteTimeout)
	}
}

// A sign-in's session writes are one transaction: when it fails, the session it came with still counts (and it waits for
// the writer once, not once per statement).
func TestAFailedLoginKeepsThePreviousSession(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	previous := f.start(t)
	db, err := sqlite.Open(t.Context(), filepath.Join(f.dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Write.ExecContext(t.Context(),
		"CREATE TRIGGER refuse BEFORE INSERT ON sessions BEGIN SELECT RAISE(ABORT, 'refused'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Login(t.Context(), client, thePassword, previous.Token); err == nil {
		t.Fatal("a sign-in whose session can't be stored succeeded")
	}
	if !f.exists(t, previous.Token) {
		t.Fatal("the failed sign-in ended the previous session")
	}
}

// The cookie of an expired session ends nothing that still counts: its sign-out doesn't wait for the writer.
func TestLogoutOfAnExpiredSessionDoesntWaitForTheWriter(t *testing.T) {
	for name, age := range map[string]time.Duration{"idle": auth.IdleTimeout, "absolute": auth.AbsoluteTimeout} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			is := f.start(t)
			f.clock.Set(t0.Add(age))
			auth.SetWriterWait(f.svc, 500*time.Millisecond)
			f.holdWriter(t)
			if err := f.svc.Logout(t.Context(), is.Token); err != nil {
				t.Fatalf("Logout = %v, want nil", err)
			}
			if strings.Contains(f.log.String(), "signed out") {
				t.Fatalf("it is logged as a sign-out: %s", f.log)
			}
		})
	}
}
