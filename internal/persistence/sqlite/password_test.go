package sqlite_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.PasswordStore = (*sqlite.Store)(nil)

// newHash is a hash with the cheapest parameters.
func newHash(t *testing.T, pw string) password.Hash {
	t.Helper()
	h, err := password.NewWithParams(pw, password.Params{MemoryKiB: password.MinMemoryKiB, Passes: 1, Lanes: 1, SaltLen: 16, KeyLen: 32})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// passwordStore is a store with its database, which has the statements run on it.
func passwordStore(t *testing.T, stmts ...string) (*sqlite.Store, *sqlite.DB) {
	t.Helper()
	db := openTemp(t)
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	exec(t, db, stmts...)
	return sqlite.NewStore(db, sqlite.EmbeddedMigrations()), db
}

// credentials are the two settings of the password and the sessions, as one text to compare.
func credentials(t *testing.T, db *sqlite.DB) string {
	t.Helper()
	var out string
	if err := db.Read.QueryRowContext(t.Context(), `SELECT
		(SELECT coalesce(group_concat(key || '=' || value, ' '), '') FROM (SELECT * FROM settings WHERE key LIKE 'admin_%' ORDER BY key)) || ' sessions=' ||
		(SELECT coalesce(group_concat(hex(token_hash), ','), '') FROM (SELECT * FROM sessions ORDER BY token_hash))`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func want(h password.Hash, sessions ...string) string {
	hashes := make([]string, len(sessions))
	for i, s := range sessions {
		hashes[i] = fmt.Sprintf("%X", tokenHash(s))
	}
	return strings.Join([]string{
		`admin_credential="` + h.Fingerprint() + `"`, `admin_password_hash="` + h.Encode() + `"`, "sessions=" + strings.Join(hashes, ","),
	}, " ")
}

const anAccount = "INSERT INTO accounts (lb_username, created_at, is_current) VALUES ('rob', 1, %d)"

// Only an installation without an account, a hash and a fingerprint is new (ADR-0015): anything else has data or had a password.
func TestPasswordNeededOnlyOnANewInstallation(t *testing.T) {
	for name, c := range map[string]struct {
		stmt   string
		needed bool
	}{
		"new":                      {"", true},
		"new with other settings":  {`INSERT INTO settings (key, value) VALUES ('timezone', '"UTC"')`, true},
		"an account":               {strings.Replace(anAccount, "%d", "1", 1), false},
		"an account not current":   {strings.Replace(anAccount, "%d", "0", 1), false},
		"a fingerprint":            {`INSERT INTO settings (key, value) VALUES ('admin_credential', '"x"')`, false},
		"a hash":                   {`INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"x"')`, false},
		"a damaged hash, not JSON": {`INSERT INTO settings (key, value) VALUES ('admin_password_hash', '')`, false},
	} {
		t.Run(name, func(t *testing.T) {
			s, db := passwordStore(t)
			if c.stmt != "" {
				exec(t, db, c.stmt)
			}
			if got, err := s.PasswordNeeded(t.Context()); err != nil || got != c.needed {
				t.Fatalf("PasswordNeeded = %t, %v; want %t", got, err, c.needed)
			}
			before := credentials(t, db)
			err := s.CreatePassword(t.Context(), newHash(t, "first"), newSession("a", time.Unix(1, 0)))
			if c.needed {
				if err != nil {
					t.Fatalf("CreatePassword = %v on a new installation", err)
				}
				return
			}
			if !errors.Is(err, errs.ErrConflict) || credentials(t, db) != before {
				t.Fatalf("CreatePassword = %v, stored %s; want a conflict and nothing changed", err, credentials(t, db))
			}
		})
	}
}

func TestCreatePasswordStoresHashFingerprintAndSession(t *testing.T) {
	s, db := passwordStore(t)
	if _, err := s.Password(t.Context()); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("Password = %v before one is set, want ErrNotFound", err)
	}
	h := newHash(t, "first")
	if err := s.CreatePassword(t.Context(), h, newSession("a", time.Unix(1, 0))); err != nil {
		t.Fatal(err)
	}
	if got := credentials(t, db); got != want(h, "a") {
		t.Fatalf("stored %s\nwant   %s", got, want(h, "a"))
	}
	if got, err := s.Password(t.Context()); err != nil || !got.Verify("first") {
		t.Fatalf("Password = %v, verifies: %t", err, got.Verify("first"))
	}
	if needed, err := s.PasswordNeeded(t.Context()); err != nil || needed {
		t.Fatalf("PasswordNeeded = %t, %v after it is set", needed, err)
	}
}

// Of many first passwords at once one is stored, with its own session: the transaction decides, not what was read before.
func TestConcurrentFirstPasswords(t *testing.T) {
	s, db := passwordStore(t)
	const n = 20
	hashes := make([]password.Hash, n)
	for i := range hashes {
		hashes[i] = newHash(t, "first")
	}
	errsOf := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			errsOf[i] = s.CreatePassword(t.Context(), hashes[i], newSession(fmt.Sprint("s", i), time.Unix(1, 0)))
		})
	}
	close(start)
	wg.Wait()
	winner := -1
	for i, err := range errsOf {
		switch {
		case err == nil && winner < 0:
			winner = i
		case err == nil:
			t.Fatal("two first passwords were stored")
		case !errors.Is(err, errs.ErrConflict):
			t.Fatalf("err = %v, want a conflict", err)
		}
	}
	if winner < 0 || credentials(t, db) != want(hashes[winner], fmt.Sprint("s", winner)) {
		t.Fatalf("winner %d, stored %s", winner, credentials(t, db))
	}
}

