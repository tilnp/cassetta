package sqlite

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// privateMode is the mode of every file with the database's content, which holds the admin's password hash (ADR-0015).
const privateMode = 0o600

// CreatePrivate creates the database file at path if there is none, readable by its owner only, and then does what MakePrivate does. SQLite
// itself would make it readable for others, and it gives its side files (-wal, -shm) the database file's mode.
func CreatePrivate(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, privateMode) //nolint:gosec // the data directory's database
	if err != nil {
		return fmt.Errorf("sqlite: create %s: %w", filepath.Base(path), reason(err))
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("sqlite: create %s: %w", filepath.Base(path), reason(err))
	}
	return MakePrivate(path)
}

// MakePrivate makes the database file at path and SQLite's side files readable by their owner only, those that exist. It reads each mode back,
// since some file systems accept a change and ignore it. The error names every file that others may still read, without its folder.
func MakePrivate(path string) error { return makePrivate(path, os.Chmod) }

func makePrivate(path string, chmod func(string, fs.FileMode) error) error {
	var all error
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := makeFilePrivate(path+suffix, chmod); err != nil {
			all = errors.Join(all, fmt.Errorf("sqlite: %s: %w", filepath.Base(path)+suffix, err))
		}
	}
	return all
}

func makeFilePrivate(path string, chmod func(string, fs.FileMode) error) error {
	open, err := openToOthers(path)
	if err != nil || !open {
		return err
	}
	if err := chmod(path, privateMode); err != nil {
		return reason(err)
	}
	if open, err = openToOthers(path); err == nil && open {
		err = errors.New("the file system keeps no permissions")
	}
	return err
}

// openToOthers reports whether anybody but the owner may use the file; a missing one is no error.
func openToOthers(path string) (bool, error) {
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, reason(err)
	}
	return fi.Mode().Perm()&0o077 != 0, nil
}

// reason is a file system error without its path.
func reason(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}
