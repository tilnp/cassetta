package lbexport_test

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"hash/crc32"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/lbexport"
)

func readAll(t *testing.T, b []byte, l lbexport.Limits) ([][]byte, error) {
	t.Helper()
	a, err := lbexport.Open(bytes.NewReader(b), int64(len(b)), l)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return a.ReadListenEntries()
}

func TestBoundedReaderReadsWithinTheLimits(t *testing.T) {
	data := strings.Repeat("a", 1000)
	b := buildZip(t, entry{name: "listens/1.jsonl", data: data, method: zip.Deflate},
		entry{name: "listens/2.jsonl", data: data})
	got, err := readAll(t, b, limits(func(l *lbexport.Limits) { l.MaxEntryBytes = 1000; l.MaxTotalBytes = 2000 }))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || string(got[0]) != data || string(got[1]) != data {
		t.Fatalf("read %d entries", len(got))
	}
}

func TestBoundedReaderCountsEachEntry(t *testing.T) {
	b := buildZip(t, entry{name: "listens/1.jsonl", data: strings.Repeat("a", 1001), method: zip.Deflate})
	_, err := readAll(t, b, limits(func(l *lbexport.Limits) { l.MaxEntryBytes = 1000 }))
	if !errors.Is(err, lbexport.ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestBoundedReaderCountsTheTotal(t *testing.T) {
	data := strings.Repeat("a", 600)
	b := buildZip(t, entry{name: "listens/1.jsonl", data: data}, entry{name: "listens/2.jsonl", data: data, method: zip.Deflate})
	got, err := readAll(t, b, limits(func(l *lbexport.Limits) { l.MaxTotalBytes = 1000 }))
	if !errors.Is(err, lbexport.ErrTooLarge) || len(got) != 1 {
		t.Fatalf("err = %v after %d entries, want ErrTooLarge after 1", err, len(got))
	}
}

// deflated compresses data.
func deflated(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// lyingZip holds one deflated listen entry whose headers claim claimed uncompressed bytes.
func lyingZip(t *testing.T, data []byte, claimed uint64) []byte {
	t.Helper()
	comp := deflated(t, data)
	return rawZip(t, entry{}, zip.FileHeader{
		Name: "listens/1.jsonl", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(data),
		CompressedSize64: uint64(len(comp)), UncompressedSize64: claimed,
	}, comp)
}

// The headers' sizes are never trusted (ADR-0018): the bytes are counted as they are inflated.
func TestBoundedReaderCatchesALyingHeader(t *testing.T) {
	data := bytes.Repeat([]byte{'a'}, 1<<20) // a megabyte of one byte deflates to about a kilobyte
	small := limits(func(l *lbexport.Limits) { l.MaxEntryBytes = 64 << 10 })
	// Just under 4 GiB: more would make the writer add zip64 records, which Open refuses on their own.
	if _, err := readAll(t, lyingZip(t, data, 1<<32-2), small); !errors.Is(err, lbexport.ErrTooLarge) {
		t.Errorf("a header claiming 4 GiB: err = %v, want ErrTooLarge", err)
	}
	if _, err := readAll(t, lyingZip(t, data, 100), lbexport.DefaultLimits()); !errors.Is(err, lbexport.ErrArchive) {
		t.Errorf("a header claiming 100 bytes: err = %v, want ErrArchive", err)
	}
	if _, err := readAll(t, lyingZip(t, data, uint64(len(data))), small); !errors.Is(err, lbexport.ErrTooLarge) {
		t.Errorf("an honest header over the limit: err = %v, want ErrTooLarge", err)
	}
}

func TestBoundedReaderRefusesCorruptData(t *testing.T) {
	data := []byte(strings.Repeat("listen line\n", 100))
	comp := deflated(t, data)
	for name, b := range map[string][]byte{
		"a wrong checksum": rawZip(t, entry{}, zip.FileHeader{
			Name: "listens/1.jsonl", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(data) + 1,
			CompressedSize64: uint64(len(comp)), UncompressedSize64: uint64(len(data)),
		}, comp),
		"corrupt deflate data": rawZip(t, entry{}, zip.FileHeader{
			Name: "listens/1.jsonl", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(data),
			CompressedSize64: 4, UncompressedSize64: uint64(len(data)),
		}, []byte{0xff, 0xff, 0xff, 0xff}),
		"deflate data cut short": rawZip(t, entry{}, zip.FileHeader{
			Name: "listens/1.jsonl", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(data),
			CompressedSize64: uint64(len(comp) / 2), UncompressedSize64: uint64(len(data)),
		}, comp[:len(comp)/2]),
		"stored data cut short": rawZip(t, entry{}, zip.FileHeader{
			Name: "listens/1.jsonl", Method: zip.Store, CRC32: crc32.ChecksumIEEE(data),
			CompressedSize64: 10, UncompressedSize64: uint64(len(data)),
		}, data[:10]),
	} {
		if _, err := readAll(t, b, lbexport.DefaultLimits()); !errors.Is(err, lbexport.ErrArchive) {
			t.Errorf("%s: err = %v, want ErrArchive", name, err)
		}
	}
}

// A local header that doesn't match (a corrupt or overlapping entry) is refused when the archive is opened, which
// reads the local header of every entry it will read.
func TestOpenRefusesABadLocalHeader(t *testing.T) {
	b := buildZip(t, entry{name: "user.json", data: "{}"}, entry{name: "listens/1.jsonl", data: "x"})
	second := 4 + bytes.Index(b[4:], []byte("PK\x03\x04")) // the listen entry's local header
	b[second+2] = 9
	if _, err := open(b); !errors.Is(err, lbexport.ErrArchive) {
		t.Fatalf("err = %v, want ErrArchive", err)
	}
}
