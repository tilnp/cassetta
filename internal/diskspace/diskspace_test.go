package diskspace_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/tilnp/cassetta/internal/diskspace"
)

func TestFree(t *testing.T) {
	free, err := diskspace.Free(t.TempDir())
	if err != nil || free < 1<<20 || free > 1<<60 {
		t.Errorf("Free = %d, %v; want a plausible number of bytes", free, err)
	}
	if _, err := diskspace.Free(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing folder: %v, want ErrNotExist", err)
	}
}
