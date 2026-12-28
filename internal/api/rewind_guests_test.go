package api_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	domainlisten "github.com/tilnp/cassetta/internal/domain/listen"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/rewind"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// A name with "Zz" is one that nobody but the admin may read: a hidden artist's (in titles too), track's or album's, or that of
// something filed under a hidden artist. "Xx" was only heard in excluded listens, so nobody reads it. The space keeps
// them apart from the letters of a cover's address.
const (
	zz = "Zz "
	xx = "Xx "
)

// randomListens are about 3,500 listens from January 2024 to today, 28 December 2025: 14 artists, some hidden, with two albums of eight tracks
// each, some with a second artist in the list or in the title, heard in sessions.
func randomListens(r *rand.Rand, zone *time.Location) []domainlisten.Raw {
	type track struct {
		artist, title, album, cover string
		with                        []string
	}
	artists := make([]string, 14)
	for i := range artists {
		artists[i] = fmt.Sprintf("Artist %d", i)
		switch {
		case i == 0:
			artists[i] = xx + "artist"
		case r.IntN(3) == 0:
			artists[i] = fmt.Sprintf("%sartist %d", zz, i)
		}
	}
	returns := func(i int) bool { return i%5 == 1 } // the artists that are away from April 2024 to the end of that year
	mark := func(artist, name string) string {      // what a hidden artist did is hidden with it; some else is on its own
		switch {
		case strings.HasPrefix(artist, xx):
			return xx + name
		case strings.HasPrefix(artist, zz), r.IntN(8) == 0:
			return zz + name
		}
		return name
	}
	catalog := make([][]track, len(artists))
	for i, a := range artists {
		for al := range 2 {
			album, cover := mark(a, fmt.Sprintf("Album %d-%d", i, al)), ""
			if r.IntN(5) > 0 {
				cover = fmt.Sprintf("%08d-0000-4000-8000-%012d", i, al)
			}
			for n := range 8 {
				t := track{artist: a, title: mark(a, fmt.Sprintf("Song %d-%d-%d", i, al, n)), album: album, cover: cover}
				o := 1 + r.IntN(len(artists)-1)
				switch other := artists[o]; {
				case i == 0 || o == i || returns(o):
				case n == 0:
					t.with = []string{a, other}
				case n == 1:
					t.title += " (feat. " + other + ")"
				}
				catalog[i] = append(catalog[i], t)
			}
		}
	}
	var out []domainlisten.Raw
	from := time.Date(2024, 1, 1, 0, 0, 0, 0, zone)
	for range 180 {
		at := from.AddDate(0, 0, r.IntN(727)).Add(time.Duration(r.IntN(24*3600)) * time.Second)
		away := at.After(time.Date(2024, 4, 1, 0, 0, 0, 0, zone)) && at.Before(time.Date(2025, 1, 1, 0, 0, 0, 0, zone))
		i := r.IntN(len(artists))
		loyal, loop := r.IntN(2) == 0, r.IntN(5) == 0
		if away && returns(i) {
			i++
		}
		t := catalog[i][r.IntN(16)]
		for range 5 + r.IntN(30) {
			if !loyal {
				i = r.IntN(len(artists))
			}
			if away && returns(i) {
				i++
				t = catalog[i][r.IntN(16)]
			}
			if !loop {
				t = catalog[i][r.IntN(16)]
			}
			at = at.Add(3 * time.Minute)
			l := domainlisten.Raw{
				ListenedAt: json.Number(strconv.FormatInt(at.Unix(), 10)), RecordingMSID: fmt.Sprintf("00000000-0000-4000-8000-%012d", len(out)),
				ArtistName: t.artist, TrackName: t.title, ReleaseName: t.album, DurationMS: 180_000, Mapping: domainlisten.Mapping{CAAReleaseMBID: t.cover},
			}
			if len(t.with) > 0 {
				l.ArtistName, l.ArtistNames = strings.Join(t.with, " & "), t.with
			}
			out = append(out, l)
		}
	}
	return out
}

// rewindData are rewindAPI's databases, by seed: each is built once, and every caller gets a copy of the file.
var rewindData sync.Map // uint64 → *rewindFile

type rewindFile struct {
	sync.Mutex        // held while the file is built
	db         []byte // nil until it is
}

