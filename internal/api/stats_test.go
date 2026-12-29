package api_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/access"
	domainlisten "github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// statsHandler is the API over the real stats service: the account "rob" in Europe/Ljubljana with five listens in
// 2025 (two of a duet with a hidden artist), the clock at 2025-06-15 14:00 there.
func statsHandler(t *testing.T) http.Handler {
	t.Helper()
	h, _ := statsHandlerStore(t)
	return h
}

// statsHandlerStore is statsHandler with its store, for a test that changes a setting.
func statsHandlerStore(t *testing.T) (http.Handler, *sqlite.Store) {
	t.Helper()
	return statsAPI(t, "Hush", func(tz *time.Location) []domainlisten.Raw {
		l := func(ts int64, artist, track, release string, names ...string) domainlisten.Raw {
			return domainlisten.Raw{
				ListenedAt: json.Number(strconv.FormatInt(ts, 10)), RecordingMSID: "msid-" + strconv.FormatInt(ts, 10),
				ArtistName: artist, TrackName: track, ReleaseName: release, ArtistNames: names, DurationMS: 200_000,
			}
		}
		jan1 := time.Date(2025, 1, 1, 12, 0, 0, 0, tz).Unix()
		return []domainlisten.Raw{
			l(jan1, "Alpha & Hush", "Duet", "LP", "Alpha", "Hush"),
			l(jan1+86_400, "Alpha & Hush", "Duet", "LP", "Alpha", "Hush"),
			l(jan1+2*86_400, "Alpha", "Solo", "LP"),
			l(jan1+4*86_400, "Beta", "Other", ""),
			l(jan1+5*86_400, "Hush", "Secret", "Hidden LP"),
		}
	})
}

// statsAPI is the API over the real stats service for the account "rob" in Europe/Ljubljana, with the listens
// imported and the artist named hidden, the clock at 2025-06-15 14:00 there.
func statsAPI(t *testing.T, hidden string, listens func(tz *time.Location) []domainlisten.Raw) (http.Handler, *sqlite.Store) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	tz, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, tz); err != nil {
		t.Fatal(err)
	}
	acct, err := store.CreateAccount(t.Context(), "rob", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.NewService(store, slog.New(slog.DiscardHandler)).IngestBatch(t.Context(), acct.ID,
		domainlisten.OriginExport, listens(tz)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.ExecContext(t.Context(), "UPDATE artists SET visibility = 1 WHERE name = ?", hidden); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
	svc := stats.NewService(store, period.NewService(store, period.Options{}), stats.Options{Now: func() time.Time { return now }})
	return api.NewHandler(api.Options{Auth: &fakeAuth{}, Stats: svc}), store
}

func getStats(t *testing.T, h http.Handler, target string, asAdmin bool, out any) int {
	t.Helper()
	r := newReq(t, http.MethodGet, target, nil)
	if asAdmin {
		r = asAdminReq(r)
	}
	rec := serve(t, h, r)
	validateResponse(t, r, rec)
	if rec.Code == http.StatusOK && out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
	}
	return rec.Code
}