// SetPassword replaces whatever is there, a damaged hash too, and signs everybody out.
func TestSetPasswordReplacesAndEndsEverySession(t *testing.T) {
	for name, stored := range map[string]string{
		"none":      "",
		"one":       `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"$argon2id$old"'), ('admin_credential', '"old"')`,
		"a damaged": `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '{')`,
	} {
		t.Run(name, func(t *testing.T) {
			s, db := passwordStore(t)
			if stored != "" {
				exec(t, db, stored)
			}
			for _, n := range []string{"a", "b"} {
				if err := sqlite.PlantSession(t.Context(), s, newSession(n, time.Unix(1, 0))); err != nil {
					t.Fatal(err)
				}
			}
			h := newHash(t, "second")
			if n, err := s.SetPassword(t.Context(), h); err != nil || n != 2 {
				t.Fatalf("SetPassword = %d, %v; want 2 sessions ended", n, err)
			}
			if got := credentials(t, db); got != want(h) {
				t.Fatalf("stored %s\nwant   %s", got, want(h))
			}
		})
	}
}

// Adopting is only for the hash the installation had (the upgrade from 0.6), and only while none is stored.
func TestAdoptPassword(t *testing.T) {
	h, other := newHash(t, "the variable's"), newHash(t, "the variable's") // one password, two salts
	fingerprint := func(h password.Hash) string {
		return `INSERT INTO settings (key, value) VALUES ('admin_credential', '"` + h.Fingerprint() + `"')`
	}
	for name, c := range map[string]struct {
		stmts   []string
		adopted bool
	}{
		"the installation's":        {[]string{fingerprint(h)}, true},
		"another one":               {[]string{fingerprint(other)}, false},
		"no fingerprint":            {nil, false},
		"a stored hash":             {[]string{fingerprint(h), `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"` + other.Encode() + `"')`}, false},
		"a damaged stored hash":     {[]string{fingerprint(h), `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '{')`}, false},
		"the same hash, stored yet": {[]string{fingerprint(h), `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"` + h.Encode() + `"')`}, false},
	} {
		t.Run(name, func(t *testing.T) {
			s, db := passwordStore(t, c.stmts...)
			if err := sqlite.PlantSession(t.Context(), s, newSession("a", time.Unix(1, 0))); err != nil {
				t.Fatal(err)
			}
			before := credentials(t, db)
			err := s.AdoptPassword(t.Context(), h)
			if c.adopted {
				if err != nil || credentials(t, db) != want(h, "a") {
					t.Fatalf("AdoptPassword = %v, stored %s; want it stored and the session kept", err, credentials(t, db))
				}
				return
			}
			if !errors.Is(err, errs.ErrConflict) || credentials(t, db) != before {
				t.Fatalf("AdoptPassword = %v, stored %s; want a conflict and nothing changed", err, credentials(t, db))
			}
		})
	}
}

