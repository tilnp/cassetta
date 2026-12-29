package auth_test

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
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

// writerWaits are the ways a request's wait for the writer ends (ADR-0015), and how long after that it does.
var writerWaits = []struct {
	name string
	end  func(hangUp, stop context.CancelFunc)
	want error
	took time.Duration
}{
	{"the limit", func(_, _ context.CancelFunc) {}, errs.ErrUnavailable, boundwait.WriterLimit},
	{"a shutdown", func(_, stop context.CancelFunc) { stop() }, errs.ErrUnavailable, 0},
	{"the client hangs up", func(hangUp, _ context.CancelFunc) { hangUp() }, context.Canceled, 0},
}

// endedWait runs request on a service whose writer is held, ends its wait as c says and returns its error. The writer is
// free again afterwards. It needs a synctest bubble, which the fixture is made in: there the request is known to wait, and
// the limit passes on the bubble's clock.
func (f *fixture) endedWait(t *testing.T, i int, request func(ctx context.Context, svc *auth.Service) error) error {
	t.Helper()
	c := writerWaits[i]
	stopping, stop := context.WithCancel(t.Context())
	defer stop()
	ctx, hangUp := context.WithCancel(t.Context())
	defer hangUp()
	f.svc = auth.NewService(f.store, auth.Options{
		Now: f.clock.Now, Stopping: stopping, Logger: slog.New(slog.NewJSONHandler(f.log, nil)),
	})
	release := f.holdWriter(t)
	errc := make(chan error, 1)
	go func() { errc <- request(ctx, f.svc) }()
	synctest.Wait()
	select {
	case err := <-errc:
		t.Fatalf("the request returned %v without waiting for the writer", err)
	default:
	}
	start := time.Now()
	c.end(hangUp, stop)
	err := <-errc
	if took := time.Since(start); took != c.took {
		t.Errorf("the wait ended after %v, want %v", took, c.took)
	}
	release()
	if !errors.Is(err, c.want) || errors.Is(err, context.Canceled) != errors.Is(c.want, context.Canceled) {
		t.Errorf("got %v, want %v", err, c.want)
	}
	return err
}

// A sign-out waits for the writer only up to a limit, and not once the server stops: a 503, and the session still counts.
func TestLogoutWaitingForTheWriter(t *testing.T) {
	for i, c := range writerWaits {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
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
		})
	}
}

// A sign-in's wait for the writer ends the same ways. The password is checked once, no session starts, and the log holds
// nothing submitted.
func TestALoginWaitingForTheWriter(t *testing.T) {
	for i, c := range writerWaits {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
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
				// On a service of its own: endedWait has stopped f.svc, which may refuse any later sign-in.
				svc := auth.NewService(f.store, auth.Options{Now: f.clock.Now})
				if _, err := svc.Login(t.Context(), client, thePassword, previous.Token); err != nil {
					t.Errorf("a sign-in with the writer free again failed: %v", err)
				}
			})
		})
	}
}

// A first password that waits as long as it may, to see whether the setup is open, for a slot and then for the writer, is still
// answered: the server's time to answer is longer. A sign-in waits for the last two only.
func TestTheLongestSignInFitsTheWriteTimeout(t *testing.T) {
	if sum := 2*auth.VerifyWait + boundwait.WriterLimit; sum+10*time.Second > api.WriteTimeout {
		t.Fatalf("a first password may wait %v of the server's %v to answer", sum, api.WriteTimeout)
	}
}

// exec runs a statement on the fixture's database, past the store.
func (f *fixture) exec(t *testing.T, query string) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(f.dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Write.ExecContext(t.Context(), query); err != nil {
		t.Fatal(err)
	}
}

// A sign-in replaces the session it came with in one transaction: when either write fails, the sign-in is refused, the
// previous session still counts and no new one does.
func TestAFailedLoginKeepsThePreviousSession(t *testing.T) {
	for name, trigger := range map[string]string{
		"the new session can't be stored":       "BEFORE INSERT ON sessions",
		"the previous session can't be deleted": "BEFORE DELETE ON sessions",
	} {
		t.Run(name, func(t *testing.T) {
			f, _ := loginFixture(t, hashOfThePassword(t))
			previous := f.start(t)
			f.exec(t, "CREATE TRIGGER refuse "+trigger+" BEGIN SELECT RAISE(ABORT, 'refused'); END")
			is, err := f.svc.Login(t.Context(), client, thePassword, previous.Token)
			if err == nil || errors.Is(err, errs.ErrUnauthorized) || is.Token != "" {
				t.Fatalf("Login = %v, token issued: %v; want the database's error and no token", err, is.Token != "")
			}
			if strings.Contains(f.log.String(), "admin signed in") {
				t.Errorf("the refused sign-in is logged as one: %s", f.log)
			}
			if !f.exists(t, previous.Token) {
				t.Error("the failed sign-in ended the previous session")
			}
			f.exec(t, "DROP TRIGGER refuse")
			if n, err := f.store.DeleteAllSessions(t.Context()); err != nil || n != 1 {
				t.Errorf("%d sessions are left (%v), want only the previous one", n, err)
			}
		})
	}
}

// Clearing away the expired sessions is housekeeping: when it fails, however badly, the sign-in succeeds, the session it
// came with has ended, and a warning says so.
func TestAFailedCleanupOfExpiredSessionsStillSignsIn(t *testing.T) {
	for _, failure := range []string{"ABORT", "ROLLBACK"} { // ROLLBACK ends the whole transaction, as a full disk may
		t.Run(failure, func(t *testing.T) {
			f, _ := loginFixture(t, hashOfThePassword(t))
			old := f.start(t)
			f.clock.Set(t0.Add(auth.IdleTimeout - time.Second))
			previous := f.start(t)
			f.clock.Set(t0.Add(auth.IdleTimeout))
			f.exec(t, "CREATE TRIGGER refuse BEFORE DELETE ON sessions WHEN OLD.last_seen_at = "+
				strconv.FormatInt(t0.Unix(), 10)+" BEGIN SELECT RAISE("+failure+", 'refused'); END")
			is, err := f.svc.Login(t.Context(), client, thePassword, previous.Token)
			if err != nil {
				t.Fatalf("Login = %v, want a session", err)
			}
			if !f.exists(t, is.Token) || f.exists(t, previous.Token) || !f.exists(t, old.Token) {
				t.Errorf("new %v, previous %v, expired %v; want the previous session replaced and the expired one left",
					f.exists(t, is.Token), f.exists(t, previous.Token), f.exists(t, old.Token))
			}
			for _, want := range []string{`"level":"WARN","msg":"expired sessions were not deleted"`, "admin signed in"} {
				if !strings.Contains(f.log.String(), want) {
					t.Errorf("the log lacks %q: %s", want, f.log)
				}
			}
			assertNoLoginInput(t, f.log.String())
			for _, token := range []string{is.Token, previous.Token, old.Token} {
				assertNoSecrets(t, f.log.String(), token)
			}

			f.exec(t, "DROP TRIGGER refuse")
			if _, err := f.svc.Login(t.Context(), client, thePassword, is.Token); err != nil || f.exists(t, old.Token) {
				t.Errorf("the next sign-in: %v, the expired session is left: %v", err, f.exists(t, old.Token))
			}
		})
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
