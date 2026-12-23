package sqlite_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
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
	want := newSession("a", now)
	if err := s.StartSession(t.Context(), want, nil, persistence.Expired{}); err != nil {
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
	if err := s.StartSession(t.Context(), want, nil, persistence.Expired{}); !errors.Is(err, errs.ErrConflict) {
		t.Fatalf("the same hash twice: %v, want ErrConflict", err)
	}
}

func TestTouchSessionOnlyMovesForward(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	if err := s.StartSession(t.Context(), newSession("a", now), nil, persistence.Expired{}); err != nil {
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
		if err := s.StartSession(t.Context(), newSession(n, now), nil, persistence.Expired{}); err != nil {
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
func TestStartSessionDeletesExpiredSessions(t *testing.T) {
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
		if err := s.StartSession(t.Context(), r, nil, persistence.Expired{}); err != nil {
			t.Fatal(err)
		}
	}
	x := persistence.Expired{Now: now, IdleCutoff: idleCutoff}
	if err := s.StartSession(t.Context(), newSession("new", now), nil, x); err != nil {
		t.Fatal(err)
	}
	if !sessionExists(t, s, "new") {
		t.Error("the new session wasn't stored")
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
	for _, n := range []string{"previous", "other"} {
		if err := s.StartSession(t.Context(), newSession(n, now), nil, persistence.Expired{}); err != nil {
			t.Fatal(err)
		}
	}
	expired := newSession("expired", now)
	expired.ExpiresAt = now
	if err := s.StartSession(t.Context(), expired, nil, persistence.Expired{}); err != nil {
		t.Fatal(err)
	}
	// "other" is live and exists already: the insert fails after both deletes, which must be undone.
	err := s.StartSession(t.Context(), newSession("other", now), tokenHash("previous"), persistence.Expired{Now: now})
	if !errors.Is(err, errs.ErrConflict) {
		t.Fatalf("a token that exists already: %v, want ErrConflict", err)
	}
	for _, n := range []string{"previous", "other", "expired"} {
		if !sessionExists(t, s, n) {
			t.Fatalf("a failed start deleted the session %q", n)
		}
	}
	if err := s.StartSession(t.Context(), newSession("new", now), tokenHash("previous"), persistence.Expired{}); err != nil {
		t.Fatal(err)
	}
	if sessionExists(t, s, "previous") || !sessionExists(t, s, "other") || !sessionExists(t, s, "new") {
		t.Fatal("want the previous session replaced and the other one kept")
	}
}

func TestDeleteAllSessions(t *testing.T) {
	s := migratedStore(t)
	now := time.Unix(1_700_000_000, 0)
	for _, n := range []string{"a", "b", "c"} {
		if err := s.StartSession(t.Context(), newSession(n, now), nil, persistence.Expired{}); err != nil {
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
	steps := []func() error{
		func() error { return s.StartSession(t.Context(), newSession("a", now), nil, persistence.Expired{}) },
		func() error { return s.StartSession(t.Context(), newSession("b", now), nil, persistence.Expired{}) },
		func() error { return s.TouchSession(t.Context(), tokenHash("a"), now.Add(time.Minute)) },
		func() error { _, err := s.DeleteSession(t.Context(), tokenHash("a")); return err },
		func() error {
			x := persistence.Expired{Now: now.Add(time.Hour), IdleCutoff: now}
			return s.StartSession(t.Context(), newSession("c", now), tokenHash("b"), x)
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
