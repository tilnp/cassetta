package keys_test

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

var update = flag.Bool("update", false, "rewrite the golden table of the current key version")

// goldenSHA256 pins each version's golden table. Regenerating a table changes its hash, so key output can only
// change together with a keys.Version bump and a new table (ADR-0010, ADR-0028). Never edit an existing entry.
var goldenSHA256 = map[int]string{
	1: "1aae1ffbd3783ffa7d563aa80c0043c5f0b8059d774b43832725338b6335bd63",
}

type goldenRow struct {
	In      string   `json:"in"`
	Track   string   `json:"track"`
	Feats   []string `json:"feats,omitempty"`
	Release string   `json:"release"`
}

func row(in string) goldenRow {
	tt := keys.Track(in)
	return goldenRow{In: in, Track: tt.Key, Feats: tt.Feats, Release: keys.Release(in)}
}

func TestGolden(t *testing.T) {
	path := fmt.Sprintf("testdata/keys_v%d.golden", keys.Version)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden table: %v", err)
	}
	var rows []goldenRow
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		var r goldenRow
		dec := json.NewDecoder(bytes.NewReader(sc.Bytes()))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		rows = append(rows, r)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if *update {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		for _, r := range rows {
			if err := enc.Encode(row(r.In)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b.Bytes())
		t.Fatalf("rewrote %s; pin goldenSHA256[%d] = %q (only together with a keys.Version bump)", path,
			keys.Version, hex.EncodeToString(sum[:]))
	}
	sum := sha256.Sum256(data)
	if got, want := hex.EncodeToString(sum[:]), goldenSHA256[keys.Version]; got != want {
		t.Errorf("%s has SHA-256 %s, pinned %q: a changed golden table needs a keys.Version bump", path, got, want)
	}
	if len(rows) < 50 {
		t.Errorf("golden table has %d rows, want at least 50", len(rows))
	}
	for _, r := range rows {
		got := row(r.In)
		if got.Track != r.Track || got.Release != r.Release || !slices.Equal(got.Feats, r.Feats) {
			t.Errorf("key output changed for %q:\n got  %+v\n want %+v\nbump keys.Version (ADR-0010)", r.In, got, r)
		}
	}
}
