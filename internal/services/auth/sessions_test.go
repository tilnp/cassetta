package auth_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/auth"
)

// clock is a fake clock tests move by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *clock) Set(t time.Time) { c.mu.Lock(); defer c.mu.Unlock(); c.now = t }

// store wraps the real store: it counts lookups, can fail touches and lookups, and can make a delete wait for its
// context to end (a writer held by a long job).
type store struct {
	*sqlite.Store
	lookups      atomic.Int64
	touchErr     error
	passwordErr  error
	neededErr    error
	lookupErr    error
	deleteBlocks bool // also of the expired ones
}

func (s *store) DeleteExpiredSessions(ctx context.Context, now, idleCutoff time.Time) error {
	if s.deleteBlocks {
		_, err := s.DeleteSession(ctx, nil)
		return err
	}
	return s.Store.DeleteExpiredSessions(ctx, now, idleCutoff)
}

func (s *store) DeleteSession(ctx context.Context, h []byte) (bool, error) {
	if s.deleteBlocks {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(10 * time.Second):
			return false, errors.New("the delete waited 10 s: its context has no deadline")
		}
	}
	return s.Store.DeleteSession(ctx, h)
}

func (s *store) SessionByHash(ctx context.Context, h []byte) (persistence.Session, error) {
	s.lookups.Add(1)
	if s.lookupErr != nil {
		return persistence.Session{}, s.lookupErr
	}
	return s.Store.SessionByHash(ctx, h)
}

func (s *store) Password(ctx context.Context) (password.Hash, error) {
	if s.passwordErr != nil {
		return password.Hash{}, s.passwordErr
	}
	return s.Store.Password(ctx)
}

func (s *store) PasswordNeeded(ctx context.Context) (bool, error) {
	if s.neededErr != nil {
		return false, s.neededErr
	}
	return s.Store.PasswordNeeded(ctx)
}

func (s *store) TouchSession(ctx context.Context, h []byte, at time.Time) error {
	if s.touchErr != nil {
		return s.touchErr
	}
	return s.Store.TouchSession(ctx, h, at)
}

// syncBuffer collects log lines written from any goroutine.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

type fixture struct {
	svc   *auth.Service
	store *store
	db    *sqlite.DB
	clock *clock
	dir   string
	log   *syncBuffer
}

var t0 = time.Unix(1_800_000_000, 0)

// newFixture is an installation whose password is thePassword.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := newEmptyFixture(t)
	f.setPassword(t, hashOfThePassword(t))
	return f
}

