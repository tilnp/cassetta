package uploads

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
)

// RemoveStale deletes the files in dir whose names match one of the patterns (filepath.Match), which a process that was killed left
// there, and returns how many. A folder that doesn't exist holds none. One that can't be deleted is logged; the paths are ours.
func RemoveStale(dir string, log *slog.Logger, patterns ...string) (removed int, err error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !slices.ContainsFunc(patterns, func(p string) bool { ok, _ := filepath.Match(p, e.Name()); return ok }) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Error("a stale file was not deleted", "err", err.Error())
			continue
		}
		removed++
	}
	return removed, nil
}
