package importexport

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// malicious is an upload that must fail cleanly: refused in the request (rule, or the sentinel err), or failed by
// the job (class).
type malicious struct {
	data  []byte
	opts  func(*Options)
	rule  string // a 400 with this rule
	err   error  // or this sentinel
	class string // or a failed job with this error class
}

// failsCleanly uploads m and checks the outcome and that nothing is left: no listen, no temp file, the lock free.
func failsCleanly(t *testing.T, m malicious) {
	t.Helper()
	f := newFixture(t, func(o *Options) {
		if m.opts != nil {
			m.opts(o)
		}
	})
	j, err := f.svc.Start(adminCtx(t), bytes.NewReader(m.data), false)
	switch {
	case m.rule != "":
		wantRule(t, err, m.rule)
	case m.err != nil:
		if !errors.Is(err, m.err) {
			t.Fatalf("err = %v, want %v", err, m.err)
		}
	default:
		if err != nil {
			t.Fatalf("refused in the request (%v), want a job failing %s", err, m.class)
		}
		f.svc.Wait()
		if got := f.job(t, j.ID); got.Status != persistence.ImportFailed || got.Error != m.class || got.Inserted != 0 {
			t.Fatalf("job = %+v, want failed %s", got, m.class)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM listens"); n != 0 {
		t.Fatalf("%d listens written", n)
	}
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.lockFree(t) {
		t.Fatalf("left %q, or the lock held", names)
	}
}

// smallLimits keep the bombs small: 1 MiB per entry, 4 MiB in all.
func smallLimits(o *Options) {
	o.Limits = defaultLimits()
	o.Limits.MaxEntryBytes, o.Limits.MaxTotalBytes = 1<<20, 4<<20
}

const userJSON = `{"username": "rob"}`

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

// bomb is an export whose one month file inflates to size bytes of blank lines; its header claims claimed bytes.
func bomb(t *testing.T, size int, claimed uint64) []byte {
	t.Helper()
	data := bytes.Repeat([]byte("\n"), size)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	u, err := w.Create("user.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Write([]byte(userJSON)); err != nil {
		t.Fatal(err)
	}
	comp := deflated(t, data)
	raw, err := w.CreateRaw(&zip.FileHeader{
		Name: "listens/2023/3.jsonl", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(data),
		CompressedSize64: uint64(len(comp)), UncompressedSize64: claimed,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Write(comp); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// overlapping is an export whose central directory lists n month files that all point at the same local file,
// whose data inflates to size bytes: no entry is large, but together they are (an overlapping-entry bomb).
func overlapping(t *testing.T, n uint16, size int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range [][2]string{{"user.json", userJSON}, {"listens/00.jsonl", strings.Repeat("\n", size)}} {
		f, err := w.CreateHeader(&zip.FileHeader{Name: e[0], Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	end := b[len(b)-22:]
	cdOffset := binary.LittleEndian.Uint32(end[16:])
	cd := b[cdOffset : len(b)-22]
	recLen := func(r []byte) int {
		return 46 + int(binary.LittleEndian.Uint16(r[28:])+binary.LittleEndian.Uint16(r[30:])+binary.LittleEndian.Uint16(r[32:]))
	}
	first := cd[:recLen(cd)]
	month := cd[len(first):]
	out := append(bytes.Clone(b[:cdOffset]), first...)
	for i := range n {
		r := bytes.Clone(month)
		copy(r[46:], fmt.Sprintf("listens/%02d.jsonl", i)) // the same length as the name it replaces
		out = append(out, r...)
	}
	eocd := bytes.Clone(end)
	binary.LittleEndian.PutUint16(eocd[8:], n+1)
	binary.LittleEndian.PutUint16(eocd[10:], n+1)
	binary.LittleEndian.PutUint32(eocd[12:], uint32(len(out)-int(cdOffset))) //nolint:gosec // a test directory, small
	return append(out, eocd...)
}

// named is an export with one more entry of the given name.
func named(t *testing.T, name string) []byte {
	t.Helper()
	return zipOf(t, [2]string{"user.json", userJSON}, [2]string{"listens/2023/3.jsonl", line(1678376068, "A", "T") + "\n"},
		[2]string{name, line(1678376069, "A", "T") + "\n"})
}

// Malicious archives (ADR-0018): each fails cleanly, before any listen is written.
func TestMaliciousArchivesFailCleanly(t *testing.T) {
	month := [2]string{"listens/2023/3.jsonl", line(1678376068, "A", "T") + "\n"}
	good := sample(t)
	corrupt := zipOf(t, [2]string{"user.json", userJSON}, month)
	i := bytes.Index(corrupt, []byte(`"recording_msid"`))
	corrupt[i+2] = 'R' // the stored bytes no longer match their checksum
	cases := map[string]malicious{
		"a zip bomb":                    {data: bomb(t, 8<<20, 8<<20), opts: smallLimits, class: ClassTooLarge},
		"a zip bomb its header hides":   {data: bomb(t, 8<<20, 100), opts: smallLimits, class: ClassInvalidArchive},
		"an overlapping-entry bomb":     {data: overlapping(t, 10, 1<<20-1), opts: smallLimits, class: ClassTooLarge},
		"a nested zip":                  {data: zipOf(t, [2]string{"user.json", userJSON}, [2]string{"listens/2023/3.jsonl", string(good)}), class: ClassInvalidArchive},
		"a parent-directory name":       {data: named(t, "../listens/2023/4.jsonl"), rule: "archive"},
		"a parent directory inside":     {data: named(t, "listens/../../4.jsonl"), rule: "archive"},
		"an absolute name":              {data: named(t, "/listens/2023/4.jsonl"), rule: "archive"},
		"a backslash name":              {data: named(t, `listens\..\..\4.jsonl`), rule: "archive"},
		"a drive letter":                {data: named(t, "C:/listens/4.jsonl"), rule: "archive"},
		"a dot element":                 {data: named(t, "listens/./4.jsonl"), rule: "archive"},
		"a duplicate name":              {data: named(t, "listens/2023/3.jsonl"), rule: "archive"},
		"a name with a control char":    {data: named(t, "listens/2023/4\n.jsonl"), rule: "archive"},
		"a name of invalid UTF-8":       {data: named(t, "listens/2023/\xff.jsonl"), rule: "archive"},
		"an archive truncated in half":  {data: good[:len(good)/2], rule: "archive"},
		"an archive missing its end":    {data: good[:len(good)-1], rule: "archive"},
		"an entry failing its checksum": {data: corrupt, class: ClassInvalidArchive},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) { failsCleanly(t, m) })
	}
}

// repeat is n copies of line.
func repeat(line string, n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = line
	}
	return lines
}

// utf16Line is s in UTF-16 (little-endian), as a misencoded export would hold it.
func utf16Line(s string) string {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return string(b)
}

// Malicious input (ADR-0018): each fails cleanly, before any listen is written.
func TestMaliciousInputFailsCleanly(t *testing.T) {
	export := func(lines ...string) []byte {
		return exportZip(t, "rob", map[string][]string{"listens/2023/3.jsonl": lines})
	}
	good := line(1678376068, "A", "T")
	invalidUTF8 := strings.Replace(good, `"artist_name": "A"`, "\"artist_name\": \"\xff\"", 1)
	cases := map[string]malicious{
		"a line over 1 MiB":        {data: export(good, strings.Repeat("x", 1<<20+1)), class: ClassLineTooLong},
		"a listen over 1 MiB":      {data: export(strings.Replace(good, `"Album"`, `"`+strings.Repeat("a", 1<<20)+`"`, 1)), class: ClassLineTooLong},
		"an empty upload":          {data: nil, rule: "zip"},
		"gzip":                     {data: []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0}, rule: "zip"},
		"JSON lines, not zipped":   {data: []byte(good + "\n"), rule: "zip"},
		"an end record first":      {data: []byte("PK\x05\x06" + strings.Repeat("\x00", 18)), rule: "zip"},
		"an oversize upload":       {data: sample(t), opts: func(o *Options) { o.MaxUploadBytes = 100 }, err: errs.ErrTooLarge},
		"too many malformed lines": {data: export(append(repeat("x", 1001), good)...), class: ClassTooManyMalformed},
		"too many invalid UTF-8":   {data: export(append(repeat(invalidUTF8, 1001), good)...), class: ClassTooManyMalformed},
		"an export in UTF-16":      {data: export(append(repeat(utf16Line(good), 1001), good)...), class: ClassTooManyMalformed},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) { failsCleanly(t, m) })
	}
}

// Malformed lines up to the limit are counted, not fatal: invalid UTF-8 is malformed, never stored.
func TestMalformedLinesUpToTheLimitAreCounted(t *testing.T) {
	f := newFixture(t, func(o *Options) { o.MaxMalformed = 2 })
	bad := strings.Replace(line(1678376069, "A", "T"), `"artist_name": "A"`, "\"artist_name\": \"A\xff\"", 1)
	data := exportZip(t, "rob", map[string][]string{"listens/2023/3.jsonl": {
		line(1678376068, "A", "T"), bad, "\xef\xbb\xbf" + line(1678376070, "A", "T"),
	}})
	j, err := f.svc.Start(adminCtx(t), bytes.NewReader(data), false)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	got := f.job(t, j.ID)
	if got.Status != persistence.ImportOK || got.Inserted != 1 || got.Rejected[listen.ReasonMalformed] != 2 {
		t.Fatalf("job = %+v, want ok, 1 inserted, 2 malformed", got)
	}
	if n := f.count(t, "SELECT count(*) FROM artists WHERE name NOT LIKE 'A'"); n != 0 {
		t.Fatalf("%d other artists stored", n)
	}
}
