package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/rewind"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// fakeRewind answers the same cards for every period, or err.
type fakeRewind struct {
	r   rewind.Rewind
	err error
}

func (f fakeRewind) Period(_ context.Context, p domain.Period) (rewind.Rewind, error) {
	f.r.Period = p
	return f.r, f.err
}

func (f fakeRewind) Periods(context.Context) ([]domain.Offer, error) { return nil, f.err }

// everyCard is a year with every card, its covers all the LP's.
func everyCard() rewind.Rewind {
	id := int64(0)
	entry := func(name string) rewind.Entry {
		id++
		return rewind.Entry{
			Rank: 1, ID: id, Name: name, Plays: 7, DurationMS: 70, ArtistID: 99, ArtistName: "Alpha", CoverMBID: coverLP,
			Credit: []persistence.CreditedArtist{{ID: 99, Name: "Alpha"}, {ID: 98, Name: "Beta"}},
		}
	}
	list := func(n int, name string) []rewind.Entry {
		out := make([]rewind.Entry, n)
		for i := range out {
			out[i] = entry(fmt.Sprint(name, i+1))
		}
		return out
	}
	first := timeframe.DayOf(1_741_910_400) // 2025-03-14
	day := domain.Viewer{Admin: true}.Date(first)
	week := domain.Viewer{Admin: true}.DateOfWeek(first)
	month := domain.Viewer{Access: domain.Access{Month: domain.KindAccess{Enabled: true, Reach: domain.Reach{All: true}}}, Today: first + 31}.Date(first)
	five, artist, track, release := int64(5), entry("Artist"), entry("Track"), entry("Album")
	last := rewind.Listen{Track: track, At: first*86_400 + 86_399}
	was, _ := domain.Parse("2024")
	until := timeframe.DayOf(time.Date(2025, 12, 26, 0, 0, 0, 0, time.UTC).Unix())
	return rewind.Rewind{
		Until: &until,
		Main: rewind.Main{
			Plays: 10, DurationMS: 100, DaysActive: 3, Artists: 4, Releases: 5, Tracks: 6,
			Change: &rewind.Change{With: was, SameDays: true, Plays: &five},
		},
		TopArtists:  &rewind.TopArtists{Entries: list(5, "Top "), Share: 0.25, Since: month},
		TopReleases: list(5, "LP "), TopTracks: list(5, "Song "), CoverWall: list(9, "Wall "),
		Discoveries: &rewind.Discoveries{Artists: 1, Releases: 2, Tracks: 3, Find: &artist, Top: []rewind.Entry{artist}},
		Comebacks:   []rewind.Comeback{{Artist: artist, Months: 7, Last: month, Back: day}},
		Breakdown:   &rewind.Breakdown{By: timeframe.Month, Bars: []rewind.Bar{{Of: "2025-01", Plays: 7, DurationMS: 70, Track: &track}, {Of: "2025-02"}}},
		Diversity:   &rewind.Diversity{Share: 0.5, Top: 10, PlayedOnce: 2},
		Clock:       &rewind.Clock{Hours: [24]int64{23: 7}, Peak: 23},
		Weekdays:    &rewind.Weekdays{Days: [7]int64{6: 7}, Peak: 6},
		TopDays:     &rewind.TopDays{Days: []domain.Day{{Day: first, Plays: 7, DurationMS: 70}}, Streak: stats.Streak{Days: 2, First: first, Last: first + 1}},
		OnRepeat:    &rewind.OnRepeat{Track: track, Week: week},
		DeepDives:   []rewind.DeepDive{{Release: release, Tracks: 8}},
		Loyal:       &rewind.Loyal{Artists: []rewind.Entry{artist}, Count: 1, Parts: 3},
		Climbers:    &rewind.Climbers{In: []rewind.Move{{Artist: artist, Was: 0, Now: 1}}, Out: []rewind.Move{{Artist: artist, Was: 1, Now: 0}}},
		Duo:         &rewind.Duo{A: artist, B: entry("Other"), Plays: 11},
		Milestones: &rewind.Milestones{
			Plays:   []rewind.PlayMilestone{{Plays: 1000, Date: day, Track: &track}, {Plays: 5000}},
			Minutes: []rewind.MinuteMilestone{{Minutes: 10_000, Date: day}},
		},
		Reached: rewind.Reached{
			Artists: []rewind.Milestone{{Entry: artist, Plays: 100, Date: day}}, Releases: []rewind.Milestone{{Entry: release, Plays: 50, Date: day}},
			Tracks: []rewind.Milestone{{Entry: track, Plays: 25, Date: day}},
		},
		Session:  &rewind.Session{Seconds: 3600, Plays: 12, Date: day},
		Binge:    &rewind.Binge{Artist: artist, Date: day},
		Bookends: &rewind.Bookends{First: rewind.Listen{Track: track, At: first * 86_400}, Last: &last},
	}
}