// Sessions end when their fingerprint isn't the stored password's: a start of 0.6 stored its own (ADR-0029). Without a password nothing
// changes, else a new installation wouldn't be one any more.
func TestEndSessionsOfAnotherPassword(t *testing.T) {
	h := newHash(t, "stored")
	hash := `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"` + h.Encode() + `"')`
	fingerprint := func(fp string) string {
		return `INSERT INTO settings (key, value) VALUES ('admin_credential', '"` + fp + `"')`
	}
	for name, c := range map[string]struct {
		stmts   []string
		changed bool
		failure error
	}{
		"the password's":          {[]string{hash, fingerprint(h.Fingerprint())}, false, nil},
		"another one's":           {[]string{hash, fingerprint(newHash(t, "stored").Fingerprint())}, true, nil},
		"no fingerprint":          {[]string{hash}, true, nil},
		"no password":             {nil, false, nil},
		"a fingerprint, no hash":  {[]string{fingerprint(h.Fingerprint())}, false, nil},
		"a damaged password hash": {[]string{fingerprint(h.Fingerprint()), `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '{')`}, false, persistence.ErrPasswordDamaged},
	} {
		t.Run(name, func(t *testing.T) {
			s, db := passwordStore(t, c.stmts...)
			for _, n := range []string{"a", "b"} {
				if err := sqlite.PlantSession(t.Context(), s, newSession(n, time.Unix(1, 0))); err != nil {
					t.Fatal(err)
				}
			}
			stored, ended := credentials(t, db), int64(0)
			if c.changed {
				stored, ended = want(h), 2
			}
			n, changed, err := s.EndSessionsOfAnotherPassword(t.Context())
			if n != ended || changed != c.changed || !errors.Is(err, c.failure) {
				t.Errorf("EndSessionsOfAnotherPassword = %d, %t, %v; want %d, %t, %v", n, changed, err, ended, c.changed, c.failure)
			}
			if got := credentials(t, db); got != stored {
				t.Errorf("stored %s\nwant   %s", got, stored)
			}
		})
	}
}

// A change is for the session that asked for it and the password that was verified, both as they are stored when it is written. It ends every
// session and starts the new one.
func TestChangePassword(t *testing.T) {
	old := newHash(t, "old")
	hash := func(h password.Hash) string {
		return `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"` + h.Encode() + `"'), ('admin_credential', '"` + h.Fingerprint() + `"')`
	}
	for name, c := range map[string]struct {
		stmts   []string
		session string
		failure error
	}{
		"both as they were":        {[]string{hash(old)}, "a", nil},
		"the session has ended":    {[]string{hash(old)}, "gone", persistence.ErrSessionEnded},
		"another password":         {[]string{hash(newHash(t, "old"))}, "a", persistence.ErrPasswordChanged}, // the same one, set anew
		"no password":              {nil, "a", persistence.ErrPasswordChanged},
		"a damaged hash":           {[]string{`INSERT INTO settings (key, value) VALUES ('admin_password_hash', '{')`}, "a", persistence.ErrPasswordChanged},
		"both changed (the 401's)": {[]string{hash(newHash(t, "old"))}, "gone", persistence.ErrSessionEnded},
	} {
		t.Run(name, func(t *testing.T) {
			s, db := passwordStore(t, c.stmts...)
			for _, n := range []string{"a", "b"} {
				if err := sqlite.PlantSession(t.Context(), s, newSession(n, time.Unix(1, 0))); err != nil {
					t.Fatal(err)
				}
			}
			next, before := newHash(t, "next"), credentials(t, db)
			n, err := s.ChangePassword(t.Context(), tokenHash(c.session), old, next, newSession("new", time.Unix(2, 0)))
			if c.failure == nil {
				if err != nil || n != 2 || credentials(t, db) != want(next, "new") {
					t.Fatalf("ChangePassword = %d, %v, stored %s\nwant 2 ended and %s", n, err, credentials(t, db), want(next, "new"))
				}
				return
			}
			if !errors.Is(err, c.failure) || n != 0 || credentials(t, db) != before {
				t.Fatalf("ChangePassword = %d, %v, stored %s; want %v and nothing changed", n, err, credentials(t, db), c.failure)
			}
		})
	}
}

