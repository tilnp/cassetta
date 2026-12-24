package config_test

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/config"
)

// env is a fake environment plus a fake file system for the *_FILE variants.
type env struct {
	vars  map[string]string
	files map[string]string
}

func (e env) source() config.Source {
	return config.Source{
		Getenv: func(k string) (string, bool) { v, ok := e.vars[k]; return v, ok },
		ReadFile: func(p string) ([]byte, error) {
			if v, ok := e.files[p]; ok {
				return []byte(v), nil
			}
			return nil, fs.ErrNotExist
		},
	}
}

func load(t *testing.T, vars map[string]string) (config.Config, error) {
	t.Helper()
	return config.Load(env{vars: vars}.source())
}

func TestDefaults(t *testing.T) {
	c, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.DataDir != "/data" || c.ListenAddr != ":8080" || c.Timezone.String() != "UTC" ||
		len(c.TrustedProxies) != 0 || !c.SecureCookies || c.LogLevel != slog.LevelInfo || c.Contact != "" {
		t.Fatalf("defaults = %+v", c)
	}
}

func TestEmptyValueMeansDefault(t *testing.T) {
	vars := map[string]string{}
	for _, v := range config.Vars {
		vars[v] = ""
	}
	c, err := load(t, vars)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.DataDir != "/data" || !c.SecureCookies {
		t.Fatalf("got %+v, want defaults", c)
	}
}

func TestValidValues(t *testing.T) {
	c, err := load(t, map[string]string{
		"CASSETTA_DATA_DIR":        "/srv/cassetta/",
		"CASSETTA_LISTEN_ADDR":     "127.0.0.1:9000",
		"CASSETTA_TIMEZONE":        "Asia/Kathmandu",
		"CASSETTA_TRUSTED_PROXIES": "10.0.0.0/8, 192.168.1.7/32,fd00::/8",
		"CASSETTA_SECURE_COOKIES":  "false",
		"CASSETTA_LOG_LEVEL":       "debug",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.168.1.7/32"), netip.MustParsePrefix("fd00::/8"),
	}
	switch {
	case c.DataDir != "/srv/cassetta":
		t.Errorf("DataDir = %q", c.DataDir)
	case c.ListenAddr != "127.0.0.1:9000":
		t.Errorf("ListenAddr = %q", c.ListenAddr)
	case c.Timezone.String() != "Asia/Kathmandu":
		t.Errorf("Timezone = %v", c.Timezone)
	case !slices.Equal(c.TrustedProxies, want):
		t.Errorf("TrustedProxies = %v", c.TrustedProxies)
	case c.SecureCookies:
		t.Errorf("SecureCookies = true")
	case c.LogLevel != slog.LevelDebug:
		t.Errorf("LogLevel = %v", c.LogLevel)
	}
}

func TestEachLogLevel(t *testing.T) {
	for in, want := range map[string]slog.Level{
		"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError,
	} {
		c, err := load(t, map[string]string{"CASSETTA_LOG_LEVEL": in})
		if err != nil || c.LogLevel != want {
			t.Errorf("%s: level %v, err %v", in, c.LogLevel, err)
		}
	}
}

// secret is a value that must never appear in an error message.
const secret = "s3cr3t-Value-42"

func TestInvalidValuesNameTheVariableNotTheValue(t *testing.T) {
	cases := map[string]string{
		"CASSETTA_DATA_DIR":        "relative/" + secret,
		"CASSETTA_LISTEN_ADDR":     secret,
		"CASSETTA_TIMEZONE":        "Mars/" + secret,
		"CASSETTA_TRUSTED_PROXIES": "10.0.0.0/8," + secret,
		"CASSETTA_SECURE_COOKIES":  secret,
		"CASSETTA_LOG_LEVEL":       secret,
		"CASSETTA_CONTACT":         secret,
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, map[string]string{name: value})
			assertVarError(t, err, name)
		})
	}
}

