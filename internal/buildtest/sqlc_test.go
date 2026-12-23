package buildtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

// TestSQLCGeneratesEveryFile: every file in sqlcgen/ is one that sqlc generates from the queries there are. It neither
// compares nor deletes a file whose queries are gone. `make sqlc-check` runs this test on its SQLC_CONFIG.
func TestSQLCGeneratesEveryFile(t *testing.T) {
	config := os.Getenv("SQLC_CONFIG")
	if config == "" {
		config = filepath.Join("..", "persistence", "sqlite", "sqlc.yaml")
	}
	src, dst := filepath.Dir(config), t.TempDir()
	for _, dir := range []string{"migrations", "queries"} {
		if err := os.CopyFS(filepath.Join(dst, dir), os.DirFS(filepath.Join(src, dir))); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(config) //nolint:gosec // the repository's config, or a test's copy
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, dst, "sqlc.yaml", data)
	cmd := exec.CommandContext(t.Context(), "go", "tool", "-modfile=tools/go.mod", "sqlc", "-f", filepath.Join(dst, "sqlc.yaml"), "generate")
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sqlc generate: %v\n%s", err, out)
	}
	files, err := os.ReadDir(filepath.Join(src, "sqlcgen"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the generated code: %d files, %v", len(files), err)
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(dst, "sqlcgen", f.Name())); err != nil {
			t.Errorf("sqlcgen/%s is stale: sqlc doesn't generate it (%v). Delete it", f.Name(), err)
		}
	}
}

// rewrite returns a change that replaces every match of the pattern in the file.
func rewrite(pattern, with string) func(string) error {
	return func(path string) error {
		b, err := os.ReadFile(path) //nolint:gosec // in the test's temp dir
		if err != nil {
			return err
		}
		return os.WriteFile(path, regexp.MustCompile(pattern).ReplaceAll(b, []byte(with)), 0o600)
	}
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
		want   string // in the output; "": the check passes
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
		{"the queries commented out, their names left", rewrite(`(?m)^([^-\n])`, "-- $1"), orphan},
		{"names in sqlc's other form", rewrite(`(?m)^-- (name: .*)$`, "/* $1 */"), ""},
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
			if c.want == "" {
				if code != 0 {
					t.Errorf("sqlc-check with the same queries exited %d:\n%s", code, out)
				}
				return
			}
			if code == 0 || !strings.Contains(out, c.want) {
				t.Errorf("sqlc-check with stale code exited %d, want a failure that names %q:\n%s", code, c.want, out)
			}
		})
	}
}
