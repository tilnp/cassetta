// Package config reads the deployment configuration from CASSETTA_* environment variables (ADR-0024). Each
// variable also accepts a *_FILE variant naming a file that holds the value (Docker secrets). Errors name the
// variable and the rule, never the value.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/tilnp/cassetta/internal/domain/password"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
)

// Variable names.
const (
	VarAdminPasswordHash = "CASSETTA_ADMIN_PASSWORD_HASH" //nolint:gosec // a variable name, not a credential
	VarDataDir           = "CASSETTA_DATA_DIR"
	VarListenAddr        = "CASSETTA_LISTEN_ADDR"
	VarTimezone          = "CASSETTA_TIMEZONE"
	VarTrustedProxies    = "CASSETTA_TRUSTED_PROXIES"
	VarSecureCookies     = "CASSETTA_SECURE_COOKIES"
	VarLogLevel          = "CASSETTA_LOG_LEVEL"
	VarContact           = "CASSETTA_CONTACT"
)

// Vars lists every variable Load reads.
var Vars = []string{
	VarAdminPasswordHash, VarDataDir, VarListenAddr, VarTimezone, VarTrustedProxies, VarSecureCookies, VarLogLevel,
	VarContact,
}

// Config is the validated deployment configuration.
type Config struct {
	// AdminPasswordHash is the admin's argon2id hash (ADR-0015); nil when unset, which only LoadServe refuses. It
	// never formats or logs itself.
	AdminPasswordHash *password.Hash
	DataDir           string         // absolute, cleaned
	ListenAddr        string         // host:port
	Timezone          *time.Location // initial timezone; the admin's choice in the DB wins later (ADR-0014)
	TrustedProxies    []netip.Prefix // proxies whose X-Forwarded-For is trusted
	SecureCookies     bool           // Secure cookies and HSTS
	LogLevel          slog.Level
	// Contact is the operator's email address or http(s) URL for ListenBrainz's User-Agent (ADR-0017); "" when
	// unset. It is never logged.
	Contact string
}

// Source is where Load reads from: the environment and the file system (for *_FILE).
type Source struct {
	Getenv   func(string) (string, bool)
	ReadFile func(string) ([]byte, error)
}

// OSSource reads the process environment and the real file system.
func OSSource() Source { return Source{Getenv: os.LookupEnv, ReadFile: os.ReadFile} }

// VarError is one invalid variable. Its message never contains the value.
type VarError struct {
	Var  string // the variable that was read (the *_FILE name when the value came from a file)
	Rule string
}

func (e *VarError) Error() string { return e.Var + ": " + e.Rule }

// Load reads and validates every variable that is set and returns all errors at once (joined). The commands that
// don't serve (check, healthcheck) use it: they need no admin password.
func Load(src Source) (Config, error) { return load(src, false) }

// LoadServe is Load for serve, which also requires CASSETTA_ADMIN_PASSWORD_HASH: without it nobody could sign in.
func LoadServe(src Source) (Config, error) { return load(src, true) }

func load(src Source, serve bool) (Config, error) {
	l := loader{src: src}
	c := Config{
		AdminPasswordHash: l.adminPasswordHash(serve),
		DataDir:           l.dataDir(),
		ListenAddr:        l.listenAddr(),
		Timezone:          l.timezone(),
		TrustedProxies:    l.trustedProxies(),
		SecureCookies:     l.secureCookies(),
		LogLevel:          l.logLevel(),
		Contact:           l.contact(),
	}
	if len(l.errs) > 0 {
		return Config{}, errors.Join(l.errs...)
	}
	return c, nil
}

type loader struct {
	src  Source
	errs []error
}

func (l *loader) fail(name, rule string) { l.errs = append(l.errs, &VarError{Var: name, Rule: rule}) }

// get returns the raw value and the name it came from (name or name_FILE). Empty means unset.
func (l *loader) get(name string) (value, from string, ok bool) {
	v, _ := l.src.Getenv(name)
	path, _ := l.src.Getenv(name + "_FILE")
	switch {
	case v != "" && path != "":
		l.fail(name, "set both directly and as "+name+"_FILE")
		return "", name, false
	case path != "":
		b, err := l.src.ReadFile(path)
		if err != nil {
			l.fail(name+"_FILE", "the file cannot be read")
			return "", name + "_FILE", false
		}
		v = string(bytes.TrimRight(b, "\r\n"))
		return v, name + "_FILE", v != ""
	default:
		return v, name, v != ""
	}
}

// hashHelp says how to make a hash and how to keep a deployment tool from expanding its '$' signs.
const hashHelp = "generate it with `cassetta hash-password`; in Docker Compose write each $ as $$, " +
	"or put it in a file named by " + VarAdminPasswordHash + "_FILE"

