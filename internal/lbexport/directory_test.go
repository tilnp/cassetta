package lbexport_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"testing"

	"github.com/tilnp/cassetta/internal/lbexport"
)

func TestDefaultLimits(t *testing.T) {
	l := lbexport.DefaultLimits()
	if l.MaxEntries != 10_000 || l.MaxDirectoryBytes != 10<<20 || l.MaxEntryBytes != 1<<30 ||
		l.MaxTotalBytes != 4<<30 || l.MaxLineBytes != 1<<20 || l.MaxUserJSONBytes != 64<<10 {
		t.Fatalf("DefaultLimits = %+v (ADR-0018)", l)
	}
}

func TestOpenAcceptsAGoWrittenZip(t *testing.T) {
	b := buildZip(t, entry{name: "user.json", data: "{}"}, entry{name: "listens/2023/3.jsonl", data: "x\n"},
		entry{name: "feedback.jsonl", data: "", method: zip.Deflate})
	a, err := open(b)
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Entries(); got != 3 {
		t.Fatalf("Entries = %d, want 3", got)
	}
}

func TestOpenRefusesWhatIsNoZip(t *testing.T) {
	good := buildZip(t, entry{name: "user.json", data: "{}"})
	for name, b := range map[string][]byte{
		"empty":       nil,
		"text":        []byte("listened_at,recording_msid\n1,m\n"),
		"only an end": good[len(good)-22:],
		"wrong magic": append([]byte("PK\x05\x06"), good[4:]...),
		"gzip":        append([]byte{0x1f, 0x8b, 8, 0}, good[4:]...),
	} {
		if _, err := open(b); !errors.Is(err, lbexport.ErrNotZip) {
			t.Errorf("%s: err = %v, want ErrNotZip", name, err)
		}
	}
}

func TestHasMagic(t *testing.T) {
	for in, want := range map[string]bool{"PK\x03\x04": true, "PK\x03\x04rest": true, "PK\x05\x06": false, "PK\x03": false, "": false} {
		if got := lbexport.HasMagic([]byte(in)); got != want {
			t.Errorf("HasMagic(%q) = %v", in, got)
		}
	}
}

// The end record must close the file, without an archive comment, right after the central directory, which its
// records tile exactly: then archive/zip reads exactly the records the scan counted (ADR-0018).
func TestOpenRefusesAnUnexpectedLayout(t *testing.T) {
	good := buildZip(t, entry{name: "user.json", data: "{}"}, entry{name: "listens/1.jsonl", data: "x"})
	e := readEOCD(t, good)
	commented := func() []byte {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		if _, err := w.Create("user.json"); err != nil {
			t.Fatal(err)
		}
		if err := w.SetComment("hello"); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}()
	firstRecord := func() uint32 { // the length of the first central-directory record
		r := good[e.cdOffset:]
		return 46 + uint32(binary.LittleEndian.Uint16(r[28:])+binary.LittleEndian.Uint16(r[30:])+
			binary.LittleEndian.Uint16(r[32:]))
	}()
	cases := map[string][]byte{
		"truncated by one byte":   good[:len(good)-1],
		"truncated in half":       good[:len(good)/2],
		"cut before the end":      good[:len(good)-22],
		"appended data":           append(bytes.Clone(good), "trailing"...),
		"an archive comment":      commented,
		"prepended data":          append([]byte("PK\x03\x04junk"), good...),
		"multi-disk":              writeEOCD(good, eocd{disk: 1, cdDisk: 1, recordsThisDisk: e.records, records: e.records, cdSize: e.cdSize, cdOffset: e.cdOffset}),
		"records on another disk": writeEOCD(good, eocd{recordsThisDisk: 1, records: e.records, cdSize: e.cdSize, cdOffset: e.cdOffset}),
		"zip64 count marker":      writeEOCD(good, eocd{recordsThisDisk: 0xffff, records: 0xffff, cdSize: e.cdSize, cdOffset: e.cdOffset}),
		"zip64 size marker":       writeEOCD(good, eocd{recordsThisDisk: e.records, records: e.records, cdSize: 0xffffffff, cdOffset: e.cdOffset}),
		"zip64 offset marker":     writeEOCD(good, eocd{recordsThisDisk: e.records, records: e.records, cdSize: e.cdSize, cdOffset: 0xffffffff}),
		"fewer records declared":  writeEOCD(good, eocd{recordsThisDisk: 1, records: 1, cdSize: e.cdSize, cdOffset: e.cdOffset}),
		"more records declared":   writeEOCD(good, eocd{recordsThisDisk: 3, records: 3, cdSize: e.cdSize, cdOffset: e.cdOffset}),
		// The second record now sits between the declared directory and the end record: archive/zip would read it.
		"records past the directory": writeEOCD(good, eocd{recordsThisDisk: 1, records: 1, cdSize: firstRecord, cdOffset: e.cdOffset}),
		"directory ends mid-record":  writeEOCD(good, eocd{recordsThisDisk: e.records, records: e.records, cdSize: e.cdSize - 1, cdOffset: e.cdOffset + 1}),
		"directory offset past it":   writeEOCD(good, eocd{recordsThisDisk: e.records, records: e.records, cdSize: e.cdSize, cdOffset: e.cdOffset + 4}),
		"a corrupt record signature": func() []byte {
			b := bytes.Clone(good)
			b[e.cdOffset] = 'X'
			return b
		}(),
	}
	for name, b := range cases {
		if _, err := open(b); !errors.Is(err, lbexport.ErrArchive) {
			t.Errorf("%s: err = %v, want ErrArchive", name, err)
		}
	}
}

