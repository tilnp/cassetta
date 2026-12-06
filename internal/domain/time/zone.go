package time

import (
	"errors"
	"time"
	_ "time/tzdata" // a fallback when the host has no zoneinfo (LoadLocation prefers the host's)
)

// ErrInvalidZone is a zone name that isn't a canonical IANA zone. It never quotes the name.
var ErrInvalidZone = errors.New("not an IANA timezone name")

// LoadZone loads the IANA zone of the timezone setting (ADR-0014). The name must be canonical: parts separated by
// '/', each an ASCII capital followed by ASCII letters, digits, '.', '_', '-' or '+', as every name in the tz
// database is. That rules out "" and "Local" (the process's zone, which ADR-0014 rules out), and what only the
// host's zoneinfo holds or resolves: "localtime", "posixrules", "posix/…", "right/…" (leap seconds) and paths
// such as "Europe/./Berlin". The timezone service, ingest, `cassetta check` and CASSETTA_TIMEZONE all load the zone
// through it, so they agree on which names are valid.
func LoadZone(name string) (*time.Location, error) {
	if name == "Local" || !canonicalZone(name) {
		return nil, ErrInvalidZone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, ErrInvalidZone
	}
	return loc, nil
}

func canonicalZone(name string) bool {
	start := true
	for i := range len(name) {
		c := name[i]
		switch {
		case start:
			if c < 'A' || c > 'Z' {
				return false
			}
			start = false
		case c == '/':
			start = true
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-', c == '+':
		default:
			return false
		}
	}
	return name != "" && !start
}
