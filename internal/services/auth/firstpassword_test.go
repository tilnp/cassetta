package auth_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/domain/setupcode"
	"github.com/tilnp/cassetta/internal/services/auth"
)

// setupFixture is a new installation whose setup is open with code. Its hashes are cheap ones, which it counts.
func setupFixture(t *testing.T, stopping context.Context) (f *fixture, code setupcode.Code, hashed *atomic.Int64) { //nolint:revive // as in endedWait, stopping is what the service gets
	t.Helper()
	f, code, hashed = newEmptyFixture(t), setupcode.New(), new(atomic.Int64)
	f.svc = auth.NewService(f.store, auth.Options{
		SetupCode: code, Now: f.clock.Now, Stopping: stopping,
		Logger: slog.New(slog.NewJSONHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	auth.SetHash(f.svc, func(pw string) (password.Hash, error) {
		hashed.Add(1)
		return password.NewWithParams(pw, cheap)
	})
	return f, code, hashed
}

// assertOpen checks that nothing is stored: the setup is as open as before.
func (f *fixture) assertOpen(t *testing.T) {
	t.Helper()
	needed, err := f.svc.PasswordNeeded(t.Context())
	if err != nil || !needed {
		t.Errorf("PasswordNeeded = %t, %v; want the setup open still", needed, err)
	}
	if _, err := f.store.Password(t.Context()); !errors.Is(err, errs.ErrNotFound) || f.storedFingerprint(t) != "" {
		t.Errorf("a password was stored: %v", err)
	}
	if n, err := f.store.DeleteAllSessions(t.Context()); err != nil || n != 0 {
		t.Errorf("%d sessions were stored, %v", n, err)
	}
}

func (f *fixture) assertNotLogged(t *testing.T, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(f.log.String(), s) {
			t.Errorf("the log holds %q: %s", s, f.log)
		}
	}
	assertNoLoginInput(t, f.log.String())
}

func TestTheFirstPasswordSignsIn(t *testing.T) {
	f, code, _ := setupFixture(t, nil)
	is, err := f.svc.SetFirstPassword(t.Context(), client, strings.ReplaceAll(code.Reveal(), "-", " "), thePassword)
	if err != nil {
		t.Fatal(err)
	}
	if f.role(t, is.Token) != access.Admin || !is.ExpiresAt.Equal(t0.Add(auth.AbsoluteTimeout)) {
		t.Errorf("SetFirstPassword = %+v: not an admin session", is)
	}
	if needed, err := f.svc.PasswordNeeded(t.Context()); err != nil || needed {
		t.Errorf("PasswordNeeded = %t, %v once it is set", needed, err)
	}
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); err != nil {
		t.Errorf("a sign-in with it: %v", err)
	}
	if err := f.svc.EnsureCredential(t.Context()); err != nil || f.role(t, is.Token) != access.Admin {
		t.Errorf("the next start ended the session: %v", err)
	}
	// Once a password exists the code is worth nothing, right or wrong.
	for _, c := range []string{code.Reveal(), "wrong", ""} {
		if _, err := f.svc.SetFirstPassword(t.Context(), client, c, "another password, longer"); !errors.Is(err, errs.ErrConflict) {
			t.Errorf("a second password: %v, want ErrConflict", err)
		}
	}
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); err != nil {
		t.Errorf("the refused password replaced the first one: %v", err)
	}
	f.assertNotLogged(t, code.Reveal(), strings.ReplaceAll(code.Reveal(), "-", ""), thePassword, "another password", is.Token, "$argon2id")
}

