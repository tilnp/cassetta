package auth_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/auth"
)

const nextPassword = "another password, longer"

// changeFixture is an installation with thePassword on which the admin is signed in with token. New passwords get cheap hashes.
func changeFixture(t *testing.T, stopping context.Context) (f *fixture, token string) { //nolint:revive // as in setupFixture
	t.Helper()
	f = newFixture(t)
	f.svc = auth.NewService(f.store, auth.Options{
		Now: f.clock.Now, Stopping: stopping, Logger: slog.New(slog.NewJSONHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	cheapHashes(f.svc)
	return f, f.start(t).Token
}

func cheapHashes(s *auth.Service) {
	auth.SetHash(s, func(pw string) (password.Hash, error) { return password.NewWithParams(pw, cheap) })
}

func asAdmin(ctx context.Context) context.Context { return access.WithRole(ctx, access.Admin) }

func (f *fixture) change(t *testing.T, token, current, next string) (auth.Issued, error) {
	t.Helper()
	return f.svc.ChangePassword(asAdmin(t.Context()), client, token, current, next)
}

// assertUnchanged checks that thePassword is stored still, as the hash h, and that token's session goes on.
func (f *fixture) assertUnchanged(t *testing.T, h password.Hash, token string) {
	t.Helper()
	stored, err := f.store.Store.Password(t.Context())
	if err != nil || stored.Encode() != h.Encode() || f.storedFingerprint(t) != `"`+h.Fingerprint()+`"` {
		t.Errorf("another password is stored: %v", err)
	}
	if !f.exists(t, token) {
		t.Error("the session ended")
	}
}

func (f *fixture) stored(t *testing.T) password.Hash {
	t.Helper()
	h, err := f.store.Store.Password(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// refusedField is the one field and rule of a 400; "" for another error.
func refusedField(err error) string {
	var ve *errs.ValidationError
	if !errors.As(err, &ve) || len(ve.Fields) != 1 {
		return ""
	}
	return ve.Fields[0].Path + " " + ve.Fields[0].Rule
}

const wrongCurrent = "/currentPassword wrongPassword"

func TestChangingThePassword(t *testing.T) {
	f, token := changeFixture(t, nil)
	others := []string{f.start(t).Token, f.start(t).Token}
	is, err := f.change(t, token, thePassword, nextPassword)
	if err != nil {
		t.Fatal(err)
	}
	if f.role(t, is.Token) != access.Admin || is.Token == token || !is.ExpiresAt.Equal(t0.Add(auth.AbsoluteTimeout)) {
		t.Errorf("ChangePassword = %+v: not a new admin session", is)
	}
	for _, old := range append(others, token) {
		if f.role(t, old) != access.Guest {
			t.Error("an old session still counts")
		}
	}
	if n := f.sessions(t); n != 1 {
		t.Errorf("%d sessions are stored, want the new one", n)
	}
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a sign-in with the old password: %v, want ErrUnauthorized", err)
	}
	if _, err := f.svc.Login(t.Context(), client, nextPassword, ""); err != nil {
		t.Errorf("a sign-in with the new password: %v", err)
	}
	h := f.stored(t)
	if err := f.svc.EnsureCredential(t.Context()); err != nil || f.role(t, is.Token) != access.Admin {
		t.Errorf("the next start ended the session: %v", err)
	}
	if !strings.Contains(f.log.String(), "the admin changed the password") {
		t.Errorf("no log line: %s", f.log)
	}
	f.assertNotLogged(t, thePassword, nextPassword, token, is.Token, "$argon2id", h.Fingerprint())
}

// The service checks the role itself, and does nothing for a guest: no attempt is counted, so no guest can make the admin wait this way.
func TestOnlyTheAdminChangesThePassword(t *testing.T) {
	f, token := changeFixture(t, nil)
	h := f.stored(t)
	for range 10 {
		if _, err := f.svc.ChangePassword(t.Context(), client, token, "wrong", nextPassword); !errors.Is(err, errs.ErrUnauthorized) {
			t.Fatalf("a guest: %v, want ErrUnauthorized", err)
		}
	}
	for _, none := range []string{"", "not-a-token"} {
		if _, err := f.change(t, none, thePassword, nextPassword); !errors.Is(err, errs.ErrUnauthorized) {
			t.Errorf("the token %q: %v, want ErrUnauthorized", none, err)
		}
	}
	f.assertUnchanged(t, h, token)
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); err != nil {
		t.Errorf("a sign-in is limited by a guest's requests: %v", err)
	}
}

// Everything that fails a sign-in is the same wrong current password, and never errs.ErrUnauthorized: the session is good.
func TestAWrongCurrentPassword(t *testing.T) {
	f, token := changeFixture(t, nil)
	h := f.stored(t)
	for i, current := range []string{"", "wrong", thePassword + " ", nextPassword, "\xff", overMaxBytes(t), strings.Repeat("x", 1025)} {
		_, err := f.svc.ChangePassword(asAdmin(t.Context()), fmt.Sprint("client ", i), token, current, nextPassword)
		if refusedField(err) != wrongCurrent || errors.Is(err, errs.ErrUnauthorized) {
			t.Errorf("%.20q: %v, want %s", current, err, wrongCurrent)
		}
	}
	f.assertUnchanged(t, h, token)

	if err := f.store.SetSetting(t.Context(), persistence.SettingAdminPasswordHash, []byte(`"$argon2id$secret"`)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.change(t, token, thePassword, nextPassword); refusedField(err) != wrongCurrent {
		t.Errorf("a damaged hash: %v, want %s", err, wrongCurrent)
	}
	if log := f.log.String(); !strings.Contains(log, "cassetta set-password") || strings.Contains(log, "secret") {
		t.Errorf("log %s: want how to repair it, and not what is stored", log)
	}
	f.store.passwordErr = errors.New("disk I/O error")
	if _, err := f.svc.ChangePassword(asAdmin(t.Context()), "another client", token, thePassword, nextPassword); err == nil || refusedField(err) != "" {
		t.Errorf("a database that can't be read: %v, want a server error", err)
	}
}

// Wrong passwords here and at the sign-in count together: a stolen session guesses no faster than a visitor. During the wait no password is checked,
// the right one included, and a success clears the count.
func TestAPasswordChangeHasTheSignInsLimit(t *testing.T) {
	f, token := changeFixture(t, nil)
	h := f.stored(t)
	for i := range 5 {
		if i%2 == 0 {
			if _, err := f.change(t, token, "wrong", nextPassword); refusedField(err) != wrongCurrent {
				t.Fatalf("attempt %d: %v, want %s", i+1, err, wrongCurrent)
			}
		} else if _, err := f.svc.Login(t.Context(), client, "wrong", ""); !errors.Is(err, errs.ErrUnauthorized) {
			t.Fatalf("attempt %d, a sign-in: %v, want ErrUnauthorized", i+1, err)
		}
	}
	checked := false
	auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
		return func(pw string) bool { checked = true; return next(pw) }
	})
	var limited *errs.RateLimitedError
	if _, err := f.change(t, token, thePassword, nextPassword); !errors.As(err, &limited) || limited.RetryAfter != time.Second || checked {
		t.Fatalf("the 6th attempt: %v, checked: %t; want RateLimitedError with RetryAfter 1s, unchecked", err, checked)
	}
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); !errors.As(err, &limited) {
		t.Errorf("a sign-in during the wait: %v, want it limited", err)
	}
	f.assertUnchanged(t, h, token)
	if !strings.Contains(f.log.String(), "password change rate limited") {
		t.Errorf("no rate-limit log line: %s", f.log)
	}
	f.assertNotLogged(t, thePassword, nextPassword, token)
	f.clock.Set(t0.Add(time.Second))
	is, err := f.change(t, token, thePassword, nextPassword)
	if err != nil {
		t.Fatalf("after the wait: %v", err)
	}
	for i := range 5 {
		if _, err := f.change(t, is.Token, "wrong", thePassword); refusedField(err) != wrongCurrent {
			t.Fatalf("attempt %d after a success: %v", i+1, err)
		}
	}
}

// The rules are those of the first password. A refused new one is told before the current one is checked, and costs no attempt; the current password again
// is refused once it is known to be right, however it is spelled.
func TestTheNewPasswordMustKeepTheRules(t *testing.T) {
	f, token := changeFixture(t, nil)
	h := f.stored(t)
	verified := 0
	auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
		return func(pw string) bool { verified++; return next(pw) }
	})
	for pw, rule := range map[string]string{
		"":                              "minLength",
		"14 characters.":                "minLength",
		strings.Repeat("x", 1025):       "maxLength",
		overMaxBytes(t):                 "maxLength",
		"an unassigned one \u0378 here": "pattern",
		"invalid UTF-8 \xff, longer":    "pattern",
	} {
		for _, current := range []string{thePassword, "wrong"} {
			if _, err := f.change(t, token, current, pw); refusedField(err) != "/newPassword "+rule {
				t.Errorf("%.20q: %v, want /newPassword %s", pw, err, rule)
			}
		}
	}
	if verified != 0 {
		t.Errorf("%d passwords were checked for refused new ones", verified)
	}
	for range 10 { // more than the limiter's free attempts: the current password was right each time
		if _, err := f.change(t, token, thePassword, thePassword); refusedField(err) != "/newPassword samePassword" {
			t.Fatalf("the same password: %v, want /newPassword samePassword", err)
		}
	}
	if _, err := f.change(t, token, "wrong password, longer", "wrong password, longer"); refusedField(err) != wrongCurrent {
		t.Errorf("a wrong one twice: %v, want %s", err, wrongCurrent)
	}
	f.assertUnchanged(t, h, token)

	is, err := f.change(t, token, thePassword, "a \u010d composed, 15+")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.change(t, is.Token, "a \u010d composed, 15+", "a c\u030c composed, 15+"); refusedField(err) != "/newPassword samePassword" {
		t.Errorf("the same password, decomposed: %v, want /newPassword samePassword", err)
	}
}