func getRewind(t *testing.T, h http.Handler, target string) (cards map[string]json.RawMessage) {
	t.Helper()
	if code := getStats(t, h, target, true, &cards); code != http.StatusOK { // checks the answer against the spec too
		t.Fatalf("%s: %d", target, code)
	}
	return cards
}

// flat is JSON without the covers' addresses, which are there or null.
func flat(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	var clean func(any)
	clean = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if c, ok := v["cover"]; ok {
				v["cover"] = c != nil
			}
			for _, x := range v {
				clean(x)
			}
		case []any:
			for _, x := range v {
				clean(x)
			}
		}
	}
	clean(v)
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// Every card arrives under its name, with what the service said and the covers' addresses, never a cover's MBID.
func TestRewindThroughTheAPI(t *testing.T) {
	a := newArtAPI(t)
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Rewind: fakeRewind{r: everyCard()}, Art: a.art})
	cards := getRewind(t, h, "/api/rewind/2025")

	want := map[string]string{
		"period":  `{"address":"2025","first":"2025-01-01","kind":"year","last":"2025-12-31","preview":true,"until":"2025-12-26"}`,
		"main":    `{"artists":4,"change":{"artists":null,"daysActive":null,"durationMs":null,"plays":5,"releases":null,"sameDays":true,"tracks":null,"with":"2024"},"daysActive":3,"durationMs":100,"plays":10,"releases":5,"tracks":6}`,
		"clock":   `{"hours":[` + strings.Repeat("0,", 23) + `7],"peak":23}`,
		"session": `{"date":"2025-03-14","plays":12,"seconds":3600}`, "weekdays": `{"days":[0,0,0,0,0,0,7],"peak":6}`,
		"diversity":         `{"playedOnce":2,"share":0.5,"top":10}`,
		"discoveries":       `{"artists":1,"find":{"artist":ARTIST,"plays":7},"releases":2,"top":[{"artist":ARTIST,"plays":7}],"tracks":3}`,
		"comebacks":         `[{"artist":ARTIST,"back":"2025-03-14","last":"2025-03","months":7}]`,
		"breakdown":         `{"bars":[{"durationMs":70,"of":"2025-01","plays":7,"track":TRACK},{"durationMs":0,"of":"2025-02","plays":0,"track":null}],"by":"month"}`,
		"topDays":           `{"days":[{"date":"2025-03-14","durationMs":70,"plays":7}],"streak":{"days":2,"first":"2025-03-14","last":"2025-03-15"}}`,
		"onRepeat":          `{"plays":7,"track":TRACK,"week":"2025-W11"}`,
		"deepDives":         `[{"release":RELEASE,"tracks":8}]`,
		"duo":               `{"artists":[ARTIST,{"cover":true,"id":OTHER,"name":"Other"}],"plays":11}`,
		"loyal":             `{"artists":[ARTIST],"count":1,"parts":3}`,
		"climbers":          `{"in":[{"artist":ARTIST,"now":1,"was":0}],"out":[{"artist":ARTIST,"now":0,"was":1}]}`,
		"milestones":        `{"minutes":[{"date":"2025-03-14","minutes":10000}],"plays":[{"date":"2025-03-14","plays":1000,"track":TRACK},{"date":null,"plays":5000,"track":null}]}`,
		"artistMilestones":  `[{"artist":ARTIST,"date":"2025-03-14","plays":100}]`,
		"releaseMilestones": `[{"date":"2025-03-14","plays":50,"release":RELEASE}]`,
		"trackMilestones":   `[{"date":"2025-03-14","plays":25,"track":TRACK}]`,
		"binge":             `{"artist":ARTIST,"date":"2025-03-14","plays":7}`,
		"bookends":          `{"first":{"at":"2025-03-14T00:00:00","track":TRACK},"last":{"at":"2025-03-14T23:59:59","track":TRACK}}`,
	}
	ids := everyCard() // built in the same order, so with the same ids
	names := strings.NewReplacer(
		"OTHER", fmt.Sprint(ids.Duo.B.ID),
		"ARTIST", fmt.Sprintf(`{"cover":true,"id":%d,"name":"Artist"}`, ids.Binge.Artist.ID),
		"TRACK", fmt.Sprintf(`{"artist":{"id":99,"name":"Alpha"},"cover":true,"credit":[{"id":99,"name":"Alpha"},{"id":98,"name":"Beta"}],"id":%d,"name":"Track"}`, ids.OnRepeat.Track.ID),
		"RELEASE", fmt.Sprintf(`{"artist":{"id":99,"name":"Alpha"},"compilation":false,"cover":true,"id":%d,"name":"Album"}`, ids.DeepDives[0].Release.ID))
	for name, w := range want {
		if got := flat(t, cards[name]); got != names.Replace(w) {
			t.Errorf("%s:\n%s, want\n%s", name, got, names.Replace(w))
		}
	}
	for name, n := range map[string]int{"topReleases": 5, "topTracks": 5, "coverWall": 9} {
		var l []struct {
			Name  string
			Cover *coverJSON
			Plays *int64
		}
		if err := json.Unmarshal(cards[name], &l); err != nil || len(l) != n || l[0].Cover == nil || !strings.HasSuffix(l[0].Name, " 1") {
			t.Errorf("%s: %+v, %v", name, l, err)
		} else if numbers := l[0].Plays != nil; numbers == (name == "coverWall") { // no numbers on the wall
			t.Errorf("%s: numbers %t", name, numbers)
		}
	}
	if got := flat(t, cards["topArtists"]); !strings.HasSuffix(got, `"share":0.25,"since":"2025-03"}`) || strings.Count(got, `"rank":1`) != 5 {
		t.Errorf("topArtists: %s", got)
	}
	if n := len(want) + 4; len(cards) != n {
		t.Errorf("%d cards, want %d: %v", len(cards), n, slices.Sorted(maps.Keys(cards)))
	}
	for name, raw := range cards {
		if bytes.Contains(raw, []byte(coverLP)) {
			t.Errorf("%s names a cover's MBID", name)
		}
	}

	// Covers switched off: no address anywhere, and no wall.
	if err := a.store.SetSetting(t.Context(), persistence.SettingCoverArt, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	cards = getRewind(t, h, "/api/rewind/2025")
	if _, ok := cards["coverWall"]; ok || strings.Contains(flat(t, cards["loyal"]), "true") {
		t.Errorf("without covers: %s, %s", cards["coverWall"], cards["loyal"])
	}
}