func TestStatsThroughTheAPI(t *testing.T) {
	h, store := statsHandlerStore(t)
	var artists struct {
		Timeframe struct{ Kind, First, Last *string }
		Total     int64
		Artists   []struct {
			Rank, Plays, DurationMs int64
			Name                    string
		}
	}
	year := "/api/stats/top-artists?timeframe=year&anchor=2025&limit=2"
	if code := getStats(t, h, year, true, &artists); code != 200 {
		t.Fatalf("top artists: %d", code)
	}
	if code := getStats(t, h, year, false, nil); code != 403 {
		t.Errorf("a calendar year for a guest: %d, want 403 (ADR-0014)", code)
	}
	if *artists.Timeframe.Kind != "year" || *artists.Timeframe.First != "2025-01-01" || *artists.Timeframe.Last != "2025-12-31" ||
		artists.Total != 2 || len(artists.Artists) != 2 || artists.Artists[0].Name != "Alpha" ||
		artists.Artists[0].Plays != 3 || artists.Artists[0].DurationMs != 600_000 || artists.Artists[1].Rank != 2 {
		t.Fatalf("top artists: %+v", artists)
	}

	var tracks struct {
		Tracks []struct {
			Name   string
			Artist struct{ Name string }
		}
	}
	getStats(t, h, "/api/stats/top-tracks?timeframe=all-time", false, &tracks)
	if len(tracks.Tracks) != 3 || tracks.Tracks[0].Name != "Duet" || tracks.Tracks[0].Artist.Name != "Alpha" {
		t.Fatalf("top tracks: %+v", tracks)
	}
	var releases struct {
		Releases []struct {
			Name        string
			Compilation bool
		}
	}
	getStats(t, h, "/api/stats/top-releases?timeframe=all-time", false, &releases)
	if len(releases.Releases) != 1 || releases.Releases[0].Name != "LP" {
		t.Fatalf("top releases: %+v", releases)
	}

	var heat struct {
		Timeframe struct{ First, Last *string }
		Days      []struct {
			Date  string
			Plays int64
		}
	}
	getStats(t, h, "/api/stats/heatmap?timeframe=month&anchor=2025-01", true, &heat)
	if len(heat.Days) != 5 || heat.Days[0].Date != "2025-01-01" || heat.Days[4].Date != "2025-01-06" {
		t.Fatalf("heatmap: %+v", heat)
	}

	// The admin's distinct counts include the hidden artist, a guest's don't; plays and time count it for both.
	type totals struct{ Plays, DurationMs, Artists, Releases, Tracks int64 }
	var asAdmin, asGuest totals
	getStats(t, h, "/api/stats/totals?timeframe=all-time", true, &asAdmin)
	getStats(t, h, "/api/stats/totals?timeframe=all-time", false, &asGuest)
	if asAdmin != (totals{5, 1_000_000, 3, 2, 4}) || asGuest != (totals{5, 1_000_000, 2, 1, 3}) {
		t.Fatalf("totals: admin %+v, guest %+v", asAdmin, asGuest)
	}

	type streak struct {
		Days        int64
		First, Last *string
	}
	var streaks struct {
		Longest           streak
		Current           *streak
		ActiveDays        int64
		AverageDailyPlays float64
	}
	// Five plays on five days of January; all time runs from 2025-01-01 to today, 2025-06-15: 166 days.
	getStats(t, h, "/api/stats/streaks?timeframe=all-time", true, &streaks)
	if streaks.Longest.Days != 3 || *streaks.Longest.First != "2025-01-01" || *streaks.Longest.Last != "2025-01-03" ||
		streaks.Current == nil || streaks.Current.Days != 0 || streaks.ActiveDays != 5 || streaks.AverageDailyPlays != 5.0/166 {
		t.Fatalf("the admin's streaks: %+v", streaks)
	}
	// A guest without the heatmap (on by default, turned off here) gets the lengths and the counts over days, not the
	// dates (ADR-0014 amendment 2026-12-13).
	if err := store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	streaks.Longest, streaks.ActiveDays, streaks.AverageDailyPlays = streak{}, 0, 0
	getStats(t, h, "/api/stats/streaks?timeframe=all-time", false, &streaks)
	if streaks.Longest.Days != 3 || streaks.Longest.First != nil || streaks.Longest.Last != nil ||
		streaks.ActiveDays != 5 || streaks.AverageDailyPlays != 5.0/166 {
		t.Fatalf("a guest's streaks: %+v", streaks)
	}
	getStats(t, h, "/api/stats/streaks?timeframe=year&anchor=2024", true, &streaks)
	if streaks.Longest.Days != 0 || streaks.Longest.First != nil || streaks.Current != nil {
		t.Fatalf("2024's streaks: %+v", streaks)
	}
}

// The last 24 hours is a kind the API takes (ADR-0014 amendment 2026-12-14): now is 2025-06-15 12:00 UTC, so its
// days are the 14th and the 15th in Ljubljana, and none of the January listens is in it.
func TestStatsLast24Hours(t *testing.T) {
	h := statsHandler(t)
	var artists struct {
		Timeframe struct{ Kind, First, Last *string }
		Total     int64
	}
	if code := getStats(t, h, "/api/stats/top-artists?timeframe=last-24-hours", true, &artists); code != 200 {
		t.Fatalf("top artists: %d", code)
	}
	if *artists.Timeframe.Kind != "last-24-hours" || *artists.Timeframe.First != "2025-06-14" ||
		*artists.Timeframe.Last != "2025-06-15" || artists.Total != 0 {
		t.Fatalf("top artists: %+v", artists)
	}
}

// A track entry carries its credit: a guest's request for a chart with the duet "Alpha, Hush" (Hush hidden) shows
// only Alpha, the admin's both (ADR-0012 amendment).
func TestStatsTrackCreditForGuests(t *testing.T) {
	h := statsHandler(t)
	type ref struct {
		ID   int64
		Name string
	}
	for _, tc := range []struct {
		asAdmin bool
		want    []string
	}{{false, []string{"Alpha"}}, {true, []string{"Alpha", "Hush"}}, {false, []string{"Alpha"}}} {
		var tracks struct {
			Tracks []struct {
				Name   string
				Credit []ref
			}
		}
		if code := getStats(t, h, "/api/stats/top-tracks?timeframe=all-time", tc.asAdmin, &tracks); code != 200 {
			t.Fatalf("top tracks: %d", code)
		}
		duet := tracks.Tracks[0]
		names := make([]string, len(duet.Credit))
		for i, a := range duet.Credit {
			if a.ID == 0 {
				t.Fatalf("a credited artist without an id: %+v", duet)
			}
			names[i] = a.Name
		}
		if duet.Name != "Duet" || !slices.Equal(names, tc.want) {
			t.Fatalf("admin %v: %s credited %q, want Duet credited %q", tc.asAdmin, duet.Name, names, tc.want)
		}
	}
}