// Two changes at once, from one browser and from two: one succeeds, the other's session has ended, and it gets none (run with -race).
func TestConcurrentChanges(t *testing.T) {
	for _, name := range []string{"one browser", "two browsers"} {
		t.Run(name, func(t *testing.T) {
			f, token := changeFixture(t, nil)
			tokens := []string{token, token}
			if name == "two browsers" {
				tokens[1] = f.start(t).Token
			}
			var both sync.WaitGroup // each has verified the old password before either stores a new one
			both.Add(2)
			auth.SetHash(f.svc, func(pw string) (password.Hash, error) {
				both.Done()
				both.Wait()
				return password.NewWithParams(pw, cheap)
			})
			var issued [2]auth.Issued
			var results [2]error
			var wg sync.WaitGroup
			for i := range 2 {
				wg.Go(func() {
					issued[i], results[i] = f.svc.ChangePassword(asAdmin(t.Context()), client, tokens[i], thePassword, fmt.Sprintf("the password of %05d", i))
				})
			}
			wg.Wait()
			winner := 0
			if results[0] != nil {
				winner = 1
			}
			if results[winner] != nil || !errors.Is(results[1-winner], errs.ErrUnauthorized) || issued[1-winner].Token != "" {
				t.Fatalf("the results: %v; want one success and one ErrUnauthorized", results)
			}
			if f.role(t, issued[winner].Token) != access.Admin || f.sessions(t) != 1 {
				t.Error("the winner's session isn't the only one")
			}
			if !f.stored(t).Verify(fmt.Sprintf("the password of %05d", winner)) {
				t.Error("the stored password isn't the winner's")
			}
		})
	}
}