// No code, no password: no wrong code sets one, costs a hash, or says anything but that it is wrong.
func TestAWrongCodeSetsNothing(t *testing.T) {
	f, code, hashed := setupFixture(t, nil)
	right := code.Reveal()
	for i, c := range []string{"", " ", "-", right[:len(right)-1], right + "0", setupcode.New().Reveal(), strings.Repeat("0", 1<<20), "\xff"} {
		_, err := f.svc.SetFirstPassword(t.Context(), fmt.Sprint("client ", i), c, thePassword)
		if !errors.Is(err, errs.ErrUnauthorized) || err.Error() != "auth: wrong setup code: "+errs.ErrUnauthorized.Error() {
			t.Errorf("code %d: %v, want the one error of a wrong code", i, err)
		}
	}
	if hashed.Load() != 0 {
		t.Errorf("%d passwords were hashed for wrong codes", hashed.Load())
	}
	f.assertOpen(t)

	// Without a code, as on an installation that had a password when it started, not even the empty one matches.
	f.svc = auth.NewService(f.store, auth.Options{Now: f.clock.Now})
	if _, err := f.svc.SetFirstPassword(t.Context(), client, "", thePassword); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("no setup code: %v, want ErrUnauthorized", err)
	}
	f.assertOpen(t)
}

// Wrong codes are limited like wrong passwords, each on its own count. The right code is accepted even during a wait: whoever has it must
// not be kept out by a guesser behind the same address.
func TestWrongCodesAreLimited(t *testing.T) {
	f, code, _ := setupFixture(t, nil)
	for i := range 5 {
		if _, err := f.svc.SetFirstPassword(t.Context(), client, "wrong", thePassword); !errors.Is(err, errs.ErrUnauthorized) {
			t.Fatalf("attempt %d: %v, want ErrUnauthorized", i+1, err)
		}
	}
	var limited *errs.RateLimitedError
	if _, err := f.svc.SetFirstPassword(t.Context(), client, "wrong", thePassword); !errors.As(err, &limited) || limited.RetryAfter != time.Second {
		t.Fatalf("the 6th attempt: %v, want RateLimitedError with RetryAfter 1s", err)
	}
	if _, err := f.svc.SetFirstPassword(t.Context(), "198.51.100.1", "wrong", thePassword); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("another client is limited too: %v", err)
	}
	if _, err := f.svc.Login(t.Context(), client, "wrong", ""); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a sign-in is limited by wrong codes: %v", err)
	}
	if _, err := f.svc.SetFirstPassword(t.Context(), client, code.Reveal(), thePassword); err != nil {
		t.Errorf("the right code during the wait: %v", err)
	}
	f.assertNotLogged(t, code.Reveal())
}

// The password's rules apply after the code, and a refused one uses nothing up.
func TestTheFirstPasswordMustKeepTheRules(t *testing.T) {
	f, code, hashed := setupFixture(t, nil)
	for pw, rule := range map[string]string{
		"":                              "minLength",
		"14 characters.":                "minLength",
		strings.Repeat("x", 1025):       "maxLength",
		overMaxBytes(t):                 "maxLength",
		"an unassigned one \u0378 here": "pattern",
		"invalid UTF-8 \xff, longer":    "pattern",
	} {
		if _, err := f.svc.SetFirstPassword(t.Context(), client, "wrong"+pw[:min(1, len(pw))], pw); errors.As(err, new(*errs.ValidationError)) {
			t.Errorf("%.20q: the rule is told without the code: %v", pw, err)
		}
		_, err := f.svc.SetFirstPassword(t.Context(), client, code.Reveal(), pw)
		var ve *errs.ValidationError
		if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0] != (errs.FieldError{Path: "/password", Rule: rule}) {
			t.Errorf("%.20q: %v, want /password %s", pw, err, rule)
		}
	}
	if hashed.Load() != 0 {
		t.Errorf("%d refused passwords were hashed", hashed.Load())
	}
	f.assertOpen(t)
	if _, err := f.svc.SetFirstPassword(t.Context(), client, code.Reveal(), "15 characters.."); err != nil {
		t.Errorf("a good one after them: %v", err)
	}
}

