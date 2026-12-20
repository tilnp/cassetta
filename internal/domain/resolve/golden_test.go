package resolve_test

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
	"github.com/tilnp/cassetta/internal/testutil/golden"
)

var update = flag.Bool("update", false, "rewrite the resolution golden table from its inputs")

// goldenPath is the resolution golden table: real listens of the export key report (artist and title metadata only)
// and edge cases, resolved under the default credit rules. Its hash is pinned, so a change of resolution output is
// a decision (ADR-0008, ADR-0028), never a side effect.
var goldenPath = filepath.Join("testdata", "resolve.golden")

const goldenSHA256 = "a9b590b9bdbdbb232d6e50b567668ea13d4271458447550c7bfe4e1fea68f8fd"

type goldenIn struct {
	Artist        string             `json:"artist"`
	Track         string             `json:"track"`
	ArtistNames   []string           `json:"artist_names,omitempty"`
	MB            []credits.MBArtist `json:"mb,omitempty"`
	Release       string             `json:"release,omitempty"`
	ReleaseArtist string             `json:"release_artist,omitempty"`
}

type goldenArtist struct {
	Name string `json:"name"`
	MBID string `json:"mbid,omitempty"`
	Key  string `json:"key"`
}

type goldenRelease struct {
	AlbumArtist goldenArtist `json:"album_artist"`
	Key         string       `json:"key"`
	Compilation bool         `json:"compilation,omitempty"`
}

type goldenOut struct {
	Artists  []goldenArtist `json:"artists"`
	TrackKey [2]string      `json:"track_key"` // scope (primary artist key), title key
	Release  *goldenRelease `json:"release,omitempty"`
	MB       string         `json:"mb"`
	Suggest  []string       `json:"never_split_suggestions,omitempty"`
}

type goldenRow struct {
	In  goldenIn  `json:"in"`
	Out goldenOut `json:"out"`
}

func resolveRow(t *testing.T, in goldenIn) goldenOut {
	t.Helper()
	r := listen(t, resolve.Input{
		ArtistName: in.Artist, TrackName: in.Track, ArtistNames: in.ArtistNames, MBArtists: in.MB,
		ReleaseName: in.Release, ReleaseArtistName: in.ReleaseArtist,
	}, rules)
	out := goldenOut{TrackKey: [2]string{r.Track.ScopeKey, r.Track.Key}, MB: r.MBMatch.String(), Suggest: r.NeverSplitSuggestions}
	for _, a := range r.Artists {
		out.Artists = append(out.Artists, goldenArtist(a))
	}
	if r.Release != nil {
		out.Release = &goldenRelease{
			AlbumArtist: goldenArtist(r.Release.AlbumArtist), Key: r.Release.Key,
			Compilation: r.Release.IsCompilation,
		}
	}
	return out
}

func TestResolveGolden(t *testing.T) {
	data, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	var rows []goldenRow
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		var r goldenRow
		dec := json.NewDecoder(bytes.NewReader(sc.Bytes()))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			t.Fatalf("%s: %v", goldenPath, err)
		}
		rows = append(rows, r)
	}
	if *update {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		for _, r := range rows {
			if err := enc.Encode(goldenRow{In: r.In, Out: resolveRow(t, r.In)}); err != nil {
				t.Fatal(err)
			}
		}
		out := []byte(golden.Escape(b.String()))
		if err := os.WriteFile(goldenPath, out, 0o600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(out)
		t.Fatalf("rewrote %s; pin goldenSHA256 = %q", goldenPath, hex.EncodeToString(sum[:]))
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != goldenSHA256 {
		t.Errorf("%s has SHA-256 %s, pinned %q: resolution output changes only by decision", goldenPath, got,
			goldenSHA256)
	}
	for i, r := range rows {
		if got := resolveRow(t, r.In); !reflect.DeepEqual(got, r.Out) {
			t.Errorf("row %d (%q / %q) resolves to\n %+v\nwant\n %+v", i+1, r.In.Artist, r.In.Track, got, r.Out)
		}
	}
	for i, line := range strings.Split(string(data), "\n") {
		if strings.ContainsFunc(line, golden.NeedsEscape) {
			t.Errorf("golden line %d holds a raw format character or dash variant; regenerate with -update", i+1)
		}
	}
}
