package lbexport_test

import (
	"archive/zip"
	"errors"
	"io"
	"testing"

	"github.com/tilnp/cassetta/internal/lbexport"
)

var errDisk = errors.New("disk I/O error")

// failingReaderAt fails every read once left reads have succeeded, as a failing disk would; left < 0 never fails.
type failingReaderAt struct {
	r    io.ReaderAt
	left int
}

func (f *failingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if f.left == 0 {
		return 0, errDisk
	}
	if f.left > 0 {
		f.left--
	}
	return f.r.ReadAt(p, off)
}

// A read error of the upload itself (a disk error) is no fault of the archive's: Open, Username and Walk return it
// as such, never as ErrArchive or ErrNotExport, so the import fails as internal (500) instead of blaming a valid
// file (400 or invalid_archive). The archive here is valid: wherever the reads start failing, the error is the disk's.
func TestReadErrorsAreNotTheArchives(t *testing.T) {
	b := buildZip(t, entry{name: "user.json", data: `{"username": "rob"}`},
		entry{name: "listens/1.jsonl", data: "{}\n{}\n", method: zip.Deflate}, entry{name: "listens/2.jsonl", data: "{}\n"})
	check := func(what string, k int, err error) {
		t.Helper()
		if !errors.Is(err, errDisk) || errors.Is(err, lbexport.ErrArchive) || errors.Is(err, lbexport.ErrNotExport) ||
			errors.Is(err, lbexport.ErrNotZip) {
			t.Errorf("%s, the disk failing after %d reads: err = %v; want the disk's error only", what, k, err)
		}
	}
	steps := []struct {
		name string
		run  func(*lbexport.Archive) error
	}{
		{"Username", func(a *lbexport.Archive) error { _, err := a.Username(); return err }},
		{"Walk", func(a *lbexport.Archive) error { return a.Walk(t.Context(), func([]byte) error { return nil }) }},
	}
	for k := 0; ; k++ {
		r := &failingReaderAt{r: bytesReader(b), left: k}
		_, err := lbexport.Open(r, int64(len(b)), lbexport.DefaultLimits())
		if err == nil {
			break // Open needs fewer reads
		}
		check("Open", k, err)
	}
	for _, s := range steps {
		for k := 0; ; k++ {
			r := &failingReaderAt{r: bytesReader(b), left: -1}
			a, err := lbexport.Open(r, int64(len(b)), lbexport.DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			r.left = k
			err = s.run(a)
			if err == nil {
				break
			}
			check(s.name, k, err)
		}
	}
}
