package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/version"
)

// commandEnv makes the test binary run one command as its own process (TestMain).
const commandEnv = "CASSETTA_TEST_COMMAND"

// commandProcess is a command in a process of its own, on the data directory dir. It is killed at the test's end.
func commandProcess(t *testing.T, name, dir string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // the test binary itself
	cmd.Env = append(os.Environ(), commandEnv+"="+name, "CASSETTA_DATA_DIR="+dir)
	return cmd
}

func runBackup(t *testing.T, dir string, stdout io.Writer, args ...string) (code int, stderr string) {
	t.Helper()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	var errOut bytes.Buffer
	code = run(append([]string{"backup"}, args...), stdout, &errOut)
	return code, errOut.String()
}

// accountsIn opens a backup, checks all of it and returns its usernames.
func accountsIn(t *testing.T, data []byte) []string {
	t.Helper()
	a, err := backupfile.Open(bytes.NewReader(data), int64(len(data)), backupfile.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Manifest().App; got != version.String() {
		t.Errorf("made by %q, want this version", got)
	}
	var names []string
	err = a.Read(t.Context(), backupfile.Handler{
		Account: func(a backupfile.Account) error { names = append(names, a.Username); return nil },
		Setting: func(backupfile.Setting) error { return nil },
		SyncRun: func(backupfile.SyncRun) error { return nil },
		Listen:  func(backupfile.Listen) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

const insertAlice = "INSERT INTO accounts (id, lb_username, is_current, created_at) VALUES (1, 'alice', 1, 0)"

// ADR-0019: the command writes a complete backup to standard output, nothing else, and changes nothing in the database.
func TestBackupCommand(t *testing.T) {
	dir := checkDir(t, insertAlice)
	path := filepath.Join(dir, dbFile)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code, errOut := runBackup(t, dir, &out); code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if got := accountsIn(t, out.Bytes()); len(got) != 1 || got[0] != "alice" {
		t.Errorf("accounts %q", got)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("the database file changed")
	}
}

// Only a database of exactly this version's schema is backed up; nothing is written, made or migrated otherwise.
func TestBackupCommandRefusals(t *testing.T) {
	empty := t.TempDir()
	newer := checkDir(t, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, 1)")
	for name, tt := range map[string]struct {
		dir  string
		args []string
		code int
		want string
	}{
		"no database":     {empty, nil, 1, "backup: no database"},
		"an older schema": {v5DataDir(t), nil, 1, "cassetta serve"},
		"a newer schema":  {newer, nil, 1, "newer version"},
		"no account":      {checkDir(t), nil, 1, "nothing to back up"},
		"an argument":     {empty, []string{"extra"}, 2, "usage"},
	} {
		var out bytes.Buffer
		if code, errOut := runBackup(t, tt.dir, &out, tt.args...); code != tt.code || !strings.Contains(errOut, tt.want) || out.Len() != 0 {
			t.Errorf("%s: exit %d, stderr %q, %d bytes; want %d, %q and none", name, code, errOut, out.Len(), tt.code, tt.want)
		}
	}
	if entries, _ := os.ReadDir(empty); len(entries) != 0 {
		t.Errorf("%d files made in an empty data directory", len(entries))
	}
	t.Setenv("CASSETTA_LOG_LEVEL", "loud")
	if code, errOut := runBackup(t, empty, io.Discard); code != 1 || !strings.Contains(errOut, "configuration") {
		t.Errorf("an invalid configuration: exit %d, stderr %q", code, errOut)
	}
}

// A zip on a terminal helps nobody.
func TestBackupCommandRefusesATerminal(t *testing.T) {
	tty, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	defer func() { _ = tty.Close() }()
	if code, errOut := runBackup(t, checkDir(t), tty); code != 1 || !strings.Contains(errOut, "terminal") || !strings.Contains(errOut, ">") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

// fillListens gives the database a backup of a few MB that zip can't make smaller, more than a pipe holds.
func fillListens(t *testing.T, dir string) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, q := range []string{
		insertAlice,
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 300)
		 INSERT INTO sync_runs (account_id, mode, status, started_at, finished_at, error)
		 SELECT 1, 'incremental', 'failed', i, i, hex(randomblob(4096)) FROM n`,
	} {
		if _, err := db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
}

// A reader that goes away ends the command with 1 and a message, not silently by the signal.
func TestBackupCommandBrokenPipe(t *testing.T) {
	dir := checkDir(t)
	fillListens(t, dir)
	cmd := commandProcess(t, "backup", dir)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(out).ReadByte(); err != nil {
		t.Fatal(err)
	}
	_ = out.Close()
	err = cmd.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(errOut.String(), "not a complete backup") {
		t.Errorf("%v, stderr %q", err, errOut.String())
	}
}

// A reader that stops taking the backup, or takes it too slowly, is given up: a snapshot holds the write-ahead log back.
func TestBackupCommandStalledPipe(t *testing.T) {
	dir := checkDir(t)
	fillListens(t, dir)
	defer func(idle, total time.Duration) { backupIdle, backupTotal = idle, total }(backupIdle, backupTotal)
	for name, tt := range map[string]struct {
		idle, total time.Duration
		want        string
	}{
		"stalled":  {50 * time.Millisecond, time.Minute, "took nothing"},
		"too long": {time.Minute, 300 * time.Millisecond, "took too long"},
	} {
		backupIdle, backupTotal = tt.idle, tt.total
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		code, errOut := runBackup(t, dir, w)
		if code != 1 || !strings.Contains(errOut, tt.want) || !strings.Contains(errOut, "not a complete backup") {
			t.Errorf("%s: exit %d, stderr %q", name, code, errOut)
		}
		if took := time.Since(start); took > 30*time.Second {
			t.Errorf("%s: %v", name, took)
		}
		_ = r.Close()
		_ = w.Close()
	}
}

// SIGTERM ends a backup whose reader takes nothing.
func TestBackupCommandStops(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	started := make(chan struct{})
	w := &pacedWriter{ctx: ctx, idle: time.Minute, w: writerFunc(func([]byte) (int, error) { close(started); select {} })}
	go func() { <-started; cancel(nil) }()
	if _, err := w.Write([]byte("x")); !errors.Is(err, context.Canceled) {
		t.Errorf("%v, want the context's error", err)
	}
	if _, err := w.Write([]byte("y")); !errors.Is(err, context.Canceled) {
		t.Errorf("a later write: %v, want the same error", err)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestUsageListsBackup(t *testing.T) {
	var errOut bytes.Buffer
	if run(nil, io.Discard, &errOut); !strings.Contains(errOut.String(), "\n  backup ") {
		t.Errorf("usage %q", errOut.String())
	}
}
