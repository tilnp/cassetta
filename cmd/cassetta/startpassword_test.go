package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

const (
	insertAccount = `INSERT INTO accounts (id, lb_username, created_at, is_current) VALUES (1, 'rob', 1, 1)`
	damagedHash   = `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"$argon2id$damaged-secret"')`
)

// serveEnvOf configures a server on dir, which it leaves as it is.
func serveEnvOf(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("CASSETTA_LISTEN_ADDR", "127.0.0.1:0")
	t.Setenv("CASSETTA_DATA_DIR", dir)
}

func insertFingerprint(h password.Hash) string {
	return `INSERT INTO settings (key, value) VALUES ('admin_credential', '"` + h.Fingerprint() + `"')`
}

// oldVariables are the ways the variable of 0.6 can't be taken over by an installation whose password is another one.
func oldVariables(t *testing.T) map[string]map[string]string {
	t.Helper()
	other := testAdminHash(t).Encode() // another salt
	file := filepath.Join(t.TempDir(), "hash")
	if err := os.WriteFile(file, []byte(other+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const direct, asFile = "CASSETTA_ADMIN_PASSWORD_HASH", "CASSETTA_ADMIN_PASSWORD_HASH_FILE"
	return map[string]map[string]string{
		"missing":            {},
		"empty":              {direct: "", asFile: ""},
		"not a hash":         {direct: "variable-secret"},
		"another password's": {direct: other},
		"no such file":       {asFile: file + "-secret"},
		"another's file":     {asFile: file},
		"set both ways":      {direct: other, asFile: file},
	}
}

// An installation that isn't new never opens the setup by accident (ADR-0015): without a usable password serve exits with 1, says how to
// store one in a way that works without a running container, and changes nothing.
func TestServeRefusesWithoutAPassword(t *testing.T) {
	stored := testAdminHash(t)
	for name, dataDir := range map[string]func(t *testing.T) string{
		"listens":            staleDataDir,
		"only an account":    func(t *testing.T) string { return checkDir(t, insertAccount) },
		"only a fingerprint": func(t *testing.T) string { return checkDir(t, insertFingerprint(stored), aSession) },
		"a lost hash":        func(t *testing.T) string { return checkDir(t, insertAccount, insertFingerprint(stored), aSession) },
		"a damaged hash": func(t *testing.T) string {
			return checkDir(t, insertAccount, insertFingerprint(stored), damagedHash, aSession)
		},
		"only a damaged hash": func(t *testing.T) string { return checkDir(t, damagedHash) },
	} {
		for variable, env := range oldVariables(t) {
			t.Run(name+", variable "+variable, func(t *testing.T) {
				dir := dataDir(t)
				serveEnvOf(t, dir)
				for k, v := range env {
					t.Setenv(k, v)
				}
				before := dump(t, dir)
				var stderr syncBuffer
				if code := run([]string{"serve"}, io.Discard, &stderr); code != 1 {
					t.Fatalf("exit code = %d, want 1", code)
				}
				log := stderr.String()
				if !strings.Contains(log, "docker run --rm -it -v cassetta-data:/data <image> set-password") {
					t.Errorf("the refusal doesn't say how to go on: %s", log)
				}
				if strings.Contains(log, "listening") || strings.Contains(log, "setupCode") || strings.Contains(log, "secret") || strings.Contains(log, "$argon2id") {
					t.Errorf("the log has a listener, a setup code or a value: %s", log)
				}
				if after := dump(t, dir); after != before {
					t.Errorf("the refused start changed the database.\nbefore:\n%s\nafter:\n%s", before, after)
				}
			})
		}
	}
}

// The upgrade from 0.6: the variable's hash is stored once, and the sessions stay. After it the variable isn't read any more, whatever it is.
func TestServeTakesTheOldVariableOverOnce(t *testing.T) {
	for _, form := range []string{"CASSETTA_ADMIN_PASSWORD_HASH", "CASSETTA_ADMIN_PASSWORD_HASH_FILE"} {
		t.Run(form, func(t *testing.T) {
			h := testAdminHash(t)
			setServeEnv(t)
			addr, _, stop := startServe(t) // a session, of the password h below
			cookie := login(t, "http://"+addr)
			stop()
			dir := os.Getenv("CASSETTA_DATA_DIR")
			db, err := sqlite.Open(t.Context(), filepath.Join(dir, dbFile))
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range []string{insertAccount, `DELETE FROM settings WHERE key LIKE 'admin_%'`, insertFingerprint(h)} { // as 0.6 leaves it
				_, e := db.Write.ExecContext(t.Context(), s)
				err = errors.Join(err, e)
			}
			if err := errors.Join(err, db.Close()); err != nil {
				t.Fatal(err)
			}
			value := h.Encode()
			if strings.HasSuffix(form, "_FILE") {
				value = filepath.Join(t.TempDir(), "hash")
				if err := os.WriteFile(value, []byte(h.Encode()+"\r\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			const adopted, warned = "is stored in the database from now on", "isn't used any more: remove it"
			for i, v := range []string{value, value, "/not a hash, no file", ""} {
				t.Setenv(form, v)
				addr, stderr, stop := startServe(t)
				base := "http://" + addr
				if got := role(t, base, cookie); got != `{"role":"admin"}` {
					t.Errorf("start %d: the session from before is %s", i+1, got)
				}
				login(t, base)
				stop()
				log := stderr.String()
				if got, want := strings.Count(log, adopted), max(0, 1-i); got != want {
					t.Errorf("start %d: taken over %d times, want %d: %s", i+1, got, want, log)
				}
				if got, want := strings.Count(log, warned), min(1, len(v)); got != want {
					t.Errorf("start %d: %d warnings, want %d: %s", i+1, got, want, log)
				}
				if strings.Contains(log, "$argon2id") || v != "" && strings.Contains(log, v) {
					t.Errorf("start %d: the log holds the value: %s", i+1, log)
				}
			}
		})
	}
}

// A new installation ignores the variable, whatever it is, and says that it can go.
func TestServeOnANewInstallationIgnoresTheOldVariable(t *testing.T) {
	for name, env := range oldVariables(t) {
		t.Run(name, func(t *testing.T) {
			serveEnvOf(t, t.TempDir())
			set := false
			for k, v := range env {
				t.Setenv(k, v)
				set = set || v != ""
			}
			addr, stderr, stop := startServe(t)
			base := "http://" + addr
			if r := call(t, http.MethodPost, base+"/api/session", "", `{"password":"`+testAdminPassword+`"}`); r.status != 401 {
				t.Errorf("a sign-in with the variable's password: %d, want 401", r.status)
			}
			waitForReady(t, addr, stderr)
			stop()
			if got := strings.Contains(stderr.String(), "isn't used any more: remove it"); got != set {
				t.Errorf("warned: %t, want %t: %s", got, set, stderr)
			}
		})
	}
}

// The way out of a refusal is the command that it names: set-password, also over a damaged hash.
func TestSetPasswordEndsTheRefusal(t *testing.T) {
	for name, stmts := range map[string][]string{
		"no hash":      {insertAccount, insertFingerprint(testAdminHash(t))},
		"damaged hash": {insertAccount, damagedHash},
	} {
		t.Run(name, func(t *testing.T) {
			serveEnvOf(t, checkDir(t, stmts...))
			if code := run([]string{"serve"}, io.Discard, io.Discard); code != 1 {
				t.Fatalf("exit code = %d, want 1", code)
			}
			var stderr strings.Builder
			if code := setPassword(nil, pipe(testAdminPassword+"\n"), io.Discard, &stderr); code != 0 {
				t.Fatalf("set-password = %d: %s", code, stderr.String())
			}
			addr, _, _ := startServe(t)
			login(t, "http://"+addr)
		})
	}
}