func (l *loader) adminPasswordHash(required bool) *password.Hash {
	before := len(l.errs)
	v, from, ok := l.get(VarAdminPasswordHash)
	if !ok {
		if required && len(l.errs) == before { // unset, not unreadable or set twice (get reported those)
			l.fail(from, "required: the argon2id hash of the admin password; "+hashHelp)
		}
		return nil
	}
	h, err := password.Parse(v)
	if err != nil {
		var pe *password.ParseError
		reason := "not an argon2id hash"
		if errors.As(err, &pe) {
			reason = pe.Reason // fixed text, never the value
		}
		l.fail(from, "must be an argon2id hash ("+reason+"); "+hashHelp)
		return nil
	}
	return &h
}

func (l *loader) dataDir() string {
	v, from, ok := l.get(VarDataDir)
	if !ok {
		return "/data"
	}
	if !filepath.IsAbs(v) {
		l.fail(from, "must be an absolute path")
		return ""
	}
	// The database path is passed to SQLite in a DSN, where these characters would change which file opens.
	if strings.ContainsAny(v, "%?#") {
		l.fail(from, "must not contain '%', '?' or '#'")
		return ""
	}
	return filepath.Clean(v)
}

func (l *loader) listenAddr() string {
	v, from, ok := l.get(VarListenAddr)
	if !ok {
		return ":8080"
	}
	_, port, err := net.SplitHostPort(v)
	if err != nil {
		l.fail(from, "must be host:port")
		return ""
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n > 65535 {
		l.fail(from, "the port must be a number from 0 to 65535")
		return ""
	}
	return v
}

func (l *loader) timezone() *time.Location {
	v, from, ok := l.get(VarTimezone)
	if !ok {
		return time.UTC
	}
	loc, err := domaintime.LoadZone(v)
	if err != nil {
		l.fail(from, "must be an IANA timezone name such as Europe/Ljubljana")
		return nil
	}
	return loc
}

func (l *loader) trustedProxies() []netip.Prefix {
	v, from, ok := l.get(VarTrustedProxies)
	if !ok {
		return nil
	}
	var out []netip.Prefix
	for i, part := range strings.Split(v, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(part))
		if err != nil || p != p.Masked() {
			l.fail(from, fmt.Sprintf("entry %d must be a CIDR such as 10.0.0.0/8 (no host bits set)", i+1))
			return nil
		}
		if p.Addr().Is4In6() { // it would match nothing: client addresses are compared unmapped (ADR-0015)
			l.fail(from, fmt.Sprintf("entry %d is an IPv4-mapped IPv6 prefix: write its IPv4 form, 10.0.0.0/8 instead of "+
				"::ffff:10.0.0.0/104", i+1))
			return nil
		}
		out = append(out, p)
	}
	return out
}

func (l *loader) secureCookies() bool {
	v, from, ok := l.get(VarSecureCookies)
	switch {
	case !ok, v == "true":
		return true
	case v == "false":
		return false
	default:
		l.fail(from, "must be true or false")
		return true
	}
}

func (l *loader) logLevel() slog.Level {
	v, from, ok := l.get(VarLogLevel)
	if !ok {
		return slog.LevelInfo
	}
	switch v {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		l.fail(from, "must be debug, info, warn or error")
		return slog.LevelInfo
	}
}

// maxContact bounds CASSETTA_CONTACT: an email address is at most 254 characters (RFC 5321), a URL here no longer.
const maxContact = 254

// contact is the operator's contact for the User-Agent sent to ListenBrainz (question 26): an email address
// (addr-spec only) or an http(s) URL with a host and no userinfo. It goes into a header comment, so only printable
// ASCII without spaces, parentheses or a backslash.
func (l *loader) contact() string {
	v, from, ok := l.get(VarContact)
	if !ok {
		return ""
	}
	const rule = "must be an email address or an http(s) URL, at most 254 printable ASCII characters without " +
		"spaces, parentheses or backslashes"
	if len(v) > maxContact || strings.ContainsFunc(v, func(r rune) bool {
		return r <= ' ' || r >= 0x7f || r == '(' || r == ')' || r == '\\'
	}) || !isEmail(v) && !isWebURL(v) {
		l.fail(from, rule)
		return ""
	}
	return v
}

// isEmail is a bare address: local@domain, no display name or comment.
func isEmail(v string) bool {
	a, err := mail.ParseAddress(v)
	return err == nil && a.Name == "" && a.Address == v && strings.Count(v, "@") == 1
}

// isWebURL is an absolute http or https URL with a host (not only a port) and no userinfo.
func isWebURL(v string) bool {
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Opaque == "" && u.Hostname() != "" &&
		u.User == nil
}
