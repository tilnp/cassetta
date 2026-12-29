package sqlite_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.SessionStore = (*sqlite.Store)(nil)

func tokenHash(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

func newSession(name string, created time.Time) persistence.Session {
	return persistence.Session{
		TokenHash: tokenHash(name), CreatedAt: created, ExpiresAt: created.Add(30 * 24 * time.Hour), LastSeenAt: created,
	}
}

func sessionExists(t *testing.T, s *sqlite.Store, name string) bool {
	t.Helper()
	_, err := s.SessionByHash(t.Context(), tokenHash(name))
	if err != nil && !errors.Is(err, errs.ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

func TestSessionRoundTrip(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	h := newHash(t, "a password")
	if _, err := s.SetPassword(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	want := newSession("a", now)
	if err := s.StartSession(t.Context(), want, nil, h); err != nil {
		t.Fatal(err)
	}
	got, err := s.SessionByHash(t.Context(), tokenHash("a"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.TokenHash, want.TokenHash) || !got.CreatedAt.Equal(want.CreatedAt) ||
		!got.ExpiresAt.Equal(want.ExpiresAt) || !got.LastSeenAt.Equal(want.LastSeenAt) {
		t.Fatalf("SessionByHash = %+v, want %+v", got, want)
	}
	if _, err := s.SessionByHash(t.Context(), tokenHash("b")); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("unknown hash: %v, want ErrNotFound", err)
	}
	if err := s.StartSession(t.Context(), want, nil, h); !errors.Is(err, errs.ErrConflict) {
		t.Fatalf("the same hash twice: %v, want ErrConflict", err)
	}
}

func TestTouchSessionOnlyMovesForward(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	if err := sqlite.PlantSession(t.Context(), s, newSession("a", now)); err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Hour)
	if err := s.TouchSession(t.Context(), tokenHash("a"), later); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchSession(t.Context(), tokenHash("a"), now); err != nil { // an older request finishing late
		t.Fatal(err)
	}
	got, err := s.SessionByHash(t.Context(), tokenHash("a"))
	if err != nil || !got.LastSeenAt.Equal(later) || !got.CreatedAt.Equal(now) {
		t.Fatalf("after touches: %+v, %v; want last seen %v", got, err, later)
	}
	if err := s.TouchSession(t.Context(), tokenHash("gone"), later); err != nil {
		t.Fatalf("touching a deleted session: %v, want nil (nothing to do)", err)
	}
}

func TestDeleteSession(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	for _, n := range []string{"a", "b"} {
		if err := sqlite.PlantSession(t.Context(), s, newSession(n, now)); err != nil {
			t.Fatal(err)
		}
	}
	if deleted, err := s.DeleteSession(t.Context(), tokenHash("a")); err != nil || !deleted {
		t.Fatalf("DeleteSession = %v, %v; want true", deleted, err)
	}
	if sessionExists(t, s, "a") || !sessionExists(t, s, "b") {
		t.Fatal("DeleteSession removed the wrong row")
	}
	if deleted, err := s.DeleteSession(t.Context(), tokenHash("a")); err != nil || deleted {
		t.Fatalf("deleting it again: %v, %v; want false, nil", deleted, err)
	}
}

// A session expires at its absolute expiry or when idle since cutoff; both bounds are inclusive.
func TestDeleteExpiredSessions(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	idleCutoff := now.Add(-7 * 24 * time.Hour)
	rows := map[string]persistence.Session{
		"live":            {ExpiresAt: now.Add(time.Second), LastSeenAt: idleCutoff.Add(time.Second)},
		"expires now":     {ExpiresAt: now, LastSeenAt: now},
		"expired":         {ExpiresAt: now.Add(-time.Hour), LastSeenAt: now},
		"idle at cutoff":  {ExpiresAt: now.Add(time.Hour), LastSeenAt: idleCutoff},
		"idle for longer": {ExpiresAt: now.Add(time.Hour), LastSeenAt: idleCutoff.Add(-time.Hour)},
	}
	for name, r := range rows {
		r.TokenHash, r.CreatedAt = tokenHash(name), now.Add(-time.Hour)
		if err := sqlite.PlantSession(t.Context(), s, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteExpiredSessions(t.Context(), now, idleCutoff); err != nil {
		t.Fatal(err)
	}
	for name := range rows {
		if sessionExists(t, s, name) != (name == "live") {
			t.Errorf("%s: exists %v after the cleanup", name, name != "live")
		}
	}
}

// A sign-in's new session replaces the one it came with, all or nothing.
func TestStartSessionReplacesThePreviousOne(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	h := newHash(t, "a password")
	if _, err := s.SetPassword(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"previous", "other"} {
		if err := sqlite.PlantSession(t.Context(), s, newSession(n, now)); err != nil {
			t.Fatal(err)
		}
	}
	// "other" exists already: the insert fails after the delete, which must be undone.
	err := s.StartSession(t.Context(), newSession("other", now), tokenHash("previous"), h)
	if !errors.Is(err, errs.ErrConflict) {
		t.Fatalf("a token that exists already: %v, want ErrConflict", err)
	}
	for _, n := range []string{"previous", "other"} {
		if !sessionExists(t, s, n) {
			t.Fatalf("a failed start deleted the session %q", n)
		}
	}
	if err := s.StartSession(t.Context(), newSession("new", now), tokenHash("previous"), h); err != nil {
		t.Fatal(err)
	}
	if sessionExists(t, s, "previous") || !sessionExists(t, s, "other") || !sessionExists(t, s, "new") {
		t.Fatal("want the previous session replaced and the other one kept")
	}
}

// A session belongs to the password that was verified for it (ADR-0015): one replaced meanwhile, or gone, starts none, and the
// session that the sign-in came with stays.
func TestStartSessionOnlyForTheStoredPassword(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	verified := newHash(t, "a password")
	for name, stored := range map[string]string{
		"replaced by another password":    newHash(t, "another password").Encode(),
		"replaced by the same, new salt":  newHash(t, "a password").Encode(),
		"damaged":                         "$argon2id$",
		"gone":                            "",
		"the zero hash, of an empty text": password.Hash{}.Encode(),
	} {
		t.Run(name, func(t *testing.T) {
			s, db := passwordStore(t)
			if err := sqlite.PlantSession(t.Context(), s, newSession("previous", now)); err != nil {
				t.Fatal(err)
			}
			if stored != "" {
				exec(t, db, `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"`+stored+`"')`)
			}
			for _, h := range []password.Hash{verified, {}} {
				if err := s.StartSession(t.Context(), newSession("new", now), tokenHash("previous"), h); !errors.Is(err, persistence.ErrPasswordChanged) {
					t.Errorf("StartSession = %v, want ErrPasswordChanged", err)
				}
			}
			if !sessionExists(t, s, "previous") || sessionExists(t, s, "new") {
				t.Error("a refused session was stored, or ended the previous one")
			}
		})
	}
}

func TestDeleteAllSessions(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	for _, n := range []string{"a", "b", "c"} {
		if err := sqlite.PlantSession(t.Context(), s, newSession(n, now)); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.DeleteAllSessions(t.Context()); err != nil || n != 3 {
		t.Fatalf("DeleteAllSessions = %d, %v; want 3", n, err)
	}
	if sessionExists(t, s, "a") {
		t.Fatal("a session survived")
	}
}

// ADR-0013: sessions change no statistic, so none of their writes bumps db_generation (the promise of the M3
// generation test).
func TestSessionWritesDontBumpTheGeneration(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	before := generation(t, s)
	h := newHash(t, "a password")
	steps := []func() error{
		func() error { _, err := s.SetPassword(t.Context(), h); return err },
		func() error { return sqlite.PlantSession(t.Context(), s, newSession("a", now)) },
		func() error { return sqlite.PlantSession(t.Context(), s, newSession("b", now)) },
		func() error { return s.TouchSession(t.Context(), tokenHash("a"), now.Add(time.Minute)) },
		func() error { _, err := s.DeleteSession(t.Context(), tokenHash("a")); return err },
		func() error { return s.StartSession(t.Context(), newSession("c", now), tokenHash("b"), h) },
		func() error {
			return s.DeleteExpiredSessions(t.Context(), now.Add(time.Hour), now)
		},
		func() error { _, err := s.DeleteAllSessions(t.Context()); return err },
	}
	for i, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if g := generation(t, s); g != before {
		t.Fatalf("generation %d after session writes, want %d", g, before)
	}
}