// Of many changes at once, from two sessions, one is stored: it ends the sessions of all the others.
func TestConcurrentPasswordChanges(t *testing.T) {
	s, db := passwordStore(t)
	old := newHash(t, "old")
	if _, err := s.SetPassword(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a", "b"} {
		if err := sqlite.PlantSession(t.Context(), s, newSession(n, time.Unix(1, 0))); err != nil {
			t.Fatal(err)
		}
	}
	const n = 20
	hashes := make([]password.Hash, n)
	for i := range hashes {
		hashes[i] = newHash(t, "next")
	}
	errsOf := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			_, errsOf[i] = s.ChangePassword(t.Context(), tokenHash([]string{"a", "b"}[i%2]), old, hashes[i], newSession(fmt.Sprint("s", i), time.Unix(1, 0)))
		})
	}
	close(start)
	wg.Wait()
	winner := -1
	for i, err := range errsOf {
		switch {
		case err == nil && winner < 0:
			winner = i
		case err == nil:
			t.Fatal("two changes were stored")
		case !errors.Is(err, persistence.ErrSessionEnded):
			t.Fatalf("err = %v, want an ended session", err)
		}
	}
	if winner < 0 || credentials(t, db) != want(hashes[winner], fmt.Sprint("s", winner)) {
		t.Fatalf("winner %d, stored %s", winner, credentials(t, db))
	}
}