func TestMoreInvalidValues(t *testing.T) {
	cases := []struct{ name, value string }{
		{"CASSETTA_LISTEN_ADDR", "localhost"},        // no port
		{"CASSETTA_LISTEN_ADDR", ":99999"},           // port out of range
		{"CASSETTA_LISTEN_ADDR", ":http"},            // named port
		{"CASSETTA_TIMEZONE", "Local"},               // depends on the machine
		{"CASSETTA_TIMEZONE", "localtime"},           // the host's /etc/localtime
		{"CASSETTA_TIMEZONE", "Europe/./Ljubljana"},  // only a file path resolves it
		{"CASSETTA_TRUSTED_PROXIES", "10.0.0.0/8,,"}, // empty entry
		{"CASSETTA_TRUSTED_PROXIES", "10.0.0.1"},     // not a CIDR
		{"CASSETTA_TRUSTED_PROXIES", "10.0.0.1/8"},   // host bits set
		{"CASSETTA_SECURE_COOKIES", "1"},             // only true/false
		{"CASSETTA_LOG_LEVEL", "INFO"},               // lower case only
		{"CASSETTA_DATA_DIR", "./data"},              // relative
		{"CASSETTA_DATA_DIR", "/srv/a%41b"},          // '%' (a SQLite URI would decode it)
		{"CASSETTA_DATA_DIR", "/srv/a?mode=memory"},  // '?' (starts a DSN query)
		{"CASSETTA_DATA_DIR", "/srv/a#b"},            // '#' (a URI fragment)
	}
	for _, tc := range cases {
		t.Run(tc.name+"="+tc.value, func(t *testing.T) {
			_, err := load(t, map[string]string{tc.name: tc.value})
			assertVarError(t, err, tc.name)
		})
	}
}

// An IPv4-mapped IPv6 prefix would never match: client addresses are compared unmapped (ADR-0015). It is refused, with
// the entry's number and how to write it, never the value; other IPv6 prefixes stay valid.
func TestIPv4MappedTrustedProxiesAreRefused(t *testing.T) {
	const name = "CASSETTA_TRUSTED_PROXIES"
	for value, entry := range map[string]string{
		"::ffff:172.16.0.0/108":                 "entry 1 ",
		"::ffff:0:0/96":                         "entry 1 ",
		"::FFFF:ac10:0/108":                     "entry 1 ",
		"0:0:0:0:0:ffff:172.16.5.4/128":         "entry 1 ",
		"192.168.1.7/32, ::ffff:172.16.0.0/108": "entry 2 ",
	} {
		_, err := load(t, map[string]string{name: value})
		assertVarError(t, err, name)
		if err == nil || !strings.Contains(err.Error(), entry) || !strings.Contains(err.Error(), "IPv4 form") ||
			strings.Contains(err.Error(), "172.16") {
			t.Errorf("%s: got %v, want %q and the IPv4 form, without the value", value, err, entry)
		}
	}
	e := env{vars: map[string]string{name + "_FILE": "/x"}, files: map[string]string{"/x": "::ffff:172.16.0.0/108\n"}}
	_, err := config.Load(e.source())
	assertVarError(t, err, name+"_FILE")
	c, err := load(t, map[string]string{name: "fd00::/8,::/0,172.16.0.0/12"})
	if err != nil || len(c.TrustedProxies) != 3 {
		t.Fatalf("got %v, %v; want the three prefixes", c.TrustedProxies, err)
	}
}

// CASSETTA_CONTACT goes into the User-Agent sent to ListenBrainz (question 26): an email address or an http(s) URL,
// kept as given.
func TestContact(t *testing.T) {
	for _, v := range []string{
		"ops@example.org", "first.last+lb@sub.example.org", "https://example.org/cassetta", "http://example.org",
		"https://example.org:8443/a?b=c",
	} {
		c, err := load(t, map[string]string{"CASSETTA_CONTACT": v})
		if err != nil || c.Contact != v {
			t.Errorf("%q: contact %q, %v", v, c.Contact, err)
		}
	}
}

// A contact that isn't an email address or an http(s) URL, or that would break the User-Agent's comment (spaces,
// parentheses, a backslash, control or non-ASCII characters), stops the startup, naming only the variable.
func TestInvalidContact(t *testing.T) {
	for _, v := range []string{
		"ops",                          // neither
		"ops@",                         // no domain
		"@example.org",                 // no local part
		"Ops <ops@example.org>",        // a display name
		"ops@example.org (me)",         // a comment
		"ftp://example.org",            // another scheme
		"mailto:ops@example.org",       // a URL, but not http(s)
		"https://",                     // no host
		"https://:443",                 // a port, no host
		"http://:80/me",                // likewise
		"https:example.org",            // opaque
		"https://user:pw@example.org",  // userinfo: a secret in every request
		"https://example.org/a b",      // a space
		"https://example.org/(x)",      // a parenthesis ends the comment
		"https://example.org/a\\b",     // a backslash quotes in a comment
		"ops@example.org\r\nX-Evil: 1", // header injection
		"ops@exämple.org",              // non-ASCII
		"https://example.org/" + strings.Repeat("a", 300), // too long
	} {
		_, err := load(t, map[string]string{"CASSETTA_CONTACT": v})
		assertVarError(t, err, "CASSETTA_CONTACT")
		if err != nil && strings.Contains(err.Error(), v) {
			t.Errorf("%q: the error quotes the value: %v", v, err)
		}
	}
}

