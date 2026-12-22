package sqlite_test

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
)

// The SQL function has no credit rules of its own: on every artist string of the resolution golden table it gives the
// first artist the Go split gives, and the album artist the table holds; NULL for a blank one, which has none.
func TestAlbumArtistFunctionIsTheGoSplit(t *testing.T) {
	db := openTemp(t)
	call := func(raw any, rules credits.Rules) (string, bool) {
		t.Helper()
		doc, err := json.Marshal(rules)
		if err != nil {
			t.Fatal(err)
		}
		var got sql.NullString
		if err := db.Write.QueryRowContext(t.Context(), "SELECT cassetta_album_artist(?, ?)", raw, string(doc)).Scan(&got); err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		return got.String, got.Valid
	}

	f, err := os.Open(filepath.Join("..", "..", "domain", "resolve", "testdata", "resolve.golden"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	defaults := credits.DefaultRules()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	rows, albums := 0, 0
	for lines.Scan() {
		var row struct {
			In struct {
				Artist        string `json:"artist"`
				ReleaseArtist string `json:"release_artist"`
			} `json:"in"`
			Out struct {
				Release *struct {
					AlbumArtist struct {
						Name string `json:"name"`
					} `json:"album_artist"`
				} `json:"release"`
			} `json:"out"`
		}
		if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		rows++
		for _, raw := range []string{row.In.Artist, row.In.ReleaseArtist} {
			// The rows' own rules, and an override that turns the split around.
			override := credits.Rules{Separators: defaults.Separators, NeverSplit: defaults.NeverSplit, Overrides: map[string][]string{raw: {"Z", raw}}}
			for _, rules := range []credits.Rules{defaults, override, {}} {
				got, ok := call(raw, rules)
				if resolve.Blank(raw) {
					if ok {
						t.Errorf("%q: %q, want NULL", raw, got)
					}
					continue
				}
				if want, _ := rules.Artists(raw, nil, nil); !ok || got != want[0].Name {
					t.Errorf("%q: %q, want the Go split's %q", raw, got, want[0].Name)
				}
			}
		}
		if row.Out.Release != nil && !resolve.Blank(row.In.ReleaseArtist) {
			albums++
			if got, _ := call(row.In.ReleaseArtist, defaults); got != row.Out.Release.AlbumArtist.Name {
				t.Errorf("%q: %q, want the golden album artist %q", row.In.ReleaseArtist, got, row.Out.Release.AlbumArtist.Name)
			}
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	if rows < 15 || albums < 5 {
		t.Fatalf("the golden table has %d rows, %d with a release artist: the test covers too little", rows, albums)
	}
	for _, blank := range []any{nil, "", "  ", "\u200b\u2060"} {
		if got, ok := call(blank, defaults); ok {
			t.Errorf("%q: %q, want NULL", blank, got)
		}
	}
}

// Rules that are no JSON are a bug: the query fails, without quoting them or the name.
func TestAlbumArtistFunctionRefusesBadRules(t *testing.T) {
	db := openTemp(t)
	for _, rules := range []any{"s3cr3t", 5, nil} {
		var got sql.NullString
		err := db.Write.QueryRowContext(t.Context(), "SELECT cassetta_album_artist('n4me', ?)", rules).Scan(&got)
		if err == nil || strings.Contains(err.Error(), "s3cr3t") || strings.Contains(err.Error(), "n4me") {
			t.Errorf("rules %v: %q, %v; want an error that quotes nothing", rules, got.String, err)
		}
	}
}