// newEmptyFixture is a new installation.
func newEmptyFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		store: &store{Store: sqlite.NewStore(db, sqlite.EmbeddedMigrations())}, db: db,
		clock: &clock{now: t0}, dir: dir, log: &syncBuffer{},
	}
	f.svc = auth.NewService(f.store, auth.Options{
		Now:    f.clock.Now,
		Logger: slog.New(slog.NewJSONHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return f
}

// setPassword stores h as `cassetta set-password` does, which ends every session.
func (f *fixture) setPassword(t *testing.T, h password.Hash) {
	t.Helper()
	if _, err := f.store.SetPassword(t.Context(), h); err != nil {
		t.Fatal(err)
	}
}

// sessions counts the stored sessions.
func (f *fixture) sessions(t *testing.T) (n int) {
	t.Helper()
	if err := f.db.Read.QueryRowContext(t.Context(), "SELECT count(*) FROM sessions").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) start(t *testing.T) auth.Issued {
	t.Helper()
	is, err := auth.StartSession(t.Context(), f.svc)
	if err != nil {
		t.Fatal(err)
	}
	return is
}

func (f *fixture) role(t *testing.T, token string) access.Role {
	t.Helper()
	r, err := f.svc.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func hashOf(t *testing.T, token string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(raw)
	return h[:]
}

func (f *fixture) exists(t *testing.T, token string) bool {
	t.Helper()
	_, err := f.store.Store.SessionByHash(t.Context(), hashOf(t, token))
	if err != nil && !errors.Is(err, errs.ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

func TestANewSessionIsTheAdmins(t *testing.T) {
	f := newFixture(t)
	is := f.start(t)
	raw, err := base64.RawURLEncoding.Strict().DecodeString(is.Token)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token %q: %d bytes, err %v; want 32 bytes of unpadded base64url", is.Token, len(raw), err)
	}
	if !is.ExpiresAt.Equal(t0.Add(auth.AbsoluteTimeout)) {
		t.Fatalf("ExpiresAt = %v, want %v", is.ExpiresAt, t0.Add(auth.AbsoluteTimeout))
	}
	if f.role(t, is.Token) != access.Admin {
		t.Fatal("a new session isn't the admin's")
	}
	if other := f.start(t); other.Token == is.Token {
		t.Fatal("two sessions got the same token")
	}
}

// ADR-0015 amendment: 7 days without a request end a session, on both sides of the boundary.
func TestIdleExpiry(t *testing.T) {
	f := newFixture(t)
	before, at := f.start(t), f.start(t)
	f.clock.Set(t0.Add(auth.IdleTimeout - time.Second))
	if f.role(t, before.Token) != access.Admin {
		t.Fatal("a session idle for 7 days less a second has ended")
	}
	f.clock.Set(t0.Add(auth.IdleTimeout))
	if f.role(t, at.Token) != access.Guest {
		t.Fatal("a session idle for 7 days is still the admin's")
	}
	if f.exists(t, at.Token) {
		t.Fatal("the idle session's row wasn't deleted when presented")
	}
	// The first one was used a second before the boundary: it lives another 7 days from then.
	f.clock.Set(t0.Add(2*auth.IdleTimeout - 2*time.Second))
	if f.role(t, before.Token) != access.Admin {
		t.Fatal("a request didn't move the idle expiry")
	}
}

// 30 days after login a session ends however active it is.
func TestAbsoluteExpiry(t *testing.T) {
	f := newFixture(t)
	is := f.start(t)
	for d := 6 * 24 * time.Hour; d < auth.AbsoluteTimeout; d += 6 * 24 * time.Hour {
		f.clock.Set(t0.Add(d))
		if f.role(t, is.Token) != access.Admin {
			t.Fatalf("an active session ended after %v", d)
		}
	}
	f.clock.Set(t0.Add(auth.AbsoluteTimeout - time.Second))
	if f.role(t, is.Token) != access.Admin {
		t.Fatal("the session ended a second before its absolute expiry")
	}
	f.clock.Set(t0.Add(auth.AbsoluteTimeout))
	if f.role(t, is.Token) != access.Guest {
		t.Fatal("the session outlived its absolute expiry")
	}
	if f.exists(t, is.Token) {
		t.Fatal("the expired session's row wasn't deleted when presented")
	}
}

// last_seen_at is written at most once a minute: a burst of requests is one write, not one per request.
func TestTouchAtMostOnceAMinute(t *testing.T) {
	f := newFixture(t)
	is := f.start(t)
	lastSeen := func() time.Time {
		s, err := f.store.Store.SessionByHash(t.Context(), hashOf(t, is.Token))
		if err != nil {
			t.Fatal(err)
		}
		return s.LastSeenAt
	}
	f.clock.Set(t0.Add(auth.TouchInterval - time.Second))
	f.role(t, is.Token)
	if !lastSeen().Equal(t0) {
		t.Fatalf("touched after %v: last seen %v", auth.TouchInterval-time.Second, lastSeen())
	}
	f.clock.Set(t0.Add(auth.TouchInterval))
	f.role(t, is.Token)
	if !lastSeen().Equal(t0.Add(auth.TouchInterval)) {
		t.Fatalf("not touched after %v: last seen %v", auth.TouchInterval, lastSeen())
	}
}

// A failed touch is logged; the request still counts as the admin's.
func TestAFailedTouchDoesntFailTheLookup(t *testing.T) {
	f := newFixture(t)
	is := f.start(t)
	f.store.touchErr = errors.New("database is locked")
	f.clock.Set(t0.Add(time.Hour))
	if f.role(t, is.Token) != access.Admin {
		t.Fatal("a failed touch ended the session")
	}
	if !strings.Contains(f.log.String(), "database is locked") {
		t.Fatalf("the failed touch isn't logged: %s", f.log)
	}
	assertNoSecrets(t, f.log.String(), is.Token)
}

// A lookup that fails is an error, never the admin's role (fail closed).
func TestALookupFailureIsAnError(t *testing.T) {
	f := newFixture(t)
	is := f.start(t)
	f.store.lookupErr = errors.New("disk I/O error")
	r, err := f.svc.Authenticate(t.Context(), is.Token)
	if err == nil || r != access.Guest {
		t.Fatalf("Authenticate = %v, %v; want guest and an error", r, err)
	}
}

// A token that can't be one of ours is a guest's without a database query.
func TestAMalformedTokenIsAGuestWithoutAQuery(t *testing.T) {
	f := newFixture(t)
	valid := f.start(t).Token
	raw, _ := base64.RawURLEncoding.DecodeString(valid)
	for name, tok := range map[string]string{
		"empty":              "",
		"short":              "abc",
		"31 bytes":           base64.RawURLEncoding.EncodeToString(raw[:31]),
		"33 bytes":           base64.RawURLEncoding.EncodeToString(append(raw, 0)),
		"padded":             base64.URLEncoding.EncodeToString(raw),
		"standard alphabet":  strings.NewReplacer("-", "+", "_", "/").Replace(valid) + "+/",
		"not base64":         strings.Repeat("!", 43),
		"trailing newline":   valid + "\n",
		"embedded newline":   valid[:20] + "\n" + valid[20:],
		"non-canonical bits": valid[:42] + nonCanonical(valid[42]),
		"huge":               strings.Repeat("A", 1<<16),
	} {
		t.Run(name, func(t *testing.T) {
			before := f.store.lookups.Load()
			if r := f.role(t, tok); r != access.Guest {
				t.Fatalf("role %v, want guest", r)
			}
			if f.store.lookups.Load() != before {
				t.Fatal("a malformed token reached the database")
			}
		})
	}
}

// nonCanonical turns the last character of a 43-character token into one with the same 4 data bits but non-zero
// padding bits, which only a lenient decoder accepts.
func nonCanonical(c byte) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	return string(alphabet[strings.IndexByte(alphabet, c)|1])
}

func TestAnUnknownTokenIsAGuest(t *testing.T) {
	f := newFixture(t)
	if r := f.role(t, base64.RawURLEncoding.EncodeToString(make([]byte, 32))); r != access.Guest {
		t.Fatalf("role %v, want guest", r)
	}
}

func TestLogoutDeletesTheRow(t *testing.T) {
	f := newFixture(t)
	is, other := f.start(t), f.start(t)
	if err := f.svc.Logout(t.Context(), is.Token); err != nil {
		t.Fatal(err)
	}
	if f.exists(t, is.Token) || f.role(t, is.Token) != access.Guest {
		t.Fatal("the session survived its logout")
	}
	if f.role(t, other.Token) != access.Admin {
		t.Fatal("logout ended another session")
	}
	for _, tok := range []string{"", "garbage", is.Token} {
		if err := f.svc.Logout(t.Context(), tok); err != nil {
			t.Fatalf("Logout(%q) = %v, want nil", tok, err)
		}
	}
}

// ADR-0015: the database holds only the token's SHA-256, never the token or its bytes.
func TestTheDatabaseNeverHoldsTheToken(t *testing.T) {
	f := newFixture(t)
	is := f.start(t)
	f.clock.Set(t0.Add(time.Hour))
	f.role(t, is.Token) // a touch writes too
	raw, _ := base64.RawURLEncoding.DecodeString(is.Token)
	if !f.exists(t, is.Token) {
		t.Fatal("no row under the token's SHA-256")
	}
	files, _ := filepath.Glob(filepath.Join(f.dir, "cassetta.db*"))
	if len(files) == 0 {
		t.Fatal("no database files")
	}
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, raw) || bytes.Contains(b, []byte(is.Token)) {
			t.Fatalf("%s holds the token", filepath.Base(name))
		}
	}
	assertNoSecrets(t, f.log.String(), is.Token)
}

// assertNoSecrets fails when a log holds the token, its bytes in hex or base64, or its hash.
func assertNoSecrets(t *testing.T, log, token string) {
	t.Helper()
	raw, _ := base64.RawURLEncoding.DecodeString(token)
	h := sha256.Sum256(raw)
	for _, s := range []string{
		token, base64.StdEncoding.EncodeToString(raw), base64.StdEncoding.EncodeToString(h[:]),
		base64.RawURLEncoding.EncodeToString(h[:]), string(raw), string(h[:]),
	} {
		if strings.Contains(log, s) {
			t.Fatalf("the log holds the token or its hash: %s", log)
		}
	}
	for _, b := range [][]byte{raw, h[:]} {
		if strings.Contains(log, hexOf(b)) {
			t.Fatalf("the log holds the token or its hash in hex: %s", log)
		}
	}
}

func hexOf(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, 2*len(b))
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&15])
	}
	return string(out)
}

