package lbexport_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/lbexport"
)

// fuzzLimits keep each fuzz input cheap; the properties checked hold for any limits.
var fuzzLimits = lbexport.Limits{
	MaxEntries: 20, MaxDirectoryBytes: 8 << 10, MaxEntryBytes: 64 << 10, MaxTotalBytes: 128 << 10,
	MaxLineBytes: 512, MaxUserJSONBytes: 256,
}

// FuzzOpenAndWalk feeds any bytes to the reader (ADR-0018, ADR-0023): never a panic, and whatever it accepts stays
// within the limits: the entries, each line, and the bytes all lines add up to.
func FuzzOpenAndWalk(f *testing.F) {
	export := buildZip(f, entry{name: "user.json", data: `{"username": "rob"}`},
		entry{name: "listens/2023/3.jsonl", data: "{\"listened_at\": 1.0}\n{\"listened_at\": 2.0}\n", method: zip.Deflate},
		entry{name: "listens/2023/4.jsonl", data: "{}\r\n\n{}"})
	f.Add(export)
	f.Add(buildZip(f, entry{name: "user.json", data: "{}"}, entry{name: "listens/1.jsonl", data: string(export)}))
	f.Add(buildZip(f, entry{name: "../x"}, entry{name: "listens/"}))
	f.Add(export[:len(export)/2])
	f.Add([]byte("PK\x03\x04"))
	f.Add(append([]byte("PK\x03\x04"), make([]byte, 22)...))
	many := make([]entry, 30)
	for i := range many {
		many[i] = entry{name: fmt.Sprintf("listens/%d.jsonl", i), data: "{}\n"}
	}
	f.Add(buildZip(f, many...))
	f.Fuzz(func(t *testing.T, b []byte) {
		a, err := lbexport.Open(bytes.NewReader(b), int64(len(b)), fuzzLimits)
		if err != nil {
			return
		}
		if a.Entries() > fuzzLimits.MaxEntries {
			t.Fatalf("%d entries accepted", a.Entries())
		}
		_, _ = a.Username()
		var total int64
		_ = a.Walk(t.Context(), func(line []byte) error {
			if len(line) > fuzzLimits.MaxLineBytes || len(bytes.Trim(line, " \t\r")) == 0 || bytes.ContainsRune(line, '\n') {
				t.Fatalf("a line of %d bytes: %q", len(line), line)
			}
			total += int64(len(line))
			if total > fuzzLimits.MaxTotalBytes {
				t.Fatalf("%d bytes of lines, over the total limit", total)
			}
			return nil
		})
	})
}
