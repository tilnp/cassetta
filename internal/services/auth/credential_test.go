package auth_test

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/auth"
)

// withHash is f's store under a service configured with h, as a restart with another hash would be.
func (f *fixture) withHash(h password.Hash) *auth.Service {
	return auth.NewService(f.store, auth.Options{
		Hash: h, Now: f.clock.Now, Logger: slog.New(slog.NewJSONHandler(f.log, nil)),
	})
}

func (f *fixture) storedFingerprint(t *testing.T) string {
	t.Helper()
	v, err := f.store.Setting(t.Context(), persistence.SettingAdminCredential)
	if errors.Is(err, errs.ErrNotFound) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(v)
}

// ADR-0015 amendment: replacing the password (its hash) and restarting ends every session; the same hash keeps them.
func TestAPasswordChangeEndsEverySession(t *testing.T) {
	f := newFixture(t)
	a, b := hashOfThePassword(t), hashOfThePassword(t) // one password, two salts: another hash
	s := f.withHash(a)
	early := f.start(t)
	if err := s.EnsureCredential(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.exists(t, early.Token) {
		t.Fatal("a session from before any fingerprint was stored survived")
	}
	stored := f.storedFingerprint(t)
	if stored == "" {
		t.Fatal("no fingerprint stored")
	}

	kept := f.start(t)
	if err := f.withHash(a).EnsureCredential(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.role(t, kept.Token) != access.Admin || f.storedFingerprint(t) != stored {
		t.Fatal("a restart with the same hash ended a session or changed the fingerprint")
	}

	other := f.start(t)
	if err := f.withHash(b).EnsureCredential(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.exists(t, kept.Token) || f.exists(t, other.Token) {
		t.Fatal("a session survived a password change")
	}
	if fp := f.storedFingerprint(t); fp == stored || fp == "" {
		t.Fatalf("fingerprint %s after the change, was %s", fp, stored)
	}
	if !strings.Contains(f.log.String(), "sessions ended") {
		t.Fatalf("no log line for the ended sessions: %s", f.log)
	}
}

// The fingerprint can't stand in for the hash: it holds neither the PHC string nor its salt or key.
func TestTheFingerprintHoldsNoHash(t *testing.T) {
	f := newFixture(t)
	h := hashOfThePassword(t)
	if err := f.withHash(h).EnsureCredential(t.Context()); err != nil {
		t.Fatal(err)
	}
	fp := f.storedFingerprint(t)
	parts := strings.Split(h.Encode(), "$")
	for _, s := range []string{h.Encode(), parts[4], parts[5]} {
		if strings.Contains(fp, s) {
			t.Fatalf("fingerprint %s holds part of the hash", fp)
		}
	}
	key, _ := base64.RawStdEncoding.DecodeString(parts[5])
	if strings.Contains(fp, hexOf(key)) {
		t.Fatalf("fingerprint %s holds the key in hex", fp)
	}
}

// deleteFails is a store whose DeleteAllSessions fails.
type deleteFails struct{ *store }

func (deleteFails) DeleteAllSessions(context.Context) (int64, error) {
	return 0, errors.New("disk full")
}

// When the sessions can't be deleted, the new fingerprint isn't stored, so the next start tries again.
func TestAFailedRevocationIsRetried(t *testing.T) {
	f := newFixture(t)
	early := f.start(t)
	s := auth.NewService(deleteFails{f.store}, auth.Options{Hash: hashOfThePassword(t), Now: f.clock.Now})
	if err := s.EnsureCredential(t.Context()); err == nil {
		t.Fatal("EnsureCredential = nil although the sessions weren't deleted")
	}
	if f.storedFingerprint(t) != "" || !f.exists(t, early.Token) {
		t.Fatal("a fingerprint was stored although the sessions survived")
	}
}
