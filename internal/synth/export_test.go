package synth

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbexport"
)

// An export holds exactly the listens Listen yields, each line decoding back to its listen, in month files laid
// out as ListenBrainz lays them out, with user.json naming the user.
func TestWriteExport(t *testing.T) {
	c := small(1)
	var buf bytes.Buffer
	if err := c.WriteExport(&buf, "rob"); err != nil {
		t.Fatal(err)
	}
	a, err := lbexport.Open(bytes.NewReader(buf.Bytes()), int64(buf.Len()), lbexport.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if u, err := a.Username(); err != nil || u != "rob" {
		t.Fatalf("Username = %q, %v", u, err)
	}
	want := map[string]listen.Raw{}
	for l := range c.Listen {
		want[string(l.ListenedAt)] = l
	}
	got := 0
	err = a.Walk(context.Background(), func(line []byte) error {
		r, err := listen.DecodeLB(line)
		if err != nil {
			return fmt.Errorf("line %d: %w", got, err)
		}
		if w, ok := want[string(r.ListenedAt)]; !ok || !reflect.DeepEqual(r, w) {
			return fmt.Errorf("line %d decodes to %+v, want %+v", got, r, w)
		}
		got++
		return nil
	})
	if err != nil || got != c.Listens {
		t.Fatalf("read %d of %d listens: %v", got, c.Listens, err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		var year, month int
		if f.Name != "user.json" {
			if n, _ := fmt.Sscanf(f.Name, "listens/%d/%d.jsonl", &year, &month); n != 2 || month < 1 || month > 12 ||
				!strings.HasSuffix(f.Name, fmt.Sprintf("/%d.jsonl", month)) || f.Method != zip.Deflate {
				t.Errorf("entry %q", f.Name)
			}
		}
	}
}
