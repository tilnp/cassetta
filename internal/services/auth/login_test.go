package auth_test

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/auth"
)

const (
	thePassword = "correct horse battery staple"
	client      = "203.0.113.7"
)

var cheap = password.Params{MemoryKiB: password.MinMemoryKiB, Passes: 1, Lanes: 1, SaltLen: 16, KeyLen: 32}

// loginFixture is a fixture whose stored password is h and whose service counts verifications.
func loginFixture(t *testing.T, h password.Hash) (*fixture, *atomic.Int64) {
	t.Helper()
	f := newFixture(t)
	f.setPassword(t, h)
	var verified atomic.Int64
	auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
		return func(pw string) bool { verified.Add(1); return next(pw) }
	})
	return f, &verified
}

func hashOfThePassword(t *testing.T) password.Hash {
	t.Helper()
	h, err := password.NewWithParams(thePassword, cheap)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLoginStartsAnAdminSession(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	is, err := f.svc.Login(t.Context(), client, thePassword, "")
	if err != nil {
		t.Fatal(err)
	}
	if f.role(t, is.Token) != access.Admin || !is.ExpiresAt.Equal(t0.Add(auth.AbsoluteTimeout)) {
		t.Fatalf("Login = %+v: not an admin session expiring after %v", is, auth.AbsoluteTimeout)
	}
	if !strings.Contains(f.log.String(), "admin signed in") {
		t.Fatalf("no sign-in log line: %s", f.log)
	}
	assertNoSecrets(t, f.log.String(), is.Token)
	assertNoLoginInput(t, f.log.String())
}

// ADR-0025: every login failure is the same error, whatever went wrong.
func TestEveryLoginFailureIsTheSame(t *testing.T) {
	good := hashOfThePassword(t)
	cases := []struct {
		name string
		hash password.Hash
		pw   string
	}{
		{"wrong password", good, "correct horse battery stapler"},
		{"empty password", good, ""},
		{"over-long password", good, thePassword + strings.Repeat("x", 1024)},
		{"invalid UTF-8", good, thePassword + "\xff"},
	}
	first := failedLogin(t, "no password set", func(f *fixture) { f.store.passwordErr = errs.ErrNotFound })
	if damaged := failedLogin(t, "a damaged stored hash", func(f *fixture) {
		if err := f.store.SetSetting(t.Context(), persistence.SettingAdminPasswordHash, json.RawMessage(`"$argon2id$"`)); err != nil {
			t.Fatal(err)
		}
	}); damaged != first {
		t.Fatalf("error %q differs from %q", damaged, first)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, _ := loginFixture(t, tc.hash)
			is, err := f.svc.Login(t.Context(), client, tc.pw, "")
			if !errors.Is(err, errs.ErrUnauthorized) || is.Token != "" {
				t.Fatalf("Login = %+v, %v; want ErrUnauthorized and no token", is, err)
			}
			if err.Error() != first {
				t.Fatalf("error %q differs from %q", err, first)
			}
			assertNoLoginInput(t, f.log.String())
			if strings.Contains(f.log.String(), thePassword) || strings.Contains(f.log.String(), "stapler") {
				t.Fatalf("the log holds the password: %s", f.log)
			}
		})
	}
}

// failedLogin is the error of a sign-in with thePassword after breaking changed what is stored.
func failedLogin(t *testing.T, name string, breaking func(*fixture)) string {
	t.Helper()
	f, verified := loginFixture(t, hashOfThePassword(t))
	breaking(f)
	is, err := f.svc.Login(t.Context(), client, thePassword, "")
	if !errors.Is(err, errs.ErrUnauthorized) || is.Token != "" || verified.Load() != 0 {
		t.Fatalf("%s: Login = %+v, %v after %d verifications; want ErrUnauthorized, no token, none", name, is, err, verified.Load())
	}
	assertNoLoginInput(t, f.log.String())
	return err.Error()
}