// All or nothing, whichever statement fails.
func TestAPasswordWriteThatFailsStoresNothing(t *testing.T) {
	h, old := newHash(t, "new"), newHash(t, "old")
	writes := map[string]struct {
		setup    []string
		write    func(s *sqlite.Store) error
		triggers []string
		keeps    bool // writes no hash
	}{
		"CreatePassword": {
			nil,
			func(s *sqlite.Store) error {
				return s.CreatePassword(t.Context(), h, newSession("new", time.Unix(1, 0)))
			},
			[]string{"INSERT ON sessions"},
			false,
		},
		"SetPassword": {
			[]string{
				`INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"old"'), ('admin_credential', '"old"')`,
				`INSERT INTO sessions (token_hash, created_at, expires_at, last_seen_at) VALUES (x'` + strings.Repeat("ab", 32) + `', 1, 2, 1)`,
			},
			func(s *sqlite.Store) error { _, err := s.SetPassword(t.Context(), h); return err },
			[]string{"DELETE ON sessions"},
			false,
		},
		"ChangePassword": {
			[]string{
				`INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"` + old.Encode() + `"'), ('admin_credential', '"` + old.Fingerprint() + `"')`,
				`INSERT INTO sessions (token_hash, created_at, expires_at, last_seen_at) VALUES (x'` + strings.Repeat("ab", 32) + `', 1, 2, 1)`,
			},
			func(s *sqlite.Store) error {
				_, err := s.ChangePassword(t.Context(), bytes.Repeat([]byte{0xab}, 32), old, h, newSession("new", time.Unix(1, 0)))
				return err
			},
			[]string{"DELETE ON sessions", "INSERT ON sessions"},
			false,
		},
		"AdoptPassword": {
			[]string{`INSERT INTO settings (key, value) VALUES ('admin_credential', '"` + h.Fingerprint() + `"')`},
			func(s *sqlite.Store) error { return s.AdoptPassword(t.Context(), h) },
			nil,
			false,
		},
		"EndSessionsOfAnotherPassword": {
			[]string{
				`INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"` + h.Encode() + `"'), ('admin_credential', '"old"')`,
				`INSERT INTO sessions (token_hash, created_at, expires_at, last_seen_at) VALUES (x'` + strings.Repeat("ab", 32) + `', 1, 2, 1)`,
			},
			func(s *sqlite.Store) error { _, _, err := s.EndSessionsOfAnotherPassword(t.Context()); return err },
			[]string{"DELETE ON sessions"},
			true,
		},
	}
	for name, w := range writes {
		triggers := append(w.triggers, "INSERT ON settings WHEN NEW.key = 'admin_credential'")
		if !w.keeps {
			triggers = append(triggers, "INSERT ON settings WHEN NEW.key = 'admin_password_hash'")
		}
		for _, on := range triggers {
			t.Run(name+" "+on, func(t *testing.T) {
				s, db := passwordStore(t, w.setup...)
				exec(t, db, "CREATE TRIGGER fails BEFORE "+on+" BEGIN SELECT RAISE(ABORT, 'disk full'); END")
				before := credentials(t, db)
				err := w.write(s)
				if err == nil || credentials(t, db) != before {
					t.Fatalf("err = %v, stored %s; want an error and nothing changed", err, credentials(t, db))
				}
				if strings.Contains(err.Error(), h.Encode()) || strings.Contains(err.Error(), old.Encode()) {
					t.Fatalf("the error quotes the hash: %v", err)
				}
			})
		}
	}
}

// A damaged hash is its own error, never "none", and is not quoted.
func TestADamagedHashIsNotNone(t *testing.T) {
	for _, stored := range []string{"", "{", "null", `""`, "5", `"$argon2id$v=19$m=1,t=1,p=1$c2VjcmV0$c2VjcmV0"`, `["secret"]`} {
		s, db := passwordStore(t)
		exec(t, db, `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '`+stored+`')`)
		h, err := s.Password(t.Context())
		if !errors.Is(err, persistence.ErrPasswordDamaged) || errors.Is(err, errs.ErrNotFound) {
			t.Errorf("%q: err = %v, want ErrPasswordDamaged", stored, err)
		}
		if h.Verify("") || err != nil && strings.Contains(err.Error(), "c2Vj") {
			t.Errorf("%q: the error quotes it, or it verifies: %v", stored, err)
		}
	}
}

// The context bounds only the wait for the writer; another process that holds it too long is a 503 (ADR-0015).
func TestAPasswordWriteWaitsForTheWriterOnlyAsLongAsItsContext(t *testing.T) {
	s, db := passwordStore(t)
	h := newHash(t, "new")
	tx, err := db.Write.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for name, write := range map[string]func(context.Context) error{
		"CreatePassword": func(ctx context.Context) error { return s.CreatePassword(ctx, h, newSession("a", time.Unix(1, 0))) },
		"SetPassword":    func(ctx context.Context) error { _, err := s.SetPassword(ctx, h); return err },
		"ChangePassword": func(ctx context.Context) error {
			_, err := s.ChangePassword(ctx, tokenHash("a"), h, h, newSession("b", time.Unix(1, 0)))
			return err
		},
		"AdoptPassword": func(ctx context.Context) error { return s.AdoptPassword(ctx, h) },
		"EndSessionsOfAnotherPassword": func(ctx context.Context) error {
			_, _, err := s.EndSessionsOfAnotherPassword(ctx)
			return err
		},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		if err := write(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s = %v while the writer is held, want its context's end", name, err)
		}
		cancel()
	}
}