// Every stats operation refuses a guest a kind the setting hides (by default only month, year and all time are
// shown) with 403; the admin may use it.
func TestStatsGuestHiddenTimeframeIs403(t *testing.T) {
	h := statsHandler(t)
	for _, op := range []string{"top-artists", "top-tracks", "top-releases", "heatmap", "totals", "streaks"} {
		target := "/api/stats/" + op + "?timeframe=day&anchor=2025-01-01"
		if code := getStats(t, h, target, false, nil); code != http.StatusForbidden {
			t.Errorf("%s as a guest: %d, want 403", target, code)
		}
		if code := getStats(t, h, target, true, nil); code != http.StatusOK {
			t.Errorf("%s as the admin: %d, want 200", target, code)
		}
	}
}

// A guest's custom range that isn't whole calendar months is 403 even when custom ranges are shown; a whole month is
// 200; the admin's part-month range is 200 (ADR-0014 amendment 2026-12-13).
func TestStatsGuestCustomRangeOfPartMonthsIs403(t *testing.T) {
	h, store := statsHandlerStore(t)
	if _, err := settings.NewService(store).SetGuestAccess(access.WithRole(t.Context(), access.Admin), settings.GuestAccessInput{Timeframes: []string{"custom"}, Heatmap: new(bool), ShowMore: new(bool), Rewind: new(rewind.Access)}); err != nil {
		t.Fatal(err)
	}
	partMonth := "/api/stats/totals?timeframe=custom&from=2025-01-01&to=2025-01-30"
	month := "/api/stats/totals?timeframe=custom&from=2025-01-01&to=2025-01-31"
	if code := getStats(t, h, partMonth, false, nil); code != http.StatusForbidden {
		t.Errorf("a guest's part-month range: %d, want 403", code)
	}
	if code := getStats(t, h, month, false, nil); code != http.StatusOK {
		t.Errorf("a guest's whole month: %d, want 200", code)
	}
	if code := getStats(t, h, partMonth, true, nil); code != http.StatusOK {
		t.Errorf("the admin's part-month range: %d, want 200", code)
	}
}

// A guest's heatmap is 403 while the admin has guest_heatmap off (on by default since 2026-12-14); the admin's is
// 200 (ADR-0014 amendments 2026-12-13 and 2026-12-14).
func TestStatsGuestHeatmapIs403UntilTurnedOn(t *testing.T) {
	h, store := statsHandlerStore(t)
	target := "/api/stats/heatmap?timeframe=all-time"
	if code := getStats(t, h, target, false, nil); code != http.StatusOK {
		t.Errorf("a guest, by default: %d, want 200", code)
	}
	if err := store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	if code := getStats(t, h, target, false, nil); code != http.StatusForbidden {
		t.Errorf("a guest, heatmap off: %d, want 403", code)
	}
	if code := getStats(t, h, target, true, nil); code != http.StatusOK {
		t.Errorf("the admin: %d, want 200", code)
	}
	if err := store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, json.RawMessage(`true`)); err != nil {
		t.Fatal(err)
	}
	if code := getStats(t, h, target, false, nil); code != http.StatusOK {
		t.Errorf("a guest, heatmap on: %d, want 200", code)
	}
}

// A 400 names each failing parameter and its rule.
func TestStatsBadRequests(t *testing.T) {
	h := statsHandler(t)
	for _, c := range []struct {
		target string
		fields []string
	}{
		{"/api/stats/totals", []string{"timeframe:required"}},
		{"/api/stats/totals?timeframe=decade", []string{"timeframe:enum"}},
		{"/api/stats/totals?timeframe=all-time&anchor=2025", []string{"anchor:anchorOnly"}},
		{"/api/stats/totals?timeframe=year&from=2025-01-01", []string{"anchor:required", "from:customOnly"}},
		{"/api/stats/totals?timeframe=custom&from=2025-03-01&to=2025-02-01", []string{"to:notBeforeFrom"}},
		{"/api/stats/totals?timeframe=custom&from=2025-03-01", []string{"to:required"}},
		{"/api/stats/totals?timeframe=week&anchor=2025-W53", []string{"anchor:format"}},
		{"/api/stats/totals?timeframe=day&anchor=2025-01-01T00", []string{"anchor:maxLength"}},
		{"/api/stats/totals?timeframe=year&anchor=%FF025", []string{"anchor:utf8"}},
		{"/api/stats/top-artists?timeframe=all-time&limit=501", []string{"limit:maximum"}},
		{"/api/stats/top-artists?timeframe=all-time&offset=-1", []string{"offset:minimum"}},
	} {
		rec := serve(t, h, asAdminReq(newReq(t, http.MethodGet, c.target, nil)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", c.target, rec.Code)
			continue
		}
		if got := problemFields(t, rec); !slices.Equal(got, c.fields) {
			t.Errorf("%s: %v, want %v", c.target, got, c.fields)
		}
	}
}
