package keys_test

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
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
	if *update {
		writeGolden(t)
	}
	path := goldenPath("testdata", keys.Version)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden table: %v", err)
	}
	rows, err := parseGolden(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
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

// writeGolden rewrites the current version's table from its inputs (or the previous version's, for a new
// version) and stops the test with the hash to pin.
func writeGolden(t *testing.T) {
	t.Helper()
	inputs, err := goldenInputs("testdata", keys.Version)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	for _, in := range inputs {
		if err := enc.Encode(row(in)); err != nil {
			t.Fatal(err)
		}
	}
	path := goldenPath("testdata", keys.Version)
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b.Bytes())
	t.Fatalf("rewrote %s; pin goldenSHA256[%d] = %q (only together with a keys.Version bump)", path,
		keys.Version, hex.EncodeToString(sum[:]))
}

func goldenPath(dir string, version int) string {
	return filepath.Join(dir, fmt.Sprintf("keys_v%d.golden", version))
}

func parseGolden(data []byte) ([]goldenRow, error) {
	var rows []goldenRow
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		var r goldenRow
		dec := json.NewDecoder(bytes.NewReader(sc.Bytes()))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			return nil, err
		}
		rows = append(rows, r)
	}
	return rows, sc.Err()
}

// goldenInputs are the inputs of version's table, or of the previous version's when version's doesn't exist yet.
func goldenInputs(dir string, version int) ([]string, error) {
	data, err := os.ReadFile(goldenPath(dir, version))
	if errors.Is(err, fs.ErrNotExist) && version > 1 {
		data, err = os.ReadFile(goldenPath(dir, version-1))
	}
	if err != nil {
		return nil, err
	}
	rows, err := parseGolden(data)
	if err != nil {
		return nil, err
	}
	inputs := make([]string, len(rows))
	for i, r := range rows {
		inputs[i] = r.In
	}
	return inputs, nil
}

func TestGoldenInputsFallBackToThePreviousVersion(t *testing.T) {
	dir := t.TempDir()
	v1 := `{"in":"A (Remastered)","track":"a","release":"a"}` + "\n" + `{"in":"B","track":"b","release":"b"}` + "\n"
	if err := os.WriteFile(goldenPath(dir, 1), []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{1, 2} {
		got, err := goldenInputs(dir, v)
		if err != nil || !slices.Equal(got, []string{"A (Remastered)", "B"}) {
			t.Errorf("goldenInputs(v%d) = %q, %v", v, got, err)
		}
	}
	if _, err := goldenInputs(dir, 3); err == nil {
		t.Error("goldenInputs(v3) without a v2 table returned no error")
	}
}

// TestGoldenTablesAreByteExact: the pinned hash must not depend on a checkout's line-ending settings.
func TestGoldenTablesAreByteExact(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "git", "check-attr", "text", "--", goldenPath("testdata", 1)).Output()
	if err != nil {
		t.Skipf("git check-attr: %v", err)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(out)), "text: unset") {
		t.Errorf("git check-attr: %q; want the golden tables marked -text in .gitattributes", out)
	}
}
