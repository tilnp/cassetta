package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// dump is every row of every table and the schema itself, read after the server has stopped.
func dump(t *testing.T, dir string) string {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tables := []string{"sqlite_schema"}
	tables = append(tables, column(t, db, "SELECT name FROM sqlite_schema WHERE type = 'table' ORDER BY name")...)
	var b strings.Builder
	for _, table := range tables {
		if strings.HasPrefix(table, "search_") { // FTS5's shadow tables follow their virtual table
			continue
		}
		cols := column(t, db, "SELECT name FROM pragma_table_info('"+table+"') ORDER BY cid")
		quoted := make([]string, len(cols))
		for i, c := range cols {
			quoted[i] = `quote("` + c + `")`
		}
		for _, row := range column(t, db, "SELECT "+strings.Join(quoted, " || ',' || ")+` FROM "`+table+`" ORDER BY 1`) {
			fmt.Fprintf(&b, "%s: %s\n", table, row)
		}
	}
	return b.String()
}

// column reads the one text column of a query.
func column(t *testing.T, db *sqlite.DB, query string) []string {
	t.Helper()
	rows, err := db.Read.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return out
}

// ADR-0029: a database that a newer version migrated stops serve before it writes anything: no migration, no seeded
// setting, no cleanup of a running import, no listener. Its one log line names both versions, what to do and no path.
func TestServeRefusesANewerSchema(t *testing.T) {
	setServeEnv(t)
	dir := checkDir(t,
		"INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, 1)",
		"DELETE FROM settings WHERE key = 'guest_heatmap'",
		"INSERT INTO accounts (id, lb_username, is_current, created_at) VALUES (1, 'alice', 1, 0)",
		"INSERT INTO import_jobs (account_id, status, created_at) VALUES (1, 'running', 0)")
	t.Setenv("CASSETTA_DATA_DIR", dir)
	before := dump(t, dir)

	var stderr syncBuffer
	code := make(chan int, 1)
	go func() { code <- run([]string{"serve"}, io.Discard, &stderr) }()
	deadline := time.After(10 * time.Second)
	for exited := false; !exited; {
		select {
		case c := <-code:
			if c != 1 {
				t.Errorf("exit code = %d, want 1", c)
			}
			exited = true
		case <-time.After(20 * time.Millisecond):
			if strings.Contains(stderr.String(), `"listening"`) {
				t.Error("serve listens on a database with a newer schema")
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				<-code
				exited = true
			}
		case <-deadline:
			t.Fatalf("serve neither listens nor exits; stderr:\n%s", stderr.String())
		}
	}

	log := strings.TrimSpace(stderr.String())
	want := oneValue(t, "SELECT max(version_id) FROM goose_db_version WHERE version_id < 99999", dir)
	if strings.Count(log, "\n") != 0 || !strings.Contains(log, `"level":"ERROR"`) {
		t.Errorf("want one error line, got:\n%s", log)
	}
	for _, s := range []string{"99999", "(" + want + ")", "newer", "copy"} {
		if !strings.Contains(log, s) {
			t.Errorf("the log line doesn't say %q: %s", s, log)
		}
	}
	if strings.Contains(log, dir) || strings.Contains(log, dbFile) {
		t.Errorf("the log line names a path: %s", log)
	}
	if after := dump(t, dir); after != before {
		t.Errorf("serve changed the database.\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// oneValue reads one value from the stopped server's database as text.
func oneValue(t *testing.T, query, dir string) string {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	return column(t, db, query)[0]
}

// The same schema and an older one still start; the older one is migrated (ADR-0003, ADR-0029).
func TestServeStartsOnTheSameAndAnOlderSchema(t *testing.T) {
	all, err := fs.Glob(sqlite.EmbeddedMigrations(), "*.sql")
	if err != nil || len(all) < 2 {
		t.Fatalf("migrations %v, %v", all, err)
	}
	for _, c := range []struct {
		name       string
		migrations []string
	}{{"same", all}, {"older", all[:len(all)-1]}} {
		t.Run(c.name, func(t *testing.T) {
			setServeEnv(t)
			dir := t.TempDir()
			t.Setenv("CASSETTA_DATA_DIR", dir)
			fsys := fstest.MapFS{}
			for _, name := range c.migrations {
				data, err := fs.ReadFile(sqlite.EmbeddedMigrations(), name)
				if err != nil {
					t.Fatal(err)
				}
				fsys[name] = &fstest.MapFile{Data: data}
			}
			db, err := sqlite.Open(t.Context(), filepath.Join(dir, dbFile))
			if err != nil {
				t.Fatal(err)
			}
			err = sqlite.Migrate(t.Context(), db, fsys)
			_ = db.Close()
			if err != nil {
				t.Fatal(err)
			}
			addr, stderr, stopServe := startServe(t)
			waitForReady(t, addr, stderr) // ready only at the binary's version (ADR-0021)
			stopServe()
		})
	}
}
