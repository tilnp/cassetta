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
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // timezones must not depend on the image having a zoneinfo database
)

// Variable names.
const (
	VarDataDir        = "CASSETTA_DATA_DIR"
	VarListenAddr     = "CASSETTA_LISTEN_ADDR"
	VarTimezone       = "CASSETTA_TIMEZONE"
	VarTrustedProxies = "CASSETTA_TRUSTED_PROXIES"
	VarSecureCookies  = "CASSETTA_SECURE_COOKIES"
	VarLogLevel       = "CASSETTA_LOG_LEVEL"
)

// Vars lists every variable Load reads. CASSETTA_ADMIN_PASSWORD_HASH joins in M4.
var Vars = []string{VarDataDir, VarListenAddr, VarTimezone, VarTrustedProxies, VarSecureCookies, VarLogLevel}

// Config is the validated deployment configuration.
type Config struct {
	DataDir        string         // absolute, cleaned
	ListenAddr     string         // host:port
	Timezone       *time.Location // initial timezone; the admin's choice in the DB wins later (ADR-0014)
	TrustedProxies []netip.Prefix // proxies whose X-Forwarded-For is trusted
	SecureCookies  bool           // Secure cookies and HSTS
	LogLevel       slog.Level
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

// Load reads and validates every variable and returns all errors at once (joined).
func Load(src Source) (Config, error) {
	l := loader{src: src}
	c := Config{
		DataDir:        l.dataDir(),
		ListenAddr:     l.listenAddr(),
		Timezone:       l.timezone(),
		TrustedProxies: l.trustedProxies(),
		SecureCookies:  l.secureCookies(),
		LogLevel:       l.logLevel(),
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
	loc, err := time.LoadLocation(v)
	if err != nil || v == "Local" {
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