// A damaged hash is the admin's to repair: the log says how, without the stored text. A database that can't be read is a server error,
// not a wrong password.
func TestLoginSaysWhatIsWrongWithTheStoredPassword(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	if err := f.store.SetSetting(t.Context(), persistence.SettingAdminPasswordHash, json.RawMessage(`"$argon2id$secret"`)); err != nil {
		t.Fatal(err)
	}
	_, _ = f.svc.Login(t.Context(), client, thePassword, "")
	if log := f.log.String(); !strings.Contains(log, "cassetta set-password") || strings.Contains(log, "secret") {
		t.Errorf("log %s: want how to repair it, and not what is stored", log)
	}
	f.store.passwordErr = errors.New("disk I/O error")
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); err == nil || errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("Login = %v while the database can't be read, want a server error", err)
	}
}

// Another process can store a password while the server runs (`cassetta set-password`): the new one counts at the next sign-in, the old one
// doesn't any more.
func TestANewPasswordCountsAtOnce(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	old, err := f.svc.Login(t.Context(), client, thePassword, "")
	if err != nil {
		t.Fatal(err)
	}
	h, err := password.NewWithParams("another password, longer", cheap)
	if err != nil {
		t.Fatal(err)
	}
	f.setPassword(t, h)
	if f.role(t, old.Token) != access.Guest {
		t.Error("a session of the old password still counts")
	}
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("the old password: %v, want ErrUnauthorized", err)
	}
	if is, err := f.svc.Login(t.Context(), client, "another password, longer", ""); err != nil || f.role(t, is.Token) != access.Admin {
		t.Errorf("the new password: %v", err)
	}
}

// A sign-in with the old password that is under way while a new one is stored gets no session, and its attempt counts as a wrong one.
func TestAPasswordReplacedDuringTheSignIn(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	replace := false
	auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
		return func(pw string) bool {
			ok := next(pw)
			if replace {
				f.setPassword(t, hashOfThePassword(t))
			}
			return ok
		}
	})
	for i := range 5 {
		replace = true
		if is, err := f.svc.Login(t.Context(), client, thePassword, ""); !errors.Is(err, errs.ErrUnauthorized) || is.Token != "" {
			t.Fatalf("sign-in %d = %+v, %v; want ErrUnauthorized", i+1, is, err)
		}
	}
	replace = false
	var limited *errs.RateLimitedError
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); !errors.As(err, &limited) {
		t.Fatalf("the 6th attempt: %v, want it limited", err)
	}
	f.clock.Set(t0.Add(time.Minute))
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); err != nil {
		t.Fatalf("a sign-in after it: %v", err)
	}
}

// While a client waits, its attempts are refused with Retry-After and no password is checked, the right one
// included.
func TestARateLimitedLoginChecksNoPassword(t *testing.T) {
	f, verified := loginFixture(t, hashOfThePassword(t))
	for range 5 {
		if _, err := f.svc.Login(t.Context(), client, "wrong", ""); !errors.Is(err, errs.ErrUnauthorized) {
			t.Fatalf("a wrong password: %v", err)
		}
	}
	before := verified.Load()
	_, err := f.svc.Login(t.Context(), client, thePassword, "")
	var rl *errs.RateLimitedError
	if !errors.As(err, &rl) || rl.RetryAfter != time.Second {
		t.Fatalf("the 6th attempt: %v, want RateLimitedError with RetryAfter 1s", err)
	}
	if verified.Load() != before {
		t.Fatal("a rate-limited login checked the password")
	}
	if _, err := f.svc.Login(t.Context(), "198.51.100.1", thePassword, ""); err != nil {
		t.Fatalf("another client is limited too: %v", err)
	}
	f.clock.Set(t0.Add(time.Second))
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); err != nil {
		t.Fatalf("after the wait: %v", err)
	}
	// The success cleared the client: five more attempts go through at once.
	for i := 1; i <= 5; i++ {
		if _, err := f.svc.Login(t.Context(), client, "wrong", ""); !errors.Is(err, errs.ErrUnauthorized) {
			t.Fatalf("attempt %d after a success: %v", i, err)
		}
	}
	if !strings.Contains(f.log.String(), "login rate limited") {
		t.Fatalf("no rate-limit log line: %s", f.log)
	}
	assertNoLoginInput(t, f.log.String())
}