// "admin signed out" records an ended session: a token that names none (anyone can send one) logs nothing, and a
// login's rotation of the cookie's session is no sign-out.
func TestLogoutLogsOnlyAnEndedSession(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	unknown := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	if err := f.svc.Logout(t.Context(), unknown); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.log.String(), "signed out") {
		t.Fatalf("a token that names no session logged a sign-out: %s", f.log)
	}
	is, err := f.svc.Login(t.Context(), client, thePassword, unknown)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Login(t.Context(), client, thePassword, is.Token); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.log.String(), "signed out") {
		t.Fatalf("a login logged a sign-out: %s", f.log)
	}
	if err := f.svc.Logout(t.Context(), f.start(t).Token); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(f.log.String(), "admin signed out"); n != 1 {
		t.Fatalf("%d sign-out lines for one ended session, want 1: %s", n, f.log)
	}
}

// The same for a sign-in's cleanup of the expired sessions: a long job that takes the writer right after the new session
// was stored costs it no more than that, and it still succeeds.
func TestLoginBoundsTheCleanup(t *testing.T) {
	f, _ := loginFixture(t, hashOfThePassword(t))
	f.store.deleteBlocks = true
	start := time.Now()
	is, err := f.svc.Login(t.Context(), client, thePassword, "")
	if err != nil || !f.exists(t, is.Token) {
		t.Fatalf("Login = %v, want a session", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("Login waited %v for the cleanup", d)
	}
	if !strings.Contains(f.log.String(), "expired sessions were not deleted") {
		t.Fatalf("the failed cleanup isn't logged: %s", f.log)
	}
}

// A presented expired session is deleted on the single writer; while a long job holds it, the request waits at
// most as long as for a touch, and is still a guest's.
func TestAuthenticateBoundsTheExpiredDelete(t *testing.T) {
	f := newFixture(t)
	is := f.start(t)
	f.clock.Set(t0.Add(auth.AbsoluteTimeout))
	f.store.deleteBlocks = true
	start := time.Now()
	r, err := f.svc.Authenticate(t.Context(), is.Token)
	if err != nil || r != access.Guest {
		t.Fatalf("Authenticate = %v, %v; want guest", r, err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("Authenticate waited %v for the writer", d)
	}
	if !strings.Contains(f.log.String(), "an expired session was not deleted") {
		t.Fatalf("the failed delete isn't logged: %s", f.log)
	}
}