func TestAllErrorsAreReported(t *testing.T) {
	_, err := load(t, map[string]string{"CASSETTA_LOG_LEVEL": "x", "CASSETTA_SECURE_COOKIES": "y"})
	for _, name := range []string{"CASSETTA_LOG_LEVEL", "CASSETTA_SECURE_COOKIES"} {
		assertVarError(t, err, name)
	}
}

func assertVarError(t *testing.T, err error, name string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Load succeeded, want an error for %s", name)
	}
	var found bool
	for _, e := range flatten(err) {
		var ve *config.VarError
		if errors.As(e, &ve) && ve.Var == name {
			found = true
		}
	}
	if !found {
		t.Errorf("error %q does not report %s", err, name)
	}
	if !strings.Contains(err.Error(), name) {
		t.Errorf("message %q does not name %s", err, name)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("message %q leaks the value", err)
	}
}

func flatten(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}

func TestFileVariant(t *testing.T) {
	e := env{
		vars:  map[string]string{"CASSETTA_TIMEZONE_FILE": "/run/secrets/tz"},
		files: map[string]string{"/run/secrets/tz": "Europe/Ljubljana\n"},
	}
	c, err := config.Load(e.source())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Timezone.String() != "Europe/Ljubljana" {
		t.Fatalf("Timezone = %v, want the file's value without the newline", c.Timezone)
	}
}

func TestFileVariantErrors(t *testing.T) {
	t.Run("both set", func(t *testing.T) {
		e := env{
			vars:  map[string]string{"CASSETTA_LOG_LEVEL": "info", "CASSETTA_LOG_LEVEL_FILE": "/x"},
			files: map[string]string{"/x": "debug"},
		}
		_, err := config.Load(e.source())
		assertVarError(t, err, "CASSETTA_LOG_LEVEL")
	})
	t.Run("unreadable file", func(t *testing.T) {
		e := env{vars: map[string]string{"CASSETTA_LOG_LEVEL_FILE": "/" + secret}}
		_, err := config.Load(e.source())
		assertVarError(t, err, "CASSETTA_LOG_LEVEL_FILE")
	})
	t.Run("invalid value in the file", func(t *testing.T) {
		e := env{
			vars:  map[string]string{"CASSETTA_LOG_LEVEL_FILE": "/x"},
			files: map[string]string{"/x": secret},
		}
		_, err := config.Load(e.source())
		assertVarError(t, err, "CASSETTA_LOG_LEVEL_FILE")
	})
}

func TestOSSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "level")
	if err := os.WriteFile(path, []byte("warn"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CASSETTA_LOG_LEVEL_FILE", path)
	c, err := config.Load(config.OSSource())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.LogLevel != slog.LevelWarn {
		t.Fatalf("LogLevel = %v, want warn", c.LogLevel)
	}
}

// TestEveryVariableIsDocumented keeps .env.example and the table in docs/deploy.md in step with what Load reads (ADR-0024).
func TestEveryVariableIsDocumented(t *testing.T) {
	example := readRepoFile(t, ".env.example")
	guide := readRepoFile(t, filepath.Join("docs", "deploy.md"))
	for _, v := range config.Vars {
		if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(v) + `=`).MatchString(example) {
			t.Errorf("%s is missing from .env.example", v)
		}
		if !regexp.MustCompile(`(?m)^\| ` + "`" + regexp.QuoteMeta(v) + "`" + ` \|`).MatchString(guide) {
			t.Errorf("%s is missing from the settings table in docs/deploy.md", v)
		}
	}
}

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// testHash is a valid argon2id hash (cheapest accepted parameters) of testPassword.
const (
	testPassword = "correct horse battery staple"
	testHash     = "$argon2id$v=19$m=19456,t=1,p=1$c29tZXNhbHRzb21lc2FsdA$1F7f/avlE9WK1V5wroSxctBH4y0DAXPGmaVXtxYaaQ4"
)

