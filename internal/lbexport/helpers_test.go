package lbexport_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/tilnp/cassetta/internal/lbexport"
)

// entry is one file of a test archive.
type entry struct {
	name   string
	data   string
	method uint16 // zip.Store or zip.Deflate (the zero value is Store)
}

// buildZip writes the entries with archive/zip, as a ListenBrainz export is written: no comment, no zip64.
func buildZip(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		f, err := w.CreateHeader(&zip.FileHeader{Name: e.name, Method: e.method})
		if err != nil {
			t.Fatal(err)
		}
		if e.data == "" {
			continue // a directory takes no data
		}
		if _, err := f.Write([]byte(e.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// eocd is the end-of-central-directory record of a zip without a comment: its last 22 bytes.
type eocd struct {
	disk, cdDisk     uint16
	recordsThisDisk  uint16
	records          uint16
	cdSize, cdOffset uint32
	commentLen       uint16
}

func readEOCD(t testing.TB, b []byte) eocd {
	t.Helper()
	e := b[len(b)-22:]
	if binary.LittleEndian.Uint32(e) != 0x06054b50 {
		t.Fatal("no end record in the last 22 bytes")
	}
	return eocd{
		disk: binary.LittleEndian.Uint16(e[4:]), cdDisk: binary.LittleEndian.Uint16(e[6:]),
		recordsThisDisk: binary.LittleEndian.Uint16(e[8:]), records: binary.LittleEndian.Uint16(e[10:]),
		cdSize: binary.LittleEndian.Uint32(e[12:]), cdOffset: binary.LittleEndian.Uint32(e[16:]),
		commentLen: binary.LittleEndian.Uint16(e[20:]),
	}
}

// writeEOCD returns b with its end record replaced by e.
func writeEOCD(b []byte, e eocd) []byte {
	out := bytes.Clone(b)
	r := out[len(out)-22:]
	binary.LittleEndian.PutUint16(r[4:], e.disk)
	binary.LittleEndian.PutUint16(r[6:], e.cdDisk)
	binary.LittleEndian.PutUint16(r[8:], e.recordsThisDisk)
	binary.LittleEndian.PutUint16(r[10:], e.records)
	binary.LittleEndian.PutUint32(r[12:], e.cdSize)
	binary.LittleEndian.PutUint32(r[16:], e.cdOffset)
	binary.LittleEndian.PutUint16(r[20:], e.commentLen)
	return out
}

// open opens b with the default limits.
// bytesReader reads b.
func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }

func open(b []byte) (*lbexport.Archive, error) {
	return lbexport.Open(bytes.NewReader(b), int64(len(b)), lbexport.DefaultLimits())
}

// limits are the default limits changed by edit.
func limits(edit func(*lbexport.Limits)) lbexport.Limits {
	l := lbexport.DefaultLimits()
	edit(&l)
	return l
}