// `cassetta set-password`, another process, stores its password while a change is under way: it stays, and the change gets nothing. One that comes after
// the change replaces it, as always.
func TestAChangeBesideSetPassword(t *testing.T) {
	f, token := changeFixture(t, nil)
	theirs := hashOfThePassword(t)
	auth.SetHash(f.svc, func(pw string) (password.Hash, error) {
		f.setPassword(t, theirs)
		return password.NewWithParams(pw, cheap)
	})
	if is, err := f.change(t, token, thePassword, nextPassword); !errors.Is(err, errs.ErrUnauthorized) || is.Token != "" {
		t.Fatalf("ChangePassword = %+v, %v; want ErrUnauthorized", is, err)
	}
	if f.stored(t).Encode() != theirs.Encode() || f.sessions(t) != 0 {
		t.Error("the password of set-password was replaced, or a session was started")
	}
	cheapHashes(f.svc)
	is, err := f.change(t, f.start(t).Token, thePassword, nextPassword)
	if err != nil {
		t.Fatal(err)
	}
	f.setPassword(t, theirs)
	if f.role(t, is.Token) != access.Guest || f.stored(t).Encode() != theirs.Encode() {
		t.Error("a set-password after the change didn't replace it")
	}
}

// A sign-in with the old password that is under way during the change gets no session.
func TestASignInBesideAChange(t *testing.T) {
	f, token := changeFixture(t, nil)
	var changed auth.Issued
	inside := false
	auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
		return func(pw string) bool {
			ok := next(pw)
			if !inside { // the sign-in's check, not the change's
				inside = true
				var err error
				if changed, err = f.change(t, token, thePassword, nextPassword); err != nil {
					t.Errorf("the change: %v", err)
				}
			}
			return ok
		}
	})
	if is, err := f.svc.Login(t.Context(), "198.51.100.1", thePassword, ""); !errors.Is(err, errs.ErrUnauthorized) || is.Token != "" {
		t.Fatalf("the sign-in = %+v, %v; want ErrUnauthorized", is, err)
	}
	if f.role(t, changed.Token) != access.Admin || f.sessions(t) != 1 {
		t.Error("the changed password's session isn't the only one")
	}
}

