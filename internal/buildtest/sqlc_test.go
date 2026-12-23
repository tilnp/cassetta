package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// TestSQLCCheckFailsWhenStale: `make sqlc-check` passes on the committed code and fails when a query changed without
// `make gen`, also when that leaves a generated file without its queries: such a file still compiles. The message names
// what is stale.
func TestSQLCCheckFailsWhenStale(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	const orphan = "sqlcgen/settings.sql.go is stale"
	for _, c := range []struct {
		name   string
		change func(query string) error
		want   string // in the output
	}{
		{"a query added", func(query string) error {
			b, err := os.ReadFile(query) //nolint:gosec // in the test's temp dir
			if err != nil {
				return err
			}
			return os.WriteFile(query, append(b, "\n-- name: SettingKeys :many\nSELECT key FROM settings;\n"...), 0o600)
		}, "SettingKeys"},
		{"a query file renamed away", func(query string) error { return os.Rename(query, query+".old") }, orphan},
		{"a query file emptied", func(query string) error { return os.WriteFile(query, nil, 0o600) }, orphan},
	} {
		t.Run(c.name, func(t *testing.T) {
			config := sqlcFixture(t)
			if out, code := makeIn(t, "web", "SQLC_CONFIG="+config, "sqlc-check"); code != 0 {
				t.Fatalf("sqlc-check on the committed code exited %d:\n%s", code, out)
			}
			if err := c.change(filepath.Join(filepath.Dir(config), "queries", "settings.sql")); err != nil {
				t.Fatal(err)
			}
			out, code := makeIn(t, "web", "SQLC_CONFIG="+config, "sqlc-check")
			if code == 0 || !strings.Contains(out, c.want) {
				t.Errorf("sqlc-check with stale code exited %d, want a failure that names %q:\n%s", code, c.want, out)
			}
		})
	}
}
