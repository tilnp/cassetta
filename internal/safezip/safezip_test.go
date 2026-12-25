package safezip_test

import (
	"archive/zip"
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/safezip"
)

// TestOpenSelects: the caller picks the entries by name; the others count, and their names are checked, but nothing else of
// them is, so an encrypted or oddly compressed one is ignored unless it is picked.
func TestOpenSelects(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	w.RegisterCompressor(99, func(w io.Writer) (io.WriteCloser, error) { return nopCloser{w}, nil })
	for _, h := range []zip.FileHeader{{Name: "b.txt"}, {Name: "odd.bin", Method: 99}, {Name: "a.txt", Method: zip.Deflate}} {
		f, err := w.CreateHeader(&h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte("one\ntwo\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	limits := safezip.Limits{MaxEntries: 3, MaxDirectoryBytes: 1 << 10, MaxEntryBytes: 100, MaxTotalBytes: 100, MaxLineBytes: 10}
	open := func(pick func(string) bool) (*safezip.Archive, error) {
		return safezip.Open(bytes.NewReader(buf.Bytes()), int64(buf.Len()), limits, pick)
	}
	a, err := open(func(name string) bool { return strings.HasSuffix(name, ".txt") })
	if err != nil {
		t.Fatal(err)
	}
	var names, lines []string
	p := a.NewPass()
	for _, f := range a.Files() {
		names = append(names, f.Name)
		if err := p.EachLine(t.Context(), f, func(line []byte) error { lines = append(lines, string(line)); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(names, []string{"b.txt", "a.txt"}) || !slices.Equal(lines, []string{"one", "two", "one", "two"}) || a.Entries() != 3 {
		t.Errorf("picked %v, read %v of %d entries", names, lines, a.Entries())
	}
	if _, err := open(func(string) bool { return true }); err == nil {
		t.Error("an entry with an unknown compression method was accepted")
	}
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