// A sign-out that is faster ends the change too.
func TestAChangeWhoseSessionEndsMeanwhile(t *testing.T) {
	f, token := changeFixture(t, nil)
	h := f.stored(t)
	auth.SetHash(f.svc, func(pw string) (password.Hash, error) {
		if err := f.svc.Logout(t.Context(), token); err != nil {
			t.Error(err)
		}
		return password.NewWithParams(pw, cheap)
	})
	if is, err := f.change(t, token, thePassword, nextPassword); !errors.Is(err, errs.ErrUnauthorized) || is.Token != "" {
		t.Fatalf("ChangePassword = %+v, %v; want ErrUnauthorized", is, err)
	}
	if f.stored(t).Encode() != h.Encode() || f.sessions(t) != 0 {
		t.Error("the password was changed, or a session was started")
	}
}

// While the database's writer is held, the wait ends as a sign-in's does, and nothing has changed.
func TestAChangeThatWaitsForTheWriter(t *testing.T) {
	for i, c := range writerWaits {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, token := changeFixture(t, nil)
				h := f.stored(t)
				_ = f.endedWait(t, i, func(ctx context.Context, svc *auth.Service) error {
					cheapHashes(svc)
					_, err := svc.ChangePassword(asAdmin(ctx), client, token, thePassword, nextPassword)
					return err
				})
				f.assertUnchanged(t, h, token)
				f.assertNotLogged(t, thePassword, nextPassword, token)
				f.svc = auth.NewService(f.store, auth.Options{Now: f.clock.Now}) // the stopped one may refuse
				cheapHashes(f.svc)
				if _, err := f.change(t, token, thePassword, nextPassword); err != nil {
					t.Errorf("with the writer free again: %v", err)
				}
			})
		})
	}
}

// With both verification slots taken a change waits as a sign-in does: up to the limit, and not once the server stops.
func TestAChangeThatWaitsForASlot(t *testing.T) {
	for _, c := range []struct {
		name string
		stop bool
		took time.Duration
	}{{"the limit", false, auth.VerifyWait}, {"a shutdown", true, 0}} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stopping, stop := context.WithCancel(t.Context())
				defer stop()
				f, token := changeFixture(t, stopping)
				h := f.stored(t)
				release, entered := make(chan struct{}), make(chan struct{}, 2)
				auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
					return func(pw string) bool { entered <- struct{}{}; <-release; return next(pw) }
				})
				var wg sync.WaitGroup
				for _, other := range []string{"a", "b"} {
					wg.Go(func() { _, _ = f.svc.Login(t.Context(), other, "wrong", "") })
				}
				<-entered
				<-entered
				errc := make(chan error, 1)
				go func() { _, err := f.change(t, token, thePassword, nextPassword); errc <- err }()
				synctest.Wait()
				start := time.Now()
				if c.stop {
					stop()
				}
				if err := <-errc; !errors.Is(err, errs.ErrUnavailable) || time.Since(start) != c.took {
					t.Errorf("got %v after %v, want ErrUnavailable after %v", err, time.Since(start), c.took)
				}
				close(release)
				wg.Wait()
				f.assertUnchanged(t, h, token)
			})
		})
	}
}
