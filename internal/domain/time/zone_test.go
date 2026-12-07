package time_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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

// TestLoadZoneAcceptsTZData: every zone of the embedded tz database passes the name rule and loads.
func TestLoadZoneAcceptsTZData(t *testing.T) {
	z, err := zip.NewReader(bytes.NewReader(domaintime.EmbeddedZoneinfo), int64(len(domaintime.EmbeddedZoneinfo)))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) < 400 {
		t.Fatalf("zoneinfo.zip lists %d zones", len(z.File))
	}
	for _, f := range z.File {
		if loc, err := domaintime.LoadZone(f.Name); err != nil || loc.String() != f.Name {
			t.Errorf("LoadZone(%q) = %v, %v", f.Name, loc, err)
		}
	}
}

// goroot is the toolchain's GOROOT, the one that builds and tests this module (go.mod's toolchain).
func goroot(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatalf("go env GOROOT: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// TestEmbeddedTZDataIsTheToolchains: the zone rules are the Go toolchain's tzdata (ADR-0014), byte for byte, and
// TZDataVersion names its release. A toolchain update fails this test until `make gen` copies the new data.
func TestEmbeddedTZDataIsTheToolchains(t *testing.T) {
	root := goroot(t)
	want, err := os.ReadFile(filepath.Join(root, "lib", "time", "zoneinfo.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(domaintime.EmbeddedZoneinfo, want) {
		t.Errorf("the embedded zoneinfo.zip differs from %s/lib/time/zoneinfo.zip: run make gen", root)
	}
	script, err := os.ReadFile(filepath.Join(root, "lib", "time", "update.bash"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^DATA=(\S+)$`).FindSubmatch(script)
	if m == nil {
		t.Fatal("no DATA= line in lib/time/update.bash")
	}
	if domaintime.TZDataVersion != string(m[1]) {
		t.Errorf("TZDataVersion = %q, the toolchain's tzdata is %q: run make gen", domaintime.TZDataVersion, m[1])
	}
}

// zoneinfoHelperEnv makes the test binary run as the helper of TestLoadZoneIgnoresHostZoneinfo.
const zoneinfoHelperEnv = "CASSETTA_TEST_ZONEINFO_HELPER"

// TestLoadZoneIgnoresHostZoneinfo is the regression test of the M3 review finding (ADR-0014): zone rules from the
// environment ($ZONEINFO, which LoadLocation prefers even over the system zoneinfo) must not change local_ts. A helper
// process runs with ZONEINFO naming a zip whose Europe/Ljubljana holds Tokyo's rules; time.LoadLocation there puts a
// January listen at +9 h, which proves the altered rules are in effect, and LoadZone + LocalTS must still give +1 h.
// A process reads ZONEINFO once, hence the helper process.
func TestLoadZoneIgnoresHostZoneinfo(t *testing.T) {
	const jan = 1767225600 // 2026-01-01T00:00:00Z
	if os.Getenv(zoneinfoHelperEnv) == "1" {
		host, err := time.LoadLocation("Europe/Ljubljana")
		if err != nil {
			t.Fatal(err)
		}
		if _, off := time.Unix(jan, 0).In(host).Zone(); off != 9*3600 {
			t.Fatalf("the altered rules are not in effect: time.LoadLocation's offset = %d", off)
		}
		loc, err := domaintime.LoadZone("Europe/Ljubljana")
		if err != nil {
			t.Fatal(err)
		}
		if got := domaintime.LocalTS(jan, loc) - jan; got != 3600 {
			t.Fatalf("LoadZone followed ZONEINFO: local_ts - listened_at = %d, want 3600", got)
		}
		return
	}
	tokyo := zoneData(t, "Asia/Tokyo")
	path := filepath.Join(t.TempDir(), "altered.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	entry, err := w.CreateHeader(&zip.FileHeader{Name: "Europe/Ljubljana", Method: zip.Store}) // ZONEINFO: uncompressed
	if err == nil {
		_, err = entry.Write(tokyo)
	}
	if err = errors.Join(err, w.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // re-runs this test binary as the helper
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestLoadZoneIgnoresHostZoneinfo$", "-test.count=1")
	cmd.Env = append(os.Environ(), zoneinfoHelperEnv+"=1", "ZONEINFO="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("helper: %v\n%s", err, out)
	}
}

// zoneData is a zone's TZif file from the embedded zip.
func zoneData(t *testing.T, name string) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(domaintime.EmbeddedZoneinfo), int64(len(domaintime.EmbeddedZoneinfo)))
	if err != nil {
		t.Fatal(err)
	}
	r, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