// A period without listens has only its numbers.
func TestRewindWithoutListens(t *testing.T) {
	h := rewindHandler(t)
	for target, period := range map[string]string{
		"/api/rewind/2020-W53": `{"address":"2020-W53","first":"2020-12-28","kind":"week","last":"2021-01-03","preview":false,"until":null}`,
		"/api/rewind/9999":     `{"address":"9999","first":"9999-01-01","kind":"year","last":"9999-12-31","preview":false,"until":null}`,
	} {
		cards := getRewind(t, h, target)
		if len(cards) != 2 || string(cards["period"]) != period ||
			string(cards["main"]) != `{"artists":0,"change":null,"daysActive":0,"durationMs":0,"plays":0,"releases":0,"tracks":0}` {
			t.Errorf("%s: %s", target, cards)
		}
	}
	if cards := getRewind(t, h, "/api/rewind/all"); string(cards["period"]) != `{"address":"all","first":null,"kind":"all-time","last":null,"preview":false,"until":null}` {
		t.Errorf("all time: %s", cards["period"])
	}
}

// rewindHandler is the API over the real service and statsHandler's listens, on 28 December 2025, a Sunday.
func rewindHandler(t *testing.T) http.Handler {
	t.Helper()
	_, store := statsHandlerStore(t)
	now := func() time.Time { return time.Date(2025, 12, 28, 12, 0, 0, 0, time.UTC) }
	p := period.NewService(store, period.Options{Now: now})
	return api.NewHandler(api.Options{Auth: &fakeAuth{}, Rewind: rewind.NewService(store, p, stats.NewService(store, p, stats.Options{Now: now}).Results())})
}

