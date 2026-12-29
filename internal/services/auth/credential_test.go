package auth_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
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

// `cassetta set-password` can store a password while serve starts. Here 0.6 has run in between, so the start has sessions to end, and
// set-password holds the writer: what the start does must follow from what is stored once it gets the writer. Else the old password's
// fingerprint would stand beside the new hash, and the next start would end the new password's sessions.
func TestAPasswordStoredDuringTheStartKeepsItsSessions(t *testing.T) {
	f := newFixture(t)
	f.previousRelease(t, hashOfThePassword(t))
	h := hashOfThePassword(t) // the new one

	setPassword, err := f.db.Write.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = setPassword.Rollback() }()
	before := f.db.Write.Stats().WaitCount
	done := make(chan error, 1)
	go func() { done <- f.svc.EnsureCredential(t.Context()) }()
	for f.db.Write.Stats().WaitCount == before { // until the start waits for the writer
		select {
		case err := <-done:
			t.Fatalf("EnsureCredential = %v without waiting for the writer", err)
		case <-time.After(time.Millisecond):
		}
	}
	for _, stmt := range []string{
		`UPDATE settings SET value = '"` + h.Encode() + `"' WHERE key = 'admin_password_hash'`,
		`UPDATE settings SET value = '"` + h.Fingerprint() + `"' WHERE key = 'admin_credential'`,
		`INSERT INTO sessions (token_hash, created_at, expires_at, last_seen_at) VALUES (x'` + strings.Repeat("ab", 32) + `', 1, 2, 1)`,
	} {
		if _, err := setPassword.ExecContext(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := setPassword.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if got := f.storedFingerprint(t); got != `"`+h.Fingerprint()+`"` {
		t.Errorf("fingerprint %s, want the new password's", got)
	}
	if n := f.sessions(t); n != 1 {
		t.Errorf("%d sessions, want the new password's one", n)
	}
	if strings.Contains(f.log.String(), "sessions ended") {
		t.Errorf("the log says that sessions ended: %s", f.log)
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

// When the sessions can't be deleted, the new fingerprint isn't stored, so the next start tries again.
func TestAFailedRevocationIsRetried(t *testing.T) {
	f := newFixture(t)
	early := f.start(t)
	f.previousRelease(t, hashOfThePassword(t))
	before := f.storedFingerprint(t)
	f.exec(t, "CREATE TRIGGER refuse BEFORE DELETE ON sessions BEGIN SELECT RAISE(ABORT, 'disk full'); END")
	if err := f.svc.EnsureCredential(t.Context()); err == nil {
		t.Fatal("EnsureCredential = nil although the sessions weren't deleted")
	}
	if f.storedFingerprint(t) != before || !f.exists(t, early.Token) {
		t.Fatal("a fingerprint was stored although the sessions survived")
	}
	f.exec(t, "DROP TRIGGER refuse")
	if err := f.svc.EnsureCredential(t.Context()); err != nil || f.storedFingerprint(t) == before || f.exists(t, early.Token) {
		t.Fatalf("EnsureCredential = %v at the next start, want the session ended and the fingerprint stored", err)
	}
}
