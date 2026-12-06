package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// sqlcFixture copies the sqlc config, the migrations, the queries and the generated code into a temp directory and
// returns the copied config's path.
func sqlcFixture(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs("../persistence/sqlite")
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dst, "sqlc.yaml")
}

// TestSQLCCheckFailsWhenStale: `make sqlc-check` passes on the committed code and fails when a query changed
// without `make gen`.
func TestSQLCCheckFailsWhenStale(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	config := sqlcFixture(t)
	if out, code := makeIn(t, "web", "SQLC_CONFIG="+config, "sqlc-check"); code != 0 {
		t.Fatalf("sqlc-check on the committed code exited %d:\n%s", code, out)
	}
	query := filepath.Join(filepath.Dir(config), "queries", "settings.sql")
	b, err := os.ReadFile(query)
	if err != nil {
		t.Fatal(err)
	}
	stale := append(b, []byte("\n-- name: SettingKeys :many\nSELECT key FROM settings;\n")...)
	if err := os.WriteFile(query, stale, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := makeIn(t, "web", "SQLC_CONFIG="+config, "sqlc-check"); code == 0 {
		t.Fatalf("sqlc-check passed with a stale query:\n%s", out)
	}
}