// rewindDB is the database file of seed's listens, with the names above hidden and excluded, and covers.
func rewindDB(t *testing.T, seed uint64, zone *time.Location, listens []domainlisten.Raw) []byte {
	t.Helper()
	v, _ := rewindData.LoadOrStore(seed, &rewindFile{})
	f := v.(*rewindFile)
	f.Lock()
	defer f.Unlock()
	if f.db != nil {
		return f.db
	}
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	if err := settings.Seed(t.Context(), store, zone); err != nil {
		t.Fatal(err)
	}
	acct, err := store.CreateAccount(t.Context(), "tester", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	ingester := ingest.NewService(store, slog.New(slog.DiscardHandler))
	if _, err := ingester.IngestBatch(t.Context(), acct.ID, domainlisten.OriginExport, listens); err != nil {
		t.Fatal(err)
	}
	if err := ingester.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"UPDATE artists SET visibility = 1 WHERE name LIKE '" + zz + "%'",
		"UPDATE tracks SET visibility = 1 WHERE title LIKE '" + zz + "%'",
		"UPDATE releases SET visibility = 1 WHERE title LIKE '" + zz + "%'",
		"UPDATE listens SET excluded = 1 WHERE artist_name LIKE '" + xx + "%'",
	} {
		if _, err := db.Write.ExecContext(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	covers := art.NewService(store, art.Options{Dir: dir})
	defer covers.Close()
	if err := covers.EnsureKey(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := covers.Recompute(t.Context()); err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "snapshot.db") // one file, with nothing left in a write-ahead log
	if _, err := db.Write.ExecContext(t.Context(), "VACUUM INTO ?", snapshot); err != nil {
		t.Fatal(err)
	}
	if f.db, err = os.ReadFile(snapshot); err != nil { //nolint:gosec // the test's own file
		t.Fatal(err)
	}
	return f.db
}

// rewindAPI is the API over the real services and seed's random listens, on a database of its own, the clock at 2025-12-28
// 13:00 in Ljubljana, a Sunday. The random source it returns is where the listens left it.
func rewindAPI(t *testing.T, seed uint64) (http.Handler, *sqlite.Store, *sqlite.DB, *rand.Rand) {
	t.Helper()
	zone, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewPCG(seed, 10)) //nolint:gosec // reproducible test data, not secrets
	path := filepath.Join(t.TempDir(), "cassetta.db")
	if err := os.WriteFile(path, rewindDB(t, seed, zone, randomListens(r, zone)), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	covers := art.NewService(store, art.Options{Dir: t.TempDir()})
	t.Cleanup(covers.Close)
	now := func() time.Time { return time.Date(2025, 12, 28, 12, 0, 0, 0, time.UTC) }
	p := period.NewService(store, period.Options{Now: now})
	st := stats.NewService(store, p, stats.Options{Now: now})
	return api.NewHandler(api.Options{Auth: &fakeAuth{}, Stats: st, Rewind: rewind.NewService(store, p, st.Results()), Art: covers}), store, db, r
}

// entities are every {id, name} in an answer, by kind, and the kind and id of every cover's address.
func entities(v any, found map[string]map[int64]bool) {
	switch v := v.(type) {
	case map[string]any:
		if id, ok := v["id"].(float64); ok {
			kind := "artists"
			if _, ok := v["compilation"]; ok {
				kind = "releases"
			} else if _, ok := v["credit"]; ok {
				kind = "tracks"
			}
			found[kind][int64(id)] = true
		}
		if small, ok := v["small"].(string); ok {
			var kind string
			var id int64
			if _, err := fmt.Sscanf(strings.NewReplacer("/", " ", "?", " ").Replace(small), " api art %s %d", &kind, &id); err != nil {
				panic(small)
			}
			found[kind+"s"][id] = true
		}
		for _, x := range v {
			entities(x, found)
		}
	case []any:
		for _, x := range v {
			entities(x, found)
		}
	}
}

var (
	exactDay  = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}`)
	weekDate  = regexp.MustCompile(`"(\d{4}-W\d{2})"`)
	monthDate = regexp.MustCompile(`"(\d{4}-\d{2})"`)
)

// No hidden name or id, nor a date finer than what is open to guests, is anywhere in a guest's answer: random listens, random
// settings, every kind (ADR-0012, ADR-0034). Hidden entities are in no ranked card of the admin's either, nor excluded ones anywhere.
func TestGuestRewindNamesNothingHidden(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{} // the cards guests got, so that nothing is proved of cards that never came
	var admins int            // the hidden names the admin saw
	for seed := range uint64(4) {
		h, store, db, r := rewindAPI(t, seed)
		hidden := map[string]map[int64]bool{}
		for table, query := range map[string]string{
			"artists":  "SELECT id FROM artists WHERE visibility = 1",
			"tracks":   "SELECT t.id FROM tracks t JOIN artists a ON a.id = t.artist_id WHERE t.visibility = 1 OR a.visibility = 1",
			"releases": "SELECT r.id FROM releases r JOIN artists a ON a.id = r.artist_id WHERE r.visibility = 1 OR a.visibility = 1",
		} {
			hidden[table] = hiddenIDs(t, db, query)
		}
		for range 6 {
			some := func() domain.KindAccess {
				return domain.KindAccess{Enabled: r.IntN(3) > 0, Reach: domain.Reach{All: r.IntN(3) == 0, Previous: r.IntN(8)}}
			}
			viewer := domain.Viewer{Today: timeframe.DayOf(time.Date(2025, 12, 28, 0, 0, 0, 0, time.UTC).Unix()), Access: domain.Access{
				Year: some(), Month: some(), Week: some(), AllTime: r.IntN(2) == 0, SingleDays: r.IntN(4) == 0, ListeningHabits: r.IntN(2) == 0,
			}}
			raw, err := json.Marshal(viewer.Access)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.SetSetting(t.Context(), persistence.SettingGuestRewind, raw); err != nil {
				t.Fatal(err)
			}
			if err := store.SetSetting(t.Context(), persistence.SettingGuestShowMore, json.RawMessage(strconv.FormatBool(r.IntN(2) == 0))); err != nil {
				t.Fatal(err)
			}
			for _, address := range []string{
				"all", "2025", "2024", fmt.Sprintf("2025-%02d", 1+r.IntN(11)), fmt.Sprintf("2024-%02d", 1+r.IntN(12)), fmt.Sprintf("2025-W%02d", 1+r.IntN(51)),
				"2025-12", "2025-W52", // still running
			} {
				p, err := domain.Parse(address)
				if err != nil {
					t.Fatal(err)
				}
				name := fmt.Sprintf("seed %d, %s for %+v", seed, address, viewer.Access)
				var cards map[string]json.RawMessage
				code := getStats(t, h, "/api/rewind/"+address, false, &cards)
				if may := viewer.May(p); may != (code == http.StatusOK) {
					t.Fatalf("%s: %d", name, code)
				} else if may {
					for card, raw := range cards {
						seen[card] = true
						checkGuests(t, name+", "+card, card, string(raw), viewer, hidden)
					}
				}
				admins += checkAdmins(t, h, address, hidden)
			}
		}
	}
	for _, card := range []string{
		"topArtists", "topReleases", "topTracks", "coverWall", "breakdown", "discoveries", "climbers", "clock", "weekdays", "onRepeat", "comebacks", "milestones",
		"topDays", "duo", "diversity", "artistMilestones", "releaseMilestones", "trackMilestones", "deepDives", "loyal", "binge", "session",
	} {
		if !seen[card] {
			t.Errorf("no guest got the card %s: the test proves nothing of it", card)
		}
	}
	if seen["bookends"] {
		t.Error("a guest got the bookends")
	}
	if admins == 0 {
		t.Error("the admin saw nothing hidden: the test proves nothing")
	}
}

func hiddenIDs(t *testing.T, db *sqlite.DB, query string) map[int64]bool {
	t.Helper()
	rows, err := db.Read.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// named are the entities in a card that are among ids.
func named(t *testing.T, raw string, ids map[string]map[int64]bool) (out []string) {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	found := map[string]map[int64]bool{"artists": {}, "tracks": {}, "releases": {}}
	entities(v, found)
	for kind, all := range found {
		for id := range all {
			if ids[kind][id] {
				out = append(out, fmt.Sprintf("%s %d", kind, id))
			}
		}
	}
	return out
}

func checkGuests(t *testing.T, name, card, raw string, v domain.Viewer, hidden map[string]map[int64]bool) {
	t.Helper()
	if strings.Contains(raw, zz) || strings.Contains(raw, xx) {
		t.Errorf("%s has a hidden name: %s", name, raw)
	}
	if ids := named(t, raw, hidden); len(ids) > 0 {
		t.Errorf("%s has %v, hidden: %s", name, ids, raw)
	}
	if card == "period" || card == "main" { // the address asked for, and the one it is compared with
		return
	}
	if exactDay.MatchString(raw) && !v.Access.SingleDays {
		t.Errorf("%s names a day: %s", name, raw)
	}
	if (card == "session" || card == "binge") && !v.Access.SingleDays && !strings.Contains(raw, `"date":null`) { // what a single day held
		t.Errorf("%s has a date: %s", name, raw)
	}
	for _, m := range weekDate.FindAllStringSubmatch(raw, -1) {
		// the running week is named where weeks are open, though it can't be opened (ADR-0034)
		if p, err := domain.Parse(m[1]); err != nil || !v.Access.SingleDays && !v.May(p) && (!v.Access.Week.Enabled || !p.Contains(v.Today)) {
			t.Errorf("%s names %s: %s", name, m[1], raw)
		}
	}
	for _, m := range monthDate.FindAllStringSubmatch(raw, -1) {
		p, err := domain.Parse(m[1])
		named := v.Access.Month.Enabled && (card == "breakdown" || !v.Access.Week.Enabled && p.Contains(v.Today)) // the running month is where weeks are off
		if err != nil || !v.May(p) && !named {
			t.Errorf("%s names %s: %s", name, m[1], raw)
		}
	}
}

// checkAdmins opens the period as the admin and returns how often a hidden name was in it.
func checkAdmins(t *testing.T, h http.Handler, address string, hidden map[string]map[int64]bool) (n int) {
	t.Helper()
	credits := regexp.MustCompile(`"credit":\[[^\]]*\]`)
	for card, raw := range getRewind(t, h, "/api/rewind/"+address) {
		n += strings.Count(string(raw), zz)
		if strings.Contains(string(raw), xx) {
			t.Errorf("%s, %s: an excluded name: %s", address, card, raw)
		}
		if card == "bookends" || card == "milestones" {
			continue // the true listens, also hidden ones
		}
		if ids := named(t, credits.ReplaceAllString(string(raw), `"credit":[]`), hidden); len(ids) > 0 {
			t.Errorf("%s, the admin's %s has %v, hidden: %s", address, card, ids, raw)
		}
	}
	return n
}
