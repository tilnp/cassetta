package auth_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/auth"
)

// previousRelease is a start of 0.6 on f's database with the password h in its variable: it stores only the fingerprint.
func (f *fixture) previousRelease(t *testing.T, h password.Hash) {
	t.Helper()
	if err := f.store.SetSetting(t.Context(), persistence.SettingAdminCredential, json.RawMessage(`"`+h.Fingerprint()+`"`)); err != nil {
		t.Fatal(err)
	}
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

// A start keeps the sessions of the stored password, and ends those of another one: 0.6 has run on the database in between, with the
// password of its variable (ADR-0029).
func TestSessionsOfAnotherPasswordEndAtTheStart(t *testing.T) {
	f := newFixture(t)
	stored := f.storedFingerprint(t)
	kept := f.start(t)
	if err := f.svc.EnsureCredential(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.role(t, kept.Token) != access.Admin || f.storedFingerprint(t) != stored {
		t.Fatal("a start with the same password ended a session or changed the fingerprint")
	}

	f.previousRelease(t, hashOfThePassword(t)) // the same password, another salt
	if err := f.svc.EnsureCredential(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.exists(t, kept.Token) || f.storedFingerprint(t) != stored {
		t.Fatal("a session of another password survived, or the fingerprint isn't the stored password's")
	}
	if !strings.Contains(f.log.String(), "sessions ended") {
		t.Fatalf("no log line for the ended sessions: %s", f.log)
	}
}

// While no password is set the start stores no fingerprint: with one, the installation wouldn't be new any more, and nobody could ever
// set the first password (ADR-0015).
func TestNoFingerprintWithoutAPassword(t *testing.T) {
	f := newEmptyFixture(t)
	if err := f.svc.EnsureCredential(t.Context()); err != nil {
		t.Fatal(err)
	}
	if needed, err := f.store.PasswordNeeded(t.Context()); err != nil || !needed || f.storedFingerprint(t) != "" {
		t.Fatalf("PasswordNeeded = %t, %v, fingerprint %q; want a new installation still", needed, err, f.storedFingerprint(t))
	}
}

// The fingerprint can't stand in for the hash: it holds neither the PHC string nor its salt or key.
func TestTheFingerprintHoldsNoHash(t *testing.T) {
	f := newFixture(t)
	h := hashOfThePassword(t)
	f.setPassword(t, h)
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
	f.previousRelease(t, hashOfThePassword(t))
	before := f.storedFingerprint(t)
	s := auth.NewService(deleteFails{f.store}, auth.Options{Now: f.clock.Now})
	if err := s.EnsureCredential(t.Context()); err == nil {
		t.Fatal("EnsureCredential = nil although the sessions weren't deleted")
	}
	if f.storedFingerprint(t) != before || !f.exists(t, early.Token) {
		t.Fatal("a fingerprint was stored although the sessions survived")
	}
}
