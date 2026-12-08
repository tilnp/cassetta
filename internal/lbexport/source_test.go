package lbexport_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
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

// zip64Offset is an export whose month file's central-directory record gives its local header's offset in a zip64
// extra field (the 32-bit field 0xFFFFFFFF): off, which archive/zip reads as a signed offset.
func zip64Offset(t *testing.T, off uint64) []byte {
	t.Helper()
	extra := []byte{0x01, 0x00, 0x08, 0x00, 0, 0, 0, 0, 0, 0, 0, 0}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range []struct {
		name, data string
		extra      []byte
	}{{"user.json", `{"username": "rob"}`, nil}, {"listens/1.jsonl", "{}\n", extra}} {
		f, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store, Extra: e.extra})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(e.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	e := readEOCD(t, b)
	cd := b[e.cdOffset:]
	rec := cd[recordLen(cd):] // the month file's record: its name, then its extra field
	binary.LittleEndian.PutUint32(rec[42:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint64(rec[46+len("listens/1.jsonl")+4:], off)
	return b
}

// An offset the archive gives that lies outside the upload (negative, or so large that a read past it overflows) is
// the archive's fault, not the disk's, though the system's read fails with an error of its own for it: a 400.
func TestOffsetsOutsideTheUploadAreTheArchives(t *testing.T) {
	for _, off := range []uint64{1 << 63, 1<<63 - 16} {
		b := zip64Offset(t, off)
		path := filepath.Join(t.TempDir(), "upload.zip")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path) //nolint:gosec // the test's own temp file
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		for name, r := range map[string]io.ReaderAt{"bytes": bytesReader(b), "file": f} {
			if _, err := lbexport.Open(r, int64(len(b)), lbexport.DefaultLimits()); !errors.Is(err, lbexport.ErrArchive) {
				t.Errorf("%s, offset %#x: err = %v, want ErrArchive", name, off, err)
			}
		}
	}
}