// Login always issues a new token and ends the session it was sent with (no fixation).
func TestLoginEndsThePresentedSession(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	old, err := f.svc.Login(t.Context(), client, thePassword, "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.svc.Login(t.Context(), client, thePassword, "")
	if err != nil {
		t.Fatal(err)
	}
	renewed, err := f.svc.Login(t.Context(), client, thePassword, old.Token)
	if err != nil {
		t.Fatal(err)
	}
	if renewed.Token == old.Token || f.exists(t, old.Token) {
		t.Fatal("login kept the presented session")
	}
	if f.role(t, other.Token) != access.Admin || f.role(t, renewed.Token) != access.Admin {
		t.Fatal("login ended a session it wasn't sent with")
	}
	// A failed login leaves the presented session alone.
	if _, err := f.svc.Login(t.Context(), client, "wrong", renewed.Token); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatal(err)
	}
	if f.role(t, renewed.Token) != access.Admin {
		t.Fatal("a failed login ended the presented session")
	}
}

// Expired sessions are deleted at every login.
func TestLoginDeletesExpiredSessions(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	stale := f.start(t)
	f.clock.Set(t0.Add(auth.IdleTimeout))
	if _, err := f.svc.Login(t.Context(), client, thePassword, ""); err != nil {
		t.Fatal(err)
	}
	if f.exists(t, stale.Token) {
		t.Fatal("an idle session survived a login")
	}
}

// At most 2 verifications run at once (each takes 64 MiB); a login that can't get a slot in time is 503.
func TestAtMostTwoVerificationsAtOnce(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	var mu sync.Mutex
	inside, most := 0, 0
	release := make(chan struct{})
	entered := make(chan struct{}, 3)
	auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
		return func(pw string) bool {
			mu.Lock()
			inside++
			most = max(most, inside)
			over := inside > 2
			mu.Unlock()
			if !over { // a third one would block the test forever: let it through and fail below
				entered <- struct{}{}
				<-release
			}
			mu.Lock()
			inside--
			mu.Unlock()
			return next(pw)
		}
	})
	auth.SetVerifyWait(f.svc, 50*time.Millisecond)
	var wg sync.WaitGroup
	errc := make(chan error, 3)
	for _, c := range []string{"a", "b"} {
		wg.Go(func() { _, err := f.svc.Login(t.Context(), c, thePassword, ""); errc <- err })
	}
	<-entered
	<-entered
	_, err := f.svc.Login(t.Context(), "c", thePassword, "")
	if !errors.Is(err, errs.ErrUnavailable) {
		t.Fatalf("a third login while two verify: %v, want ErrUnavailable", err)
	}
	close(release)
	wg.Wait()
	close(errc)
	for err := range errc {
		if err != nil {
			t.Fatalf("a verifying login failed: %v", err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if most != 2 {
		t.Fatalf("%d verifications ran at once, want 2", most)
	}
}

// assertNoLoginInput fails when a log holds the client address (ADR-0015 amendment: no addresses in logs).
func assertNoLoginInput(t *testing.T, log string) {
	t.Helper()
	if strings.Contains(log, client) || strings.Contains(log, "198.51.100") {
		t.Fatalf("the log holds the client address: %s", log)
	}
}

// ADR-0015 (the owner's decision on M4 question 21): the password is compared in NFC, and its length is counted in
// characters of that form. A refused one fails like a wrong one, without a verification.
func TestLoginComparesAndCountsTheNormalizedPassword(t *testing.T) {
	composed := strings.Repeat("\u010d", password.MaxChars-4) + " pw!"
	h, err := password.NewWithParams(composed, cheap)
	if err != nil {
		t.Fatal(err)
	}
	// 2,040 code points typed: 1,024 characters once composed.
	decomposed := strings.Repeat("c\u030c", password.MaxChars-4) + " pw!"
	f, verified := loginFixture(t, h)
	if _, err := f.svc.Login(t.Context(), client, decomposed, ""); err != nil {
		t.Fatalf("the decomposed spelling of the password: %v", err)
	}
	if verified.Load() != 1 {
		t.Fatalf("%d verifications, want 1", verified.Load())
	}
	for name, pw := range map[string]string{
		"1025 characters once composed":   strings.Repeat("c\u030c", password.MaxChars+1),
		"2000 characters once normalized": strings.Repeat("\u0958", 1000), // excluded from composition
		"an unassigned character":         composed[:20] + "\u0378",
		"31 combining marks in a row":     composed[:20] + "a" + strings.Repeat("\u0301", 31),
		"over MaxBytes":                   overMaxBytes(t),
	} {
		t.Run(name, func(t *testing.T) {
			f, verified := loginFixture(t, h)
			if _, err := f.svc.Login(t.Context(), client, pw, ""); !errors.Is(err, errs.ErrUnauthorized) {
				t.Fatalf("Login = %v, want ErrUnauthorized", err)
			}
			if verified.Load() != 0 {
				t.Fatalf("%d verifications, want none", verified.Load())
			}
		})
	}
}

// A login whose request ends while it waits for a verification slot returns that cancellation, not the 503 of a
// full queue, and logs no busy slot: the API logs it as the client's hang-up (ADR-0025, the owner's decision on M4
// question 22).
func TestACanceledLoginWaitingForASlotReturnsTheCancellation(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	release := make(chan struct{})
	entered := make(chan struct{}, 2)
	auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
		return func(pw string) bool { entered <- struct{}{}; <-release; return next(pw) }
	})
	var wg sync.WaitGroup
	for _, c := range []string{"a", "b"} {
		wg.Go(func() { _, _ = f.svc.Login(t.Context(), c, thePassword, "") })
	}
	<-entered
	<-entered
	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() { _, err := f.svc.Login(ctx, "c", thePassword, ""); errc <- err }()
	cancel() // before or while it waits: either way it meets the cancellation with every slot taken
	err := <-errc
	close(release)
	wg.Wait()
	if !errors.Is(err, context.Canceled) || errors.Is(err, errs.ErrUnavailable) {
		t.Fatalf("Login = %v, want the cancellation", err)
	}
	if strings.Contains(f.log.String(), "slot") {
		t.Fatalf("a busy slot was logged: %s", f.log)
	}
}