// Two people, or two tabs, with the code at the same moment: one of them sets the password (run with -race). Those who waited for a slot
// meanwhile cost no hash.
func TestConcurrentFirstPasswordsWithTheCode(t *testing.T) {
	f, code, hashed := setupFixture(t, nil)
	const n = 20
	results := make([]error, n)
	issued := make([]auth.Issued, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			issued[i], results[i] = f.svc.SetFirstPassword(t.Context(), fmt.Sprint("client ", i), code.Reveal(), fmt.Sprintf("the password of %05d", i))
		})
	}
	close(start)
	wg.Wait()
	winner := -1
	for i, err := range results {
		switch {
		case err == nil && winner >= 0:
			t.Fatal("two of them set a password")
		case err == nil:
			winner = i
		case !errors.Is(err, errs.ErrConflict) || issued[i].Token != "":
			t.Errorf("client %d: %+v, %v; want ErrConflict", i, issued[i], err)
		}
	}
	if winner < 0 {
		t.Fatal("nobody set the password")
	}
	if _, err := f.svc.Login(t.Context(), client, fmt.Sprintf("the password of %05d", winner), ""); err != nil || f.role(t, issued[winner].Token) != access.Admin {
		t.Errorf("the stored password isn't the winner's: %v", err)
	}
	if hashed.Load() > 4 { // two slots, each of which may be in use while the first password is stored
		t.Errorf("%d passwords were hashed", hashed.Load())
	}
}

// `cassetta set-password` beside the running server ends the setup, also for a request that has got as far as the hash.
func TestSetPasswordClosesTheSetup(t *testing.T) {
	f, code, _ := setupFixture(t, nil)
	h := hashOfThePassword(t)
	auth.SetHash(f.svc, func(pw string) (password.Hash, error) {
		f.setPassword(t, h)
		return password.NewWithParams(pw, cheap)
	})
	if _, err := f.svc.SetFirstPassword(t.Context(), client, code.Reveal(), "another password, longer"); !errors.Is(err, errs.ErrConflict) {
		t.Fatalf("SetFirstPassword = %v, want ErrConflict", err)
	}
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); err != nil {
		t.Errorf("the password of set-password: %v", err)
	}
}

// While the database's writer is held, the wait ends as a sign-in's does, nothing is stored, and the code still counts.
func TestAFirstPasswordThatWaitsForTheWriter(t *testing.T) {
	for _, c := range writerWaits {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stopping, stop := context.WithCancel(t.Context())
				defer stop()
				ctx, hangUp := context.WithCancel(t.Context())
				defer hangUp()
				f, code, _ := setupFixture(t, stopping)
				release := f.holdWriter(t)
				errc := make(chan error, 1)
				go func() { _, err := f.svc.SetFirstPassword(ctx, client, code.Reveal(), thePassword); errc <- err }()
				synctest.Wait()
				select {
				case err := <-errc:
					t.Fatalf("it returned %v without waiting for the writer", err)
				default:
				}
				start := time.Now()
				c.end(hangUp, stop)
				err := <-errc
				if took := time.Since(start); took != c.took {
					t.Errorf("the wait ended after %v, want %v", took, c.took)
				}
				release()
				if !errors.Is(err, c.want) {
					t.Errorf("got %v, want %v", err, c.want)
				}
				f.assertOpen(t)
				f.assertNotLogged(t, code.Reveal(), thePassword)
				f.svc = auth.NewService(f.store, auth.Options{SetupCode: code, Now: f.clock.Now}) // the stopped one may refuse
				auth.SetHash(f.svc, func(pw string) (password.Hash, error) { return password.NewWithParams(pw, cheap) })
				if _, err := f.svc.SetFirstPassword(t.Context(), client, code.Reveal(), thePassword); err != nil {
					t.Errorf("the code with the writer free again: %v", err)
				}
			})
		})
	}
}

// A database that can't be read opens nothing.
func TestAFirstPasswordWithoutAnAnswerFromTheDatabase(t *testing.T) {
	f, code, _ := setupFixture(t, nil)
	f.store.neededErr = errors.New("disk I/O error")
	if _, err := f.svc.PasswordNeeded(t.Context()); err == nil {
		t.Error("PasswordNeeded = nil error")
	}
	_, err := f.svc.SetFirstPassword(t.Context(), client, code.Reveal(), thePassword)
	if err == nil || errors.Is(err, errs.ErrConflict) || errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("SetFirstPassword = %v, want a server error", err)
	}
	f.store.neededErr = nil
	f.assertOpen(t)
}