// Go's writer adds zip64 end records (between the directory and the end record) once an entry needs a zip64 extra
// field, even when the end record's own fields fit.
func TestOpenRefusesZip64EndRecords(t *testing.T) {
	b := rawZip(t, entry{}, zip.FileHeader{Name: "listens/1.jsonl", Method: zip.Store, UncompressedSize64: 1 << 32}, nil)
	if !bytes.Contains(b, []byte("PK\x06\x06")) {
		t.Fatal("the writer wrote no zip64 end record")
	}
	if _, err := open(b); !errors.Is(err, lbexport.ErrArchive) {
		t.Fatalf("err = %v, want ErrArchive", err)
	}
}

func TestOpenCountsEntries(t *testing.T) {
	entries := make([]entry, 5)
	for i := range entries {
		entries[i] = entry{name: fmt.Sprintf("listens/%d.jsonl", i)}
	}
	b := buildZip(t, entries...)
	l := limits(func(l *lbexport.Limits) { l.MaxEntries = 5 })
	if _, err := lbexport.Open(bytes.NewReader(b), int64(len(b)), l); err != nil {
		t.Fatalf("5 entries at the limit: %v", err)
	}
	l.MaxEntries = 4
	if _, err := lbexport.Open(bytes.NewReader(b), int64(len(b)), l); !errors.Is(err, lbexport.ErrArchive) {
		t.Fatalf("5 entries over a limit of 4: err = %v", err)
	}
}

func TestOpenRefusesTooManyEntries(t *testing.T) {
	entries := make([]entry, lbexport.DefaultLimits().MaxEntries+1)
	for i := range entries {
		entries[i] = entry{name: fmt.Sprintf("x/%d", i)}
	}
	if _, err := open(buildZip(t, entries...)); !errors.Is(err, lbexport.ErrArchive) {
		t.Fatalf("10,001 entries: err = %v, want ErrArchive", err)
	}
}

// archive/zip allocates a record for every central-directory entry it finds, whatever the end record declares: the
// scan must count them first. Here 20,000 records hide behind a declared count of 32 (equal modulo 65,536 would
// not matter: the scan compares exactly).
func TestOpenCountsRecordsBeforeArchiveZipParsesThem(t *testing.T) {
	entries := make([]entry, 20_000)
	for i := range entries {
		entries[i] = entry{name: fmt.Sprintf("%d", i)}
	}
	b := buildZip(t, entries...)
	e := readEOCD(t, b)
	b = writeEOCD(b, eocd{recordsThisDisk: 32, records: 32, cdSize: e.cdSize, cdOffset: e.cdOffset})
	l := limits(func(l *lbexport.Limits) { l.MaxEntries = 100 })
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := lbexport.Open(bytes.NewReader(b), int64(len(b)), l)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, lbexport.ErrArchive) {
		t.Fatalf("err = %v, want ErrArchive", err)
	}
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 256<<10 {
		t.Fatalf("Open allocated %d bytes: it parsed the records instead of counting them", alloc)
	}
}

func TestOpenRefusesAnOversizeDirectory(t *testing.T) {
	b := buildZip(t, entry{name: "user.json"}, entry{name: "listens/1.jsonl"})
	e := readEOCD(t, b)
	l := limits(func(l *lbexport.Limits) { l.MaxDirectoryBytes = int64(e.cdSize) })
	if _, err := lbexport.Open(bytes.NewReader(b), int64(len(b)), l); err != nil {
		t.Fatalf("a directory at the limit: %v", err)
	}
	l.MaxDirectoryBytes--
	if _, err := lbexport.Open(bytes.NewReader(b), int64(len(b)), l); !errors.Is(err, lbexport.ErrArchive) {
		t.Fatalf("a directory over the limit: err = %v", err)
	}
}

// The errors are fixed texts: nothing from the archive reaches a log line.
func TestOpenErrorsQuoteNothing(t *testing.T) {
	b := buildZip(t, entry{name: "s3cr3t/name"})
	b = append(b, "s3cr3t"...)
	_, err := open(b)
	if err == nil || bytes.Contains([]byte(err.Error()), []byte("s3cr3t")) {
		t.Fatalf("err = %v", err)
	}
}