// A guest's refusal is one 403, whatever the reason; the admin may open every period.
func TestRewindRefusals(t *testing.T) {
	h := rewindHandler(t)
	refusals := map[string]bool{}
	for _, address := range []string{"all", "2025-W01", "1999", "1999-01", "9999", "9999-12"} {
		target := "/api/rewind/" + address
		r := newReq(t, http.MethodGet, target, nil)
		rec := serve(t, h, r)
		validateResponse(t, r, rec)
		if rec.Code != http.StatusForbidden {
			t.Errorf("a guest, %s: %d %s", target, rec.Code, rec.Body)
		}
		refusals[strings.ReplaceAll(rec.Body.String(), decodeProblem(t, rec.Header(), rec.Body.Bytes()).RequestID, "")] = true
		getRewind(t, h, target)
	}
	if len(refusals) != 1 {
		t.Errorf("the refusals differ: %v", refusals)
	}
}

func TestRewindBadRequests(t *testing.T) {
	h := rewindHandler(t)
	for address, want := range map[string]string{
		"2025-03-14": "period:format", "2025-W53": "period:format", "2025-13": "period:format", "0000": "period:format",
		"ALL": "period:format", "day": "period:format", "%202025": "period:format", "2025-03-141": "period:maxLength", "%FF025": "period:utf8",
	} {
		for _, r := range []*http.Request{newReq(t, http.MethodGet, "/api/rewind/"+address, nil), asAdminReq(newReq(t, http.MethodGet, "/api/rewind/"+address, nil))} {
			rec := serve(t, h, r)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s: %d", address, rec.Code)
			} else if got := problemFields(t, rec); !slices.Equal(got, []string{want}) {
				t.Errorf("%s: %v, want %s", address, got, want)
			}
		}
	}
}

// What the service fails with is only in the log (ADR-0025).
func TestRewindErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{errors.New("rewind: SELECT failed in /data/cassetta.db"), http.StatusInternalServerError},
		{fmt.Errorf("rewind: too slow: %w", errs.ErrUnavailable), http.StatusServiceUnavailable},
	} {
		for _, target := range []string{"/api/rewind/2025", "/api/rewind"} {
			failsQuietly(t, target, tc.err, tc.code)
		}
	}
	for _, target := range []string{"/api/rewind/2025", "/api/rewind"} {
		if rec := serve(t, api.NewHandler(api.Options{}), newReq(t, http.MethodGet, target, nil)); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s without the service: %d", target, rec.Code)
		}
	}
}

func failsQuietly(t *testing.T, target string, err error, code int) {
	t.Helper()
	var log bytes.Buffer
	r := newReq(t, http.MethodGet, target, nil)
	rec := serve(t, api.NewHandler(api.Options{Logger: testLogger(&log), Rewind: fakeRewind{err: err}}), r)
	validateResponse(t, r, rec)
	p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
	if rec.Code != code || strings.Contains(rec.Body.String(), "rewind") || strings.Contains(rec.Body.String(), "SELECT") {
		t.Errorf("%s, %v: %d %s", target, err, rec.Code, rec.Body)
	}
	for _, l := range logLines(t, &log) {
		if l["err"] == err.Error() && l["requestId"] == p.RequestID && l["status"] == float64(code) {
			return
		}
	}
	t.Errorf("%s: %v isn't in the log: %s", target, err, log.String())
}

func TestRewindPeriodsThroughTheAPI(t *testing.T) {
	h := rewindHandler(t)
	const (
		all   = `{"from":"all","heard":["all"],"kind":"all-time","preview":false,"to":"all","upcoming":null}`
		year  = `{"from":"2025","heard":["2025"],"kind":"year","preview":true,"to":"2025","upcoming":null}`
		month = `"heard":["2025-01"],"kind":"month","preview":false,"to":"2025-11","upcoming":{"address":"2025-12","availableOn":"2026-01-01"}}`
		week  = `{"from":"2025-W01","heard":["2025-W02","2025-W01"],"kind":"week","preview":false,"to":"2025-W51","upcoming":{"address":"2025-W52","availableOn":"2025-12-29"}}`
	)
	for asAdmin, want := range map[bool]string{
		true:  `{"kinds":[` + all + "," + year + `,{"from":"2025-01",` + month + "," + week + `]}`,
		false: `{"kinds":[` + year + `,{"from":"2025-01",` + month + `]}`, // the default access
	} {
		var out json.RawMessage
		if code := getStats(t, h, "/api/rewind", asAdmin, &out); code != http.StatusOK || flat(t, out) != want {
			t.Errorf("admin %t: %d %s, want %s", asAdmin, code, out, want)
		}
	}
}
