package time

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"io"
	"sync"
	"time"
)

// zoneinfoZip is a byte-identical copy of the Go toolchain's lib/time/zoneinfo.zip (`make tzdata`), release
// TZDataVersion. Zones load only from it (ADR-0014): time.LoadLocation prefers $ZONEINFO and the system zoneinfo, so
// the host's tzdata could change local_ts, and time/tzdata offers its copy to no public API.
//
//go:embed zoneinfo.zip
var zoneinfoZip []byte

// maxZoneFile bounds one zone file; the largest in the tz database is under 4 KB.
const maxZoneFile = 64 << 10

// zoneFiles indexes the embedded zip by zone name. The data is built into the binary and tested, so a zip that
// doesn't open is a broken build.
var zoneFiles = sync.OnceValue(func() map[string]*zip.File {
	z, err := zip.NewReader(bytes.NewReader(zoneinfoZip), int64(len(zoneinfoZip)))
	if err != nil {
		panic("domain/time: the embedded zoneinfo.zip: " + err.Error())
	}
	files := make(map[string]*zip.File, len(z.File))
	for _, f := range z.File {
		files[f.Name] = f
	}
	return files
})

// zoneData is the TZif file of the zone name in the embedded tz database.
func zoneData(name string) ([]byte, error) {
	f, ok := zoneFiles()[name]
	if !ok || f.UncompressedSize64 > maxZoneFile {
		return nil, ErrInvalidZone
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(io.LimitReader(r, maxZoneFile))
}

// ErrInvalidZone is a zone name that isn't a canonical IANA zone. It never quotes the name.
var ErrInvalidZone = errors.New("not an IANA timezone name")

// LoadZone loads the IANA zone of the timezone setting (ADR-0014). The name must be canonical: parts separated by
// '/', each an ASCII capital followed by ASCII letters, digits, '.', '_', '-' or '+', as every name in the tz
// database is. That rules out "" and "Local" (the process's zone, which ADR-0014 rules out), and what only the
// host's zoneinfo holds or resolves: "localtime", "posixrules", "posix/…", "right/…" (leap seconds) and paths
// such as "Europe/./Berlin". The timezone service, ingest, `cassetta check` and CASSETTA_TIMEZONE all load the zone
// through it, so they agree on which names are valid. The rules come only from the embedded tz database
// (TZDataVersion), never from $ZONEINFO or the system's zoneinfo.
func LoadZone(name string) (*time.Location, error) {
	if name == "Local" || !canonicalZone(name) {
		return nil, ErrInvalidZone
	}
	data, err := zoneData(name)
	if err != nil {
		return nil, ErrInvalidZone
	}
	loc, err := time.LoadLocationFromTZData(name, data)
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