func TestAdminPasswordHash(t *testing.T) {
	c, err := load(t, map[string]string{"CASSETTA_ADMIN_PASSWORD_HASH": testHash})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.AdminPasswordHash == nil || !c.AdminPasswordHash.Verify(testPassword) {
		t.Fatal("the configured hash doesn't verify its password")
	}
	if strings.Contains(fmt.Sprintf("%v %+v %#v", c, c, c), "c29tZXNhbHRzb21lc2FsdA") {
		t.Fatal("formatting the Config shows the hash")
	}
}

func TestAdminPasswordHashFromAFile(t *testing.T) {
	e := env{
		vars:  map[string]string{"CASSETTA_ADMIN_PASSWORD_HASH_FILE": "/run/secrets/admin"},
		files: map[string]string{"/run/secrets/admin": testHash + "\n"},
	}
	c, err := config.LoadServe(e.source())
	if err != nil {
		t.Fatalf("LoadServe: %v", err)
	}
	if c.AdminPasswordHash == nil || !c.AdminPasswordHash.Verify(testPassword) {
		t.Fatal("the hash from the file doesn't verify its password")
	}
}

// A hash that isn't one names the variable and the reason, never the value. Compose's interpolation turns
// "$argon2id$v=19$m=…" into "=19=…", so the message points at it.
func TestInvalidAdminPasswordHash(t *testing.T) {
	for name, value := range map[string]string{
		"not a hash":        secret,
		"bcrypt":            "$2b$12$" + secret,
		"weak parameters":   strings.Replace(testHash, "m=19456", "m=1024", 1),
		"compose mangled":   "=19=19456,t=1,p=1" + secret,
		"trailing space":    testHash + " ",
		"secret inside":     "$argon2id$v=19$m=19456,t=1,p=1$" + secret + "$" + secret,
		"plain password":    testPassword,
		"argon2i, not id":   strings.Replace(testHash, "argon2id", "argon2i", 1),
		"version 16":        strings.Replace(testHash, "v=19", "v=16", 1),
		"key not base64":    testHash + "!",
		"from serve's view": strings.TrimPrefix(testHash, "$"),
	} {
		t.Run(name, func(t *testing.T) {
			for _, loadFn := range []func(config.Source) (config.Config, error){config.Load, config.LoadServe} {
				_, err := loadFn(env{vars: map[string]string{"CASSETTA_ADMIN_PASSWORD_HASH": value}}.source())
				assertVarError(t, err, "CASSETTA_ADMIN_PASSWORD_HASH")
				if strings.Contains(err.Error(), testPassword) || strings.Contains(err.Error(), "c29tZXNhbHRz") {
					t.Fatalf("message %q leaks the value", err)
				}
				if !strings.Contains(err.Error(), "cassetta hash-password") || !strings.Contains(err.Error(), "$$") {
					t.Errorf("message %q doesn't say how to make one or how to escape it", err)
				}
			}
		})
	}
}

// serve needs the hash; the other commands (check, healthcheck) don't.
func TestLoadServeRequiresTheAdminPasswordHash(t *testing.T) {
	if _, err := load(t, nil); err != nil {
		t.Fatalf("Load without the hash: %v", err)
	}
	_, err := config.LoadServe(env{}.source())
	assertVarError(t, err, "CASSETTA_ADMIN_PASSWORD_HASH")
	if !strings.Contains(err.Error(), "required") || !strings.Contains(err.Error(), "cassetta hash-password") {
		t.Fatalf("message %q, want it required and how to make one", err)
	}
	// All errors at once: an invalid variable and the missing hash.
	_, err = config.LoadServe(env{vars: map[string]string{"CASSETTA_LOG_LEVEL": "x"}}.source())
	assertVarError(t, err, "CASSETTA_LOG_LEVEL")
	assertVarError(t, err, "CASSETTA_ADMIN_PASSWORD_HASH")
}

// An unreadable hash file, or the hash set both ways, is reported once, as that: not also as missing.
func TestAdminHashFileErrorIsNotAlsoRequired(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"an unreadable file": {"CASSETTA_ADMIN_PASSWORD_HASH_FILE": "/run/secrets/missing"},
		"set both ways": {
			"CASSETTA_ADMIN_PASSWORD_HASH": "x", "CASSETTA_ADMIN_PASSWORD_HASH_FILE": "/run/secrets/admin",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := config.LoadServe(env{vars: vars}.source())
			if err == nil {
				t.Fatal("LoadServe succeeded")
			}
			if n := len(flatten(err)); n != 1 || strings.Contains(err.Error(), "required") {
				t.Fatalf("%d errors %q, want only the file's", n, err)
			}
		})
	}
}
