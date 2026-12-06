package time_test

import (
	"archive/zip"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	domaintime "github.com/tilnp/cassetta/internal/domain/time"
)

func TestLoadZone(t *testing.T) {
	for _, name := range []string{
		"UTC", "Europe/Ljubljana", "America/Argentina/Buenos_Aires", "Etc/GMT+5", "Etc/GMT-14", "EST5EDT",
		"America/Port-au-Prince", "Asia/Kathmandu",
	} {
		loc, err := domaintime.LoadZone(name)
		if err != nil || loc.String() != name {
			t.Errorf("LoadZone(%q) = %v, %v", name, loc, err)
		}
	}
	// The process's zone, what only the host's zoneinfo holds or resolves, and non-canonical paths.
	for _, name := range []string{
		"", "Local", "localtime", "posixrules", "posix/Europe/Berlin", "right/Europe/Berlin", "Europe/./Ljubljana",
		"./UTC", "Europe//Ljubljana", "Europe/Ljubljana/", "/etc/localtime", "../UTC", "Europe/../UTC",
		"europe/ljubljana", "UTC ", " UTC", "Europe/Ljubljana\x00", "zone.tab", "Nowhere/City", "Europe\\Berlin",
	} {
		if loc, err := domaintime.LoadZone(name); !errors.Is(err, domaintime.ErrInvalidZone) || loc != nil {
			t.Errorf("LoadZone(%q) = %v, %v; want ErrInvalidZone", name, loc, err)
		}
	}
}

// TestLoadZoneAcceptsTZData: every zone of the toolchain's tz database passes the name rule.
func TestLoadZoneAcceptsTZData(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	if err != nil {
		t.Skipf("no go command: %v", err)
	}
	z, err := zip.OpenReader(filepath.Join(strings.TrimSpace(string(out)), "lib", "time", "zoneinfo.zip"))
	if err != nil {
		t.Skipf("no zoneinfo.zip in GOROOT: %v", err)
	}
	defer func() { _ = z.Close() }()
	if len(z.File) < 400 {
		t.Fatalf("zoneinfo.zip lists %d zones", len(z.File))
	}
	for _, f := range z.File {
		if _, err := domaintime.LoadZone(f.Name); err != nil {
			t.Errorf("LoadZone(%q): %v", f.Name, err)
		}
	}
}
