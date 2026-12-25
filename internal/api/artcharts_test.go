package api_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/caaclient"
	"github.com/tilnp/cassetta/internal/caafake"
	domainlisten "github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/stats"
)

const (
	coverLP    = "aaaaaaaa-0000-4000-8000-00000000000a"
	coverOther = "bbbbbbbb-0000-4000-8000-00000000000b"
)

// artAPI is the API over the real statistics and covers and a fake archive that has every cover: Alpha's LP has a cover,
// Beta's has none.
type artAPI struct {
	t     *testing.T
	store *sqlite.Store
	db    *sqlite.DB
	art   *art.Service
	fake  *caafake.Server
	caa   *httptest.Server // serves fake
	dir   string           // the covers' files
	srv   *httptest.Server
	acct  int64
}

func newArtAPI(t *testing.T) *artAPI {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	a := &artAPI{t: t, db: db, store: sqlite.NewStore(db, sqlite.EmbeddedMigrations()), dir: filepath.Join(t.TempDir(), "art")}
	zone, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), a.store, zone); err != nil {
		t.Fatal(err)
	}
	acct, err := a.store.CreateAccount(t.Context(), "rob", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	a.acct = acct.ID
	a.fake = caafake.New()
	a.fake.CoverEverything()
	a.caa = httptest.NewServer(a.fake)
	t.Cleanup(a.caa.Close)
	archive, err := caaclient.New(caaclient.Options{HTTP: http.DefaultClient, BaseURL: a.caa.URL, UserAgent: "cassetta/test"})
	if err != nil {
		t.Fatal(err)
	}
	a.art = art.NewService(a.store, art.Options{Dir: a.dir, Archive: archive})
	t.Cleanup(a.art.Close)
	if err := a.art.EnsureKey(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.sync(coverLP)
	a.srv = httptest.NewServer(api.NewHandler(api.Options{
		Art: a.art, Stats: stats.NewService(a.store, period.NewService(a.store, period.Options{}), stats.Options{}),
	}))
	t.Cleanup(a.srv.Close)
	return a
}

// sync stores the listens, the LP's with this cover, and computes the covers, as a sync does.
func (a *artAPI) sync(cover string) {
	a.t.Helper()
	svc := ingest.NewService(a.store, slog.New(slog.DiscardHandler))
	var ls []domainlisten.Raw
	for i, l := range []domainlisten.Raw{
		{ArtistName: "Alpha", TrackName: "Song", ReleaseName: "LP", Mapping: domainlisten.Mapping{CAAReleaseMBID: cover}},
		{ArtistName: "Alpha", TrackName: "Song", ReleaseName: "LP", Mapping: domainlisten.Mapping{CAAReleaseMBID: cover}},
		{ArtistName: "Beta", TrackName: "Other", ReleaseName: "EP"},
	} {
		l.ListenedAt, l.RecordingMSID = json.Number(strconv.Itoa(1_735_732_800+i)), "m"+strconv.Itoa(i)
		ls = append(ls, l)
	}
	if _, err := svc.IngestBatch(a.t.Context(), a.acct, domainlisten.OriginAPI, ls); err != nil {
		a.t.Fatal(err)
	}
	if err := svc.Recount(a.t.Context()); err != nil {
		a.t.Fatal(err)
	}
	if err := a.art.Recompute(a.t.Context()); err != nil {
		a.t.Fatal(err)
	}
}

type coverJSON struct{ Small, Large string }

// chart asks a guest's chart for its covers by name, and checks that no MBID is in it.
func (a *artAPI) chart(list string) map[string]*coverJSON {
	a.t.Helper()
	status, _, body := send(a.t, a.srv, http.MethodGet, "/api/stats/top-"+list+"?timeframe=all-time", "")
	if status != 200 {
		a.t.Fatalf("%s: %d %s", list, status, body)
	}
	for _, id := range []string{coverLP, coverOther} {
		if strings.Contains(string(body), id) {
			a.t.Errorf("%s: the release's MBID is in the answer: %s", list, body)
		}
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(body, &got); err != nil {
		a.t.Fatal(err)
	}
	var entries []struct {
		Name  string
		Cover *coverJSON
	}
	if err := json.Unmarshal(got[list], &entries); err != nil {
		a.t.Fatal(err)
	}
	out := map[string]*coverJSON{}
	for _, e := range entries {
		out[e.Name] = e.Cover
	}
	return out
}

func (a *artAPI) status(path string) int {
	a.t.Helper()
	status, header, _ := send(a.t, a.srv, http.MethodGet, path, "")
	assertArtHeaders(a.t, header)
	return status
}

// Every chart gives a guest the addresses of its covers, and they work as they are; an entity without a cover has none.
func TestChartsGiveCovers(t *testing.T) {
	a := newArtAPI(t)
	for list, name := range map[string]string{"artists": "Alpha", "tracks": "Song", "releases": "LP"} {
		covers := a.chart(list)
		c := covers[name]
		if c == nil || len(covers) != 2 {
			t.Fatalf("%s: covers %v, want one for %s", list, covers, name)
		}
		for other, c := range covers {
			if other != name && c != nil {
				t.Errorf("%s: %s has the cover %+v, want null", list, other, c)
			}
		}
		for path, size := range map[string]int{c.Small: 250, c.Large: 500} {
			status, header, body := send(t, a.srv, http.MethodGet, path, "")
			if status != 200 || header.Get("Content-Type") != "image/jpeg" || string(body) != string(caafake.Picture(coverLP, size)) {
				t.Errorf("%s, %d px: %d %s, %d bytes", list, size, status, header.Get("Content-Type"), len(body))
			}
		}
		if again := a.chart(list)[name]; *again != *c {
			t.Errorf("%s: another address for the same cover: %+v, then %+v", list, c, again)
		}
	}
	if got := a.fake.Requests(); len(got) == 0 {
		t.Error("the fake archive wasn't asked")
	}
}

// A sync that changes the cover changes the address: a browser that keeps the old one for a day shows the new one at once.
func TestASyncChangesTheAddress(t *testing.T) {
	a := newArtAPI(t)
	old := a.chart("releases")["LP"]
	a.sync(coverOther)
	now := a.chart("releases")["LP"]
	if now == nil || now.Small == old.Small || now.Large == old.Large {
		t.Fatalf("before %+v, after %+v; want other addresses", old, now)
	}
	if got := a.status(old.Small); got != 404 {
		t.Errorf("the old address: %d, want 404", got)
	}
	if got := a.status(now.Small); got != 200 {
		t.Errorf("the new address: %d, want 200", got)
	}
}

// Switched off, no chart has a cover, and an address given out before is gone. Nothing is sent to the archive.
func TestCoversSwitchedOffInTheCharts(t *testing.T) {
	a := newArtAPI(t)
	c := a.chart("artists")["Alpha"]
	if err := a.store.SetSetting(t.Context(), persistence.SettingCoverArt, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	for _, list := range []string{"artists", "tracks", "releases"} {
		for name, cover := range a.chart(list) {
			if cover != nil {
				t.Errorf("%s: %s has a cover", list, name)
			}
		}
	}
	if got := a.status(c.Small); got != 404 || len(a.fake.Requests()) != 0 {
		t.Errorf("the address: %d after %d requests, want 404 after none", got, len(a.fake.Requests()))
	}
}

// An album hidden after a guest got its address: the same answer as for a wrong signature, but for the request id.
func TestAHiddenCoverIsAWrongAddress(t *testing.T) {
	a := newArtAPI(t)
	c := a.chart("releases")["LP"]
	if got := a.status(c.Small); got != 200 {
		t.Fatalf("before: %d", got)
	}
	if _, err := a.db.Write.ExecContext(t.Context(), `UPDATE releases SET visibility = 1`); err != nil {
		t.Fatal(err)
	}
	answer := func(path string) string {
		status, header, body := send(t, a.srv, http.MethodGet, path, "")
		text := strconv.Itoa(status) + strings.ReplaceAll(string(body), header.Get("X-Request-Id"), "")
		for _, k := range []string{"Date", "X-Request-Id"} {
			header.Del(k)
		}
		var all strings.Builder
		_ = header.Write(&all) // sorted
		return text + all.String()
	}
	hidden, wrong := answer(c.Small), answer(strings.Replace(c.Small, "sig=", "sig=x", 1))
	if !strings.HasPrefix(hidden, "404") || hidden != wrong {
		t.Errorf("hidden:\n%s\na wrong signature:\n%s", hidden, wrong)
	}
}

// Whatever lies in the cache under a cover's name, only a picture is sent, as a picture: HTML and SVG never are, and a
// JPEG that carries HTML is still a JPEG for the browser.
func TestOnlyPicturesLeaveTheCache(t *testing.T) {
	a := newArtAPI(t)
	address := a.chart("releases")["LP"].Small
	if got := a.status(address); got != 200 {
		t.Fatalf("the cover: %d", got)
	}
	a.caa.Close() // from here on only the cache can answer
	picture := caafake.Picture(coverLP, 250)
	const script = "<script>alert(1)</script>"
	for _, tc := range []struct {
		name string
		file string
		want int
	}{
		{"HTML after a picture", string(picture) + script, 200},
		{"HTML", "<!doctype html>" + script, 404},
		{"SVG", `<svg xmlns="http://www.w3.org/2000/svg">` + script + `</svg>`, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(a.dir, coverLP+"-250.jpg"), []byte(tc.file), 0o600); err != nil {
				t.Fatal(err)
			}
			status, header, body := send(t, a.srv, http.MethodGet, address, "")
			if status != tc.want {
				t.Fatalf("status %d, want %d", status, tc.want)
			}
			assertArtHeaders(t, header)
			if got := header.Get("Content-Type"); tc.want == 200 && got != "image/jpeg" {
				t.Errorf("Content-Type %q", got)
			}
			if tc.want == 404 && strings.Contains(string(body), "script") {
				t.Errorf("the file was sent: %s", body)
			}
		})
	}
}

// Without the setting a chart is the generic 500, and the log says why.
func TestChartWithoutTheCoverSetting(t *testing.T) {
	a := newArtAPI(t)
	if _, err := a.db.Write.ExecContext(t.Context(), `DELETE FROM settings WHERE key = 'cover_art'`); err != nil {
		t.Fatal(err)
	}
	status, _, body := send(t, a.srv, http.MethodGet, "/api/stats/top-artists?timeframe=all-time", "")
	if status != 500 || strings.Contains(string(body), "cover_art") {
		t.Errorf("%d %s, want the generic 500", status, body)
	}
}
