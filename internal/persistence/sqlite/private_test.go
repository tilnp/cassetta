package sqlite_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

func modeOf(t *testing.T, path string) fs.FileMode {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Mode().Perm()
}

// The database holds the password's hash (ADR-0015): it and SQLite's side files are 0600 from their creation, whatever the umask.
func TestANewDatabaseIsPrivate(t *testing.T) {
	for _, umask := range []int{0, 0o022} {
		path := filepath.Join(t.TempDir(), "cassetta.db")
		old := syscall.Umask(umask)
		err := sqlite.CreatePrivate(path)
		var db *sqlite.DB
		if err == nil {
			if db, err = sqlite.Open(t.Context(), path); err == nil {
				err = sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations())
			}
		}
		syscall.Umask(old)
		if err != nil {
			t.Fatal(err)
		}
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if got := modeOf(t, path+suffix); got != 0o600 {
				t.Errorf("umask %o: cassetta.db%s has mode %o while it is open, want 600", umask, suffix, got)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// What an older version left is changed, side files too; a file that is missing stays missing, and the content is untouched.
func TestExistingFilesBecomePrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cassetta.db")
	for suffix, mode := range map[string]fs.FileMode{"": 0o644, "-wal": 0o640} {
		if err := os.WriteFile(path+suffix, []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path+suffix, mode); err != nil {
			t.Fatal(err)
		}
	}
	for name, do := range map[string]func(string) error{"MakePrivate": sqlite.MakePrivate, "CreatePrivate": sqlite.CreatePrivate} {
		if err := do(path); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if a, b := modeOf(t, path), modeOf(t, path+"-wal"); a != 0o600 || b != 0o600 {
			t.Fatalf("%s: modes %o and %o, want 600", name, a, b)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "content" { //nolint:gosec // in the test's folder
			t.Fatalf("%s: the file holds %q, %v", name, b, err)
		}
	}
	if _, err := os.Stat(path + "-shm"); !os.IsNotExist(err) {
		t.Fatalf("a side file was made: %v", err)
	}
}

func TestMakePrivateMakesNoFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "before-restore.db")
	if err := sqlite.MakePrivate(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a file was made: %v", err)
	}
}

// A file system without permissions refuses the change, or takes it and ignores it. Both are errors that name the file, not its folder.
func TestAModeThatCantBeChangedIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cassetta.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil { //nolint:gosec // what this is about
		t.Fatal(err)
	}
	for name, chmod := range map[string]func(string, fs.FileMode) error{
		"refused": func(p string, _ fs.FileMode) error {
			return &fs.PathError{Op: "chmod", Path: p, Err: syscall.EPERM}
		},
		"ignored": func(string, fs.FileMode) error { return nil },
	} {
		err := sqlite.MakePrivateWith(path, chmod)
		if err == nil || !strings.Contains(err.Error(), "cassetta.db") || strings.Contains(err.Error(), filepath.Dir(path)) {
			t.Errorf("%s: err = %v, want one naming only the file", name, err)
		}
	}
}