// overMaxBytes is a password just over password.MaxBytes: Hangul syllables typed as jamo, 9 bytes each.
func overMaxBytes(t *testing.T) string {
	t.Helper()
	pw := strings.Repeat("\u1100\u1161\u11a8", password.MaxBytes/9+1)
	if len(pw) <= password.MaxBytes {
		t.Fatalf("%d bytes: not over MaxBytes", len(pw))
	}
	return pw
}

// A login still waiting for a verification slot when the server is told to stop gets the 503 of a full queue at once: its
// wait can be longer than the whole shutdown. The verifications that run finish (ADR-0015).
func TestALoginWaitingForASlotAtAShutdownIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, _ := loginFixture(t, hashOfThePassword(t))
		stopping, stop := context.WithCancel(t.Context())
		defer stop()
		f.svc = auth.NewService(f.store, auth.Options{
			Now: f.clock.Now, Stopping: stopping, Logger: slog.New(slog.NewJSONHandler(f.log, nil)),
		})
		release := make(chan struct{})
		entered := make(chan struct{}, 2)
		auth.WrapVerify(f.svc, func(next func(string) bool) func(string) bool {
			return func(pw string) bool { entered <- struct{}{}; <-release; return next(pw) }
		})
		var wg sync.WaitGroup
		verifying := make(chan error, 2)
		for _, c := range []string{"a", "b"} {
			wg.Go(func() { _, err := f.svc.Login(t.Context(), c, thePassword, ""); verifying <- err })
		}
		<-entered
		<-entered
		errc := make(chan error, 1)
		go func() { _, err := f.svc.Login(t.Context(), "c", thePassword, ""); errc <- err }()
		synctest.Wait()
		select {
		case err := <-errc:
			t.Fatalf("Login = %v without waiting for a slot", err)
		default:
		}
		start := time.Now()
		stop()
		if err := <-errc; !errors.Is(err, errs.ErrUnavailable) {
			t.Errorf("Login = %v, want ErrUnavailable", err)
		}
		if took := time.Since(start); took != 0 { // on the bubble's clock
			t.Errorf("the login still waited for a slot %v after the stop", took)
		}
		close(release)
		wg.Wait()
		for range 2 {
			if err := <-verifying; err != nil {
				t.Errorf("a verifying login failed: %v", err)
			}
		}
		assertNoLoginInput(t, f.log.String())
	})
}
