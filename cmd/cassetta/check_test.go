package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/check"
	"github.com/tilnp/cassetta/internal/services/timezone"
)

// checkDir is a data directory with a database as serve's start leaves it (migrated, seeded, the zone's rules
// stored); stmts run on it first.
func checkDir(t *testing.T, stmts ...string) string {
	t.Helper()
	dir := t.TempDir()
	db, err := openDB(t.Context(), dir, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tz := timezone.NewService(sqlite.NewStore(db, sqlite.EmbeddedMigrations()), joblock.New(dir), slog.New(slog.DiscardHandler))
	if _, err := tz.EnsureRules(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, q := range stmts {
		if _, err := db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return dir
}

func runCheck(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	var out, errOut bytes.Buffer
	code = run(append([]string{"check"}, args...), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCheckCleanDatabase(t *testing.T) {
	code, out, errOut := runCheck(t, checkDir(t))
	if code != 0 || !strings.Contains(out, "ok") || errOut != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// TestCheckReportsStaleRules: rules other than the binary's say how to repair them (ADR-0014).
func TestCheckReportsStaleRules(t *testing.T) {
	code, out, _ := runCheck(t, checkDir(t, "DELETE FROM settings WHERE key = 'timezone_rules'"))
	if code != 1 || !strings.Contains(out, "timezone_rules: broken (start `cassetta serve` of this version once") {
		t.Fatalf("exit %d, stdout %q: want the violation and the repair", code, out)
	}
}

// TestCheckReportsBadTimezone: a timezone setting that isn't a zone says how to repair it.
func TestCheckReportsBadTimezone(t *testing.T) {
	code, out, _ := runCheck(t, checkDir(t, `UPDATE settings SET value = '"Mars/Olympus_Mons"' WHERE key = 'timezone'`))
	if code != 1 || !strings.Contains(out, "timezone_setting: broken (set an IANA zone") || strings.Contains(out, "Mars") {
		t.Fatalf("exit %d, stdout %q: want the violation and the repair, not the value", code, out)
	}
}

// TestCheckReportsViolations: invariant names, counts and ids, never a stored name.
func TestCheckReportsViolations(t *testing.T) {
	var artists []string
	for i := 1; i <= 25; i++ {
		artists = append(artists, "("+strconv.Itoa(i)+", 'Secret Name', 0)")
	}
	dir := checkDir(t, "INSERT INTO artists (id, name, created_at) VALUES "+strings.Join(artists, ", "))
	code, out, _ := runCheck(t, dir)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(out, "orphan_artist: 25 rows: 1, 2, 3") || !strings.Contains(out, "and 5 more") {
		t.Fatalf("stdout %q: want the invariant, the count and the first ids", out)
	}
	if strings.Contains(out, "Secret") {
		t.Fatalf("stdout %q names a stored value", out)
	}
}

// TestCheckRefusesAnUnmigratedDatabase: check reads only; it never migrates or creates a database.
func TestCheckRefusesAnUnmigratedDatabase(t *testing.T) {
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.ExecContext(t.Context(), "CREATE TABLE x (y)"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	code, _, errOut := runCheck(t, dir)
	if code != 1 || !strings.Contains(errOut, "migrat") || !strings.Contains(errOut, "cassetta serve") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	empty := t.TempDir()
	if code, _, errOut := runCheck(t, empty); code != 1 || !strings.Contains(errOut, "no database") {
		t.Fatalf("no database: exit %d, stderr %q", code, errOut)
	}
	if entries, _ := os.ReadDir(empty); len(entries) != 0 {
		t.Fatalf("check created %d files in an empty data directory", len(entries))
	}
}

// TestCheckRefusesANewerDatabase (review): a database migrated by a newer binary (an image rolled back) is that
// binary's to check; serving this version wouldn't migrate it back.
func TestCheckRefusesANewerDatabase(t *testing.T) {
	dir := checkDir(t, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, 1)")
	code, _, errOut := runCheck(t, dir)
	if code != 1 || !strings.Contains(errOut, "newer") || strings.Contains(errOut, "serve") {
		t.Fatalf("exit %d, stderr %q: want the newer version named, not serve", code, errOut)
	}
}

func TestCheckUsage(t *testing.T) {
	if code, _, errOut := runCheck(t, t.TempDir(), "extra"); code != 2 || !strings.Contains(errOut, "usage") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	t.Setenv("CASSETTA_LOG_LEVEL", "loud")
	if code, _, errOut := runCheck(t, t.TempDir()); code != 1 || !strings.Contains(errOut, "configuration") {
		t.Fatalf("invalid configuration: exit %d, stderr %q", code, errOut)
	}
}

func TestCheckReport(t *testing.T) {
	for v, want := range map[*check.Violation]string{
		{Invariant: "local_ts", IDs: []int64{7}}:        "local_ts: 1 row: 7",
		{Invariant: "orphan_track", IDs: []int64{1, 2}}: "orphan_track: 2 rows: 1, 2",
		{Invariant: "settings_x", IDs: []int64{}}:       "settings_x: broken", // a setting without a repair hint
	} {
		if got := report(*v); got != want {
			t.Errorf("report = %q, want %q", got, want)
		}
	}
}
