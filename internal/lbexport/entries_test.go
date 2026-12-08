package lbexport_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/lbexport"
)

// Entry names are validated even for entries that are never read (ADR-0018): no ListenBrainz export has such a
// name, so one is a sign of a crafted archive.
func TestOpenRefusesUnsafeNames(t *testing.T) {
	for _, name := range []string{
		"", "../user.json", "listens/../user.json", "listens/2023/..", "/etc/passwd", "/user.json", "listens//1.jsonl",
		"./user.json", "listens/./1.jsonl", ".", "listens\\1.jsonl", "..\\x", "user.json\x00.txt", "listens/\xff.jsonl",
		"C:/x", "c:x", "listens/a\x01b.jsonl", "a\x7fb", "//", "/",
	} {
		b := buildZip(t, entry{name: "user.json", data: "{}"}, entry{name: name})
		if _, err := open(b); !errors.Is(err, lbexport.ErrArchive) {
			t.Errorf("name %q: err = %v, want ErrArchive", name, err)
		}
	}
}

func TestOpenRefusesDuplicateNames(t *testing.T) {
	for _, name := range []string{"user.json", "listens/2023/1.jsonl", "notes.txt"} {
		b := buildZip(t, entry{name: "user.json"}, entry{name: name}, entry{name: name})
		if name == "user.json" {
			b = buildZip(t, entry{name: "user.json"}, entry{name: name})
		}
		if _, err := open(b); !errors.Is(err, lbexport.ErrArchive) {
			t.Errorf("%q twice: err = %v, want ErrArchive", name, err)
		}
	}
}

func TestOpenSelectsTheListenEntries(t *testing.T) {
	b := buildZip(t,
		entry{name: "listens/"}, entry{name: "listens/2023/"},
		entry{name: "user.json", data: "{}"},
		entry{name: "listens/2023/3.jsonl", data: "x"},
		entry{name: "feedback.jsonl"}, entry{name: "pinned_recording.jsonl"},
		entry{name: "listens/x.json"}, entry{name: "listens.jsonl"}, entry{name: "other/listens/1.jsonl"},
		entry{name: "listens/nested.zip"}, entry{name: "listens/dir.jsonl/"}, entry{name: "Listens/1.jsonl"},
		entry{name: "listens/a/b/c.jsonl", data: "y", method: zip.Deflate},
		entry{name: "listens/2023/10.jsonl"},
	)
	a, err := open(b)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"listens/2023/3.jsonl", "listens/a/b/c.jsonl", "listens/2023/10.jsonl"}
	if got := a.ListenEntries(); !slices.Equal(got, want) {
		t.Fatalf("listen entries = %q, want %q", got, want)
	}
}

// rawZip writes an entry whose header the test sets, with raw (already compressed) data.
func rawZip(t *testing.T, expected entry, fh zip.FileHeader, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if expected.name != "" {
		f, err := w.Create(expected.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(expected.data)); err != nil {
			t.Fatal(err)
		}
	}
	f, err := w.CreateRaw(&fh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// An entry that will be read must be stored or deflated and not encrypted; one that is ignored may be anything.
func TestOpenChecksTheEntriesItReads(t *testing.T) {
	user := entry{name: "user.json", data: "{}"}
	for name, fh := range map[string]zip.FileHeader{
		"bzip2 user.json":       {Name: "user.json", Method: 12},
		"bzip2 listens":         {Name: "listens/1.jsonl", Method: 12},
		"encrypted listens":     {Name: "listens/1.jsonl", Method: zip.Store, Flags: 0x1},
		"encrypted user.json":   {Name: "user.json", Method: zip.Deflate, Flags: 0x1},
		"unknown method listen": {Name: "listens/1.jsonl", Method: 99},
	} {
		in := user
		if fh.Name == "user.json" {
			in = entry{}
		}
		if _, err := open(rawZip(t, in, fh, []byte("data"))); !errors.Is(err, lbexport.ErrArchive) {
			t.Errorf("%s: err = %v, want ErrArchive", name, err)
		}
	}
	for name, fh := range map[string]zip.FileHeader{
		"bzip2 elsewhere":     {Name: "feedback.jsonl", Method: 12},
		"encrypted elsewhere": {Name: "notes.txt", Method: zip.Store, Flags: 0x1},
	} {
		if _, err := open(rawZip(t, user, fh, []byte("data"))); err != nil {
			t.Errorf("%s: %v, want it ignored", name, err)
		}
	}
}

// recordLen is the length of the central directory record that starts r.
func recordLen(r []byte) uint32 {
	le := binary.LittleEndian
	return 46 + uint32(le.Uint16(r[28:])) + uint32(le.Uint16(r[30:])) + uint32(le.Uint16(r[32:]))
}

// twoEntries is an export of user.json and one month file, with its end record.
func twoEntries(t *testing.T) ([]byte, eocd) {
	t.Helper()
	b := buildZip(t, entry{name: "user.json", data: `{"username": "rob"}`}, entry{name: "listens/1.jsonl", data: "{}\n"})
	return b, readEOCD(t, b)
}

// sharedData lists a second month file whose record points at the first one's local header: two entries, one copy
// of the data.
func sharedData(t *testing.T) []byte {
	t.Helper()
	b, e := twoEntries(t)
	cd := b[e.cdOffset : len(b)-22]
	clone := bytes.Clone(cd[recordLen(cd):])
	copy(clone[46:], "listens/2.jsonl") // the name, as long as the first's
	out := append(bytes.Clone(b[:len(b)-22]), clone...)
	out = append(out, b[len(b)-22:]...)
	e.records, e.recordsThisDisk, e.cdSize = e.records+1, e.recordsThisDisk+1, e.cdSize+recordLen(clone)
	return writeEOCD(out, e)
}

// intoDirectory claims a compressed size for the month file that runs past the start of the central directory.
func intoDirectory(t *testing.T) []byte {
	t.Helper()
	b, e := twoEntries(t)
	cd := b[e.cdOffset:]
	binary.LittleEndian.PutUint32(cd[recordLen(cd)+20:], e.cdOffset)
	return b
}

// The data of the entries read follow one another before the central directory, as in every export: entries that
// share their data (an overlapping-entry bomb would inflate it again for each) or run into the directory are refused
// when the archive is opened.
func TestOpenRefusesEntriesWhoseDataOverlap(t *testing.T) {
	for name, b := range map[string][]byte{"shared data": sharedData(t), "data into the directory": intoDirectory(t)} {
		if _, err := open(b); !errors.Is(err, lbexport.ErrArchive) {
			t.Errorf("%s: err = %v, want ErrArchive", name, err)
		}
	}
}
