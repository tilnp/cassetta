package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func fileMode(t *testing.T, path string) fs.FileMode {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm()
}

// The password's hash is in the database's files (ADR-0015): new ones are private while the server runs, not only after the next
// start, and those of an older version become so, the safety copies too.
func TestServeKeepsTheDatabasePrivate(t *testing.T) {
	setServeEnv(t)
	dir := t.TempDir()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	_, stderr, stopServe := startServe(t)
	for _, name := range []string{dbFile, dbFile + "-wal", dbFile + "-shm"} {
		if got := fileMode(t, filepath.Join(dir, name)); got != 0o600 {
			t.Errorf("a new %s has mode %o, want 600", name, got)
		}
	}
	stopServe()
	files := []string{dbFile, safetyCopyFile, safetyCopyFile + ".new"}
	for _, name := range files {
		path := filepath.Join(dir, name)
		if name != dbFile {
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chmod(path, 0o644); err != nil { //nolint:gosec // as an older version left it
			t.Fatal(err)
		}
	}
	_, again, stopServe := startServe(t)
	stopServe()
	for _, name := range files[:2] { // the start has put the .new one in the other's place (ADR-0019)
		if got := fileMode(t, filepath.Join(dir, name)); got != 0o600 {
			t.Errorf("%s of an older version has mode %o, want 600", name, got)
		}
	}
	if strings.Contains(stderr.String()+again.String(), "other users") {
		t.Errorf("a warning although every file is private:\n%s%s", stderr, again)
	}
}

// Where the file system can't do it, serve says so once and starts.
func TestServeStartsWhereFilesCantBePrivate(t *testing.T) {
	setServeEnv(t)
	defer func(f func(bool, string) error) { makePrivate = f }(makePrivate)
	makePrivate = func(create bool, _ string) error {
		if create {
			return errors.New("sqlite: cassetta.db: operation not permitted")
		}
		return nil
	}
	addr, stderr, stopServe := startServe(t)
	if code := getStatus(t, "http://"+addr+"/livez"); code != 200 {
		t.Fatalf("/livez = %d", code)
	}
	stopServe()
	if n := strings.Count(stderr.String(), "other users of this computer"); n != 1 || !strings.Contains(stderr.String(), `"level":"WARN"`) {
		t.Fatalf("%d warnings, want 1:\n%s", n, stderr)
	}
}
